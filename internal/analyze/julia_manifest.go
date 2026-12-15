package analyze

import (
	"fmt"

	"github.com/BurntSushi/toml"
	"golang.org/x/mod/semver"
)

type juliaManifestMatcherConfig struct{}
type juliaManifestParser struct{}

func newJuliaManifestParser(juliaManifestMatcherConfig) (sourceAnalyzer, error) {
	return juliaManifestParser{}, nil
}

func (juliaManifestParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	var manifest map[string]any
	if err := toml.Unmarshal(content, &manifest); err != nil {
		return sourceAnalyzerResult{}, fmt.Errorf("parse Julia manifest %q: %w", path, err)
	}
	packages := manifest
	prefix := ""
	if deps, ok := manifest["deps"].(map[string]any); ok {
		packages = deps
		prefix = "deps."
	}
	dependencies := make([]DependencyReference, 0)
	incomplete := make([]string, 0)
	for _, name := range sortedAnyMapKeys(packages) {
		records, ok := packages[name].([]map[string]any)
		if !ok {
			continue
		}
		for _, record := range records {
			uuid, ok := record["uuid"].(string)
			if !ok || uuid == "" {
				continue
			}
			dependency := DependencyReference{
				Raw:         name,
				Name:        name,
				SourceGroup: prefix + name,
				Attributes:  map[string]string{"uuid": uuid},
			}
			if value, exists := record["version"]; exists {
				version, ok := value.(string)
				if !ok || version == "" {
					incomplete = append(incomplete, fmt.Sprintf("%s%s: version must be a non-empty string", prefix, name))
				} else {
					dependency.Version = version
					dependency.Raw += "@" + version
				}
			}
			dependencies = append(dependencies, dependency)
		}
	}
	sortDependencyReferences(dependencies)
	result := semanticAnalyzerResult(dependencies, incomplete)
	format, _ := manifest["manifest_format"].(string)
	switch semver.Major("v" + format) {
	case "", "v1", "v2":
		return result, nil
	default:
		return withUnsupportedLockfileVersions(result, "Julia", format), nil
	}
}
