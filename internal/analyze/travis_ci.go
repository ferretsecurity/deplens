package analyze

import (
	"fmt"
	"go.yaml.in/yaml/v3"
)

type travisCIConfig struct{}
type travisCIParser struct{}

func newTravisCIParser(travisCIConfig) (sourceAnalyzer, error) { return travisCIParser{}, nil }

func (travisCIParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	var root map[string]any
	if err := yaml.Unmarshal(content, &root); err != nil {
		return sourceAnalyzerResult{}, fmt.Errorf("parse Travis CI file %q: %w", path, err)
	}
	var deps []DependencyReference
	var messages []string
	add := func(fields map[string]any, prefix string) {
		for _, field := range []string{"before_install", "install", "before_script", "script", "after_success", "after_failure", "after_script", "before_deploy", "after_deploy"} {
			packages := ciCommandPackages(fields[field], prefix+field, commandNPM)
			deps = append(deps, packages.dependencies...)
			messages = append(messages, packages.warnings...)
		}
	}
	add(root, "")
	for _, key := range []string{"jobs", "matrix"} {
		jobs, _ := asStringMap(root[key])
		entries, _ := jobs["include"].([]any)
		for i, entry := range entries {
			if fields, ok := asStringMap(entry); ok {
				add(fields, fmt.Sprintf("%s.include[%d].", key, i))
			}
		}
	}
	sortDependencyReferences(deps)
	return semanticAnalyzerResult(deps, messages), nil
}
