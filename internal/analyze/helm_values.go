package analyze

import (
	"fmt"
	"strings"

	"github.com/distribution/reference"
	"go.yaml.in/yaml/v4"
)

type helmValuesConfig struct{}
type helmValuesParser struct{}

func newHelmValuesParser(helmValuesConfig) (sourceAnalyzer, error) {
	return helmValuesParser{}, nil
}

func (helmValuesParser) Analyze(_ string, content []byte) (sourceAnalyzerResult, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(content, &doc); err != nil || len(doc.Content) == 0 {
		return sourceAnalyzerResult{}, nil
	}
	var deps []DependencyReference
	var incomplete []string
	var walk func(*yaml.Node, string, bool)
	walk = func(node *yaml.Node, path string, collection bool) {
		switch node.Kind {
		case yaml.SequenceNode:
			for i, element := range node.Content {
				walk(element, fmt.Sprintf("%s[%d]", path, i), collection)
			}
		case yaml.MappingNode:
			for i := 0; i < len(node.Content); i += 2 {
				key, v := node.Content[i].Value, node.Content[i+1]
				field := key
				if path != "" {
					field = path + "." + key
				}
				if key == "image" || strings.HasSuffix(key, "Image") || collection && v.Kind == yaml.MappingNode {
					raw := helmImage(v)
					if raw != "" {
						dep, ok := dockerImageDependency(raw)
						if _, err := reference.Parse(raw); err != nil || !ok {
							incomplete = append(incomplete, field+" is not a literal container image")
						} else {
							dep.SourceGroup = field
							dep.Relationship = RelationshipDirect
							dep.Scope = ScopeRuntime
							deps = append(deps, dep)
						}
					}
				}
				walk(v, field, key == "images")
			}
		}
	}
	walk(doc.Content[0], "", false)
	if len(deps) == 0 {
		return sourceAnalyzerResult{}, nil
	}
	return semanticAnalyzerResult(deps, incomplete), nil
}

// Keep numeric-looking tags such as 3.10 in their original spelling.
func helmImage(node *yaml.Node) string {
	if node.Kind == yaml.ScalarNode && node.ShortTag() == "!!str" {
		return node.Value
	}
	if node.Kind != yaml.MappingNode {
		return ""
	}
	var registry, repo, tag, digest string
	for i := 0; i < len(node.Content); i += 2 {
		value := node.Content[i+1]
		if value.Kind != yaml.ScalarNode || value.ShortTag() == "!!null" {
			continue
		}
		switch node.Content[i].Value {
		case "registry":
			registry = value.Value
		case "repository":
			repo = value.Value
		case "tag":
			tag = value.Value
		case "digest":
			digest = value.Value
		}
	}
	if repo == "" {
		return ""
	}
	if registry != "" {
		repo = strings.TrimSuffix(registry, "/") + "/" + repo
	}
	if tag != "" {
		repo += ":" + tag
	}
	if digest != "" {
		repo += "@" + digest
	}
	return repo
}
