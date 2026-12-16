package analyze

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v4"
)

type cloudFormationParser struct{}

func newCloudFormationParser(struct{}) (sourceAnalyzer, error) { return cloudFormationParser{}, nil }

// Paths start under Properties. A star traverses an array, never arbitrary keys.
var cloudFormationImages = map[string][]string{
	"AWS::ECS::TaskDefinition":  {"ContainerDefinitions.*.Image"},
	"AWS::AppRunner::Service":   {"SourceConfiguration.ImageRepository.ImageIdentifier"},
	"AWS::Batch::JobDefinition": {"ContainerProperties.Image", "NodeProperties.NodeRangeProperties.*.Container.Image"},
	"AWS::CodeBuild::Project":   {"Environment.Image"},
	"AWS::SageMaker::Model":     {"PrimaryContainer.Image", "Containers.*.Image"},
	"AWS::Lightsail::Container": {"ContainerServiceDeployment.Containers.*.Image"},
}

func (cloudFormationParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	if !bytes.Contains(content, []byte("AWS::")) || !bytes.Contains(content, []byte("Resources")) || !bytes.Contains(content, []byte("Image")) {
		return sourceAnalyzerResult{}, nil
	}
	if strings.EqualFold(filepath.Ext(path), ".json") && !json.Valid(content) {
		return sourceAnalyzerResult{}, nil
	}
	var doc yaml.Node
	if yaml.Unmarshal(content, &doc) != nil || len(doc.Content) != 1 {
		return sourceAnalyzerResult{}, nil
	}
	resources := templateField(doc.Content[0], "Resources")
	if resources == nil || resources.Kind != yaml.MappingNode || resources.ShortTag() != "!!map" {
		return sourceAnalyzerResult{}, nil
	}
	var deps []DependencyReference
	var incomplete []string
	for i := 0; i < len(resources.Content); i += 2 {
		name, resource := resources.Content[i], resources.Content[i+1]
		typ := templateField(resource, "Type")
		if typ == nil || typ.ShortTag() != "!!str" || name.Kind != yaml.ScalarNode {
			continue
		}
		for _, pattern := range cloudFormationImages[typ.Value] {
			group := "Resources." + name.Value + ".Properties"
			templateImages(templateField(resource, "Properties"), group, strings.Split(pattern, "."), func(node *yaml.Node, field string) {
				if node.ShortTag() == "!!str" {
					if dep, ok := literalContainerImage(node.Value, field); ok {
						deps = append(deps, dep)
						return
					}
				}
				incomplete = append(incomplete, field+" is not a literal registry image")
			})
		}
	}
	if len(deps) == 0 && len(incomplete) == 0 {
		return sourceAnalyzerResult{}, nil
	}
	sortDependencyReferences(deps)
	return semanticAnalyzerResult(deps, incomplete), nil
}

func templateField(node *yaml.Node, key string) *yaml.Node {
	if node == nil || node.Kind != yaml.MappingNode || node.ShortTag() != "!!map" {
		return nil
	}
	var result *yaml.Node
	for i := 0; i < len(node.Content); i += 2 {
		if node.Content[i].Value == key {
			if result != nil {
				return nil
			}
			result = node.Content[i+1]
		}
	}
	return result
}

func templateImages(node *yaml.Node, group string, path []string, visit func(*yaml.Node, string)) {
	if node == nil {
		return
	}
	if len(path) == 0 {
		visit(node, group)
		return
	}
	if path[0] == "*" {
		if node.Kind == yaml.SequenceNode && node.ShortTag() == "!!seq" {
			for i, item := range node.Content {
				templateImages(item, fmt.Sprintf("%s[%d]", group, i), path[1:], visit)
			}
		}
		return
	}
	templateImages(templateField(node, path[0]), group+"."+path[0], path[1:], visit)
}
