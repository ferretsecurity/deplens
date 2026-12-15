package analyze

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/BurntSushi/toml"
)

type pylockParserConfig struct{}

type pylockParser struct{}

var pylockVersionPattern = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

func newPylockParser(pylockParserConfig) (sourceAnalyzer, error) {
	return pylockParser{}, nil
}

func (pylockParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	var root map[string]any
	if err := toml.Unmarshal(content, &root); err != nil {
		return sourceAnalyzerResult{}, fmt.Errorf("parse toml file %q: %w", path, err)
	}

	packages := appendTOMLArrayValues(nil, root["packages"], "packages")
	dependencies := make([]DependencyReference, 0, len(packages))
	for _, node := range packages {
		pkg, ok := node.value.(map[string]any)
		if !ok {
			continue
		}
		name, _ := pkg["name"].(string)
		if name == "" {
			continue
		}
		version, _ := pkg["version"].(string)
		dependencies = append(dependencies, DependencyReference{
			Raw:         name,
			Name:        name,
			Version:     version,
			SourceGroup: "packages.name",
		})
	}
	version, _ := root["lock-version"].(string)
	major, _, _ := strings.Cut(version, ".")
	if pylockVersionPattern.MatchString(version) && major != "1" {
		return withUnsupportedLockfileVersions(semanticAnalyzerResult(dependencies, nil), "PyPA", version), nil
	}
	if len(dependencies) == 0 {
		return sourceAnalyzerResult{}, nil
	}
	return sourceAnalyzerResult{
		Dependencies: dependencies,
		Recognized:   true,
		Analysis:     SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete},
	}, nil
}
