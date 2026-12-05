package analyze

import (
	"fmt"
	"maps"
	"slices"

	"go.yaml.in/yaml/v4"
)

type snapcraftMatcherConfig struct{}
type snapcraftParser struct{}

func newSnapcraftParser(snapcraftMatcherConfig) (sourceAnalyzer, error) {
	return snapcraftParser{}, nil
}

func (snapcraftParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	var recipe struct {
		Parts map[string]struct {
			BuildPackages []any `yaml:"build-packages"`
			StagePackages []any `yaml:"stage-packages"`
		} `yaml:"parts"`
	}
	if err := yaml.Unmarshal(content, &recipe); err != nil {
		return sourceAnalyzerResult{}, fmt.Errorf("parse Snapcraft recipe %q: %w", path, err)
	}

	var deps []DependencyReference
	var incomplete []string
	for _, name := range slices.Sorted(maps.Keys(recipe.Parts)) {
		part := recipe.Parts[name]
		for _, group := range []struct {
			field    string
			scope    DependencyScope
			packages []any
		}{
			{"build-packages", ScopeBuild, part.BuildPackages},
			{"stage-packages", ScopeRuntime, part.StagePackages},
		} {
			sourceGroup := "parts." + name + "." + group.field
			for i, entry := range group.packages {
				raw, _ := entry.(string)
				dep, ok := installPackage("deb", raw)
				if !ok {
					incomplete = append(incomplete, fmt.Sprintf("%s[%d]: expected a literal Debian package", sourceGroup, i))
					continue
				}
				dep.SourceGroup = sourceGroup
				dep.Relationship = RelationshipDirect
				dep.Scope = group.scope
				deps = append(deps, dep)
			}
		}
	}
	return semanticAnalyzerResult(deps, incomplete), nil
}
