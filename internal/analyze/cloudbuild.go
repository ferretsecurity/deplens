package analyze

import (
	"fmt"

	"github.com/distribution/reference"
	"go.yaml.in/yaml/v4"
)

type cloudBuildParser struct{}

func newCloudBuildParser(struct{}) (sourceAnalyzer, error) { return cloudBuildParser{}, nil }

func (cloudBuildParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	var doc map[string]any
	if err := yaml.Unmarshal(content, &doc); err != nil {
		return sourceAnalyzerResult{}, fmt.Errorf("parse Cloud Build file %q: %w", path, err)
	}
	steps, ok := doc["steps"].([]any)
	if !ok || len(steps) == 0 {
		return sourceAnalyzerResult{}, nil
	}
	var deps []DependencyReference
	var messages []string
	// Only step names are builder images. The images field lists build outputs.
	for i, item := range steps {
		step, _ := item.(map[string]any)
		raw, _ := step["name"].(string)
		group := fmt.Sprintf("steps[%d].name", i)
		dep, ok := dockerImageDependency(raw)
		if _, err := reference.Parse(raw); !ok || err != nil {
			messages = append(messages, group+": expected a literal builder image")
			continue
		}
		dep.SourceGroup = group
		dep.Relationship = RelationshipDirect
		dep.Scope = ScopeBuild
		deps = append(deps, dep)
	}
	return semanticAnalyzerResult(deps, messages), nil
}
