package analyze

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"
)

type pulumiConfig struct{}
type pulumiParser struct{}

func newPulumiParser(pulumiConfig) (sourceAnalyzer, error) { return pulumiParser{}, nil }

var pulumiPackageName = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.-]*$`)

func (pulumiParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	var project map[string]any
	if err := yaml.Unmarshal(content, &project); err != nil {
		return sourceAnalyzerResult{}, fmt.Errorf("parse Pulumi project %q: %w", path, err)
	}
	name, _ := project["name"].(string)
	runtime, _ := project["runtime"].(string)
	if config, ok := asStringMap(project["runtime"]); ok {
		runtime, _ = config["name"].(string)
	}
	if strings.TrimSpace(name) == "" || strings.TrimSpace(runtime) == "" {
		return sourceAnalyzerResult{}, nil
	}
	resources, ok := asStringMap(project["resources"])
	if runtime != "yaml" || !ok || len(resources) == 0 {
		return sourceAnalyzerResult{Recognized: true, Analysis: identifiedAnalysis()}, nil
	}
	var deps []DependencyReference
	var messages []string
	for key, value := range resources {
		resource, _ := asStringMap(value)
		token, _ := resource["type"].(string)
		parts := strings.Split(token, ":")
		group := "resources." + key
		if len(parts) < 2 || len(parts) > 3 || parts[len(parts)-1] == "" {
			messages = append(messages, group+".type is not a literal resource type")
			continue
		}
		provider := parts[0]
		if provider == "pulumi" {
			if len(parts) != 3 || parts[1] != "providers" {
				continue
			}
			provider = parts[2]
		}
		if !pulumiPackageName.MatchString(provider) {
			messages = append(messages, group+".type has an invalid provider")
			continue
		}
		dep := DependencyReference{Raw: token, Name: provider, SourceGroup: group, Relationship: RelationshipDirect, Scope: ScopeRuntime}
		opts, _ := asStringMap(resource["options"])
		if version, exists := opts["version"]; exists {
			v, _ := version.(string)
			if strings.TrimSpace(v) == "" || strings.Contains(v, "${") {
				messages = append(messages, group+".options.version is unresolved")
			} else {
				dep.Version = v
			}
		}
		deps = append(deps, dep)
	}
	if project["packages"] != nil || project["plugins"] != nil {
		messages = append(messages, "separate Pulumi package and plugin declarations are not extracted")
	}
	sortDependencyReferences(deps)
	slices.Sort(messages)
	return semanticAnalyzerResult(deps, messages), nil
}
