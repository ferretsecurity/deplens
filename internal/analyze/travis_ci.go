package analyze

import (
	"fmt"
	"strings"

	"go.yaml.in/yaml/v4"
)

type travisCIConfig struct{}
type travisCIParser struct{}

func newTravisCIParser(travisCIConfig) (sourceAnalyzer, error) { return travisCIParser{}, nil }

func (travisCIParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(content, &doc); err != nil {
		return sourceAnalyzerResult{}, fmt.Errorf("parse Travis CI file %q: %w", path, err)
	}
	if len(doc.Content) == 0 {
		return semanticAnalyzerResult(nil, nil), nil
	}
	var root map[string]any
	if err := doc.Decode(&root); err != nil {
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
	mapping := doc.Content[0]
	deps = appendTravisNodeVersions(deps, mapping, "")
	for _, key := range []string{"jobs", "matrix"} {
		jobs, _ := asStringMap(root[key])
		include := githubYAMLField(mapping, key, "include")
		entries, _ := jobs["include"].([]any)
		for i, entry := range entries {
			if fields, ok := asStringMap(entry); ok {
				prefix := fmt.Sprintf("%s.include[%d].", key, i)
				add(fields, prefix)
				if include != nil && include.Kind == yaml.SequenceNode && i < len(include.Content) {
					deps = appendTravisNodeVersions(deps, include.Content[i], prefix)
				}
			}
		}
	}
	sortDependencyReferences(deps)
	return semanticAnalyzerResult(deps, messages), nil
}

// Read the YAML scalar text before numeric conversion can turn 0.10 into 0.1.
func appendTravisNodeVersions(deps []DependencyReference, mapping *yaml.Node, prefix string) []DependencyReference {
	field := githubYAMLField(mapping, "node_js")
	if field == nil {
		return deps
	}
	values := []*yaml.Node{field}
	if field.Kind == yaml.SequenceNode {
		values = field.Content
	}
	for i, item := range values {
		item = githubYAMLTarget(item)
		if item == nil || item.Kind != yaml.ScalarNode {
			continue
		}
		raw := strings.TrimSpace(item.Value)
		version := strings.TrimPrefix(raw, "v")
		if !numericToolVersion.MatchString(version) {
			if raw != "node" && raw != "stable" && !githubNodeLTS.MatchString(raw) {
				continue
			}
			version = raw
		}
		group := prefix + "node_js"
		if field.Kind == yaml.SequenceNode {
			group += fmt.Sprintf("[%d]", i)
		}
		deps = append(deps, DependencyReference{
			Name: "node", PackageType: "generic", Raw: raw, VersionConstraint: version, SourceGroup: group,
			Relationship: RelationshipDirect, Scope: ScopeBuild,
		})
	}
	return deps
}
