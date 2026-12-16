package analyze

import (
	"fmt"
	"regexp"
	"strconv"

	"github.com/BurntSushi/toml"
)

type juliaManifestMatcherConfig struct{}
type juliaManifestParser struct{}

var juliaManifestFormatPattern = regexp.MustCompile(`(?i)^v?([0-9]+)(?:\.([0-9]+))?(?:\.([0-9]+))?(?:-|(?:[a-z][0-9a-z-]*(?:\.[0-9a-z-]+)*|-(?:[0-9a-z-]+\.)*[0-9a-z-]+)?(?:\+(?:[0-9a-z-]+\.)*[0-9a-z-]+|\+)?)$`)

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
	format, ok := manifest["manifest_format"].(string)
	if !ok {
		return result, nil
	}
	parts := juliaManifestFormatPattern.FindStringSubmatch(format)
	if parts == nil {
		return result, nil
	}
	var major uint64
	for index, part := range parts[1:] {
		if part == "" {
			continue
		}
		value, err := strconv.ParseUint(part, 10, 32)
		if err != nil {
			return result, nil
		}
		if index == 0 {
			major = value
		}
	}
	if major != 1 && major != 2 {
		result = withUnsupportedLockfileVersions(result, "Julia", format)
	}
	return result, nil
}
