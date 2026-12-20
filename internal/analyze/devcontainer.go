package analyze

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/distribution/reference"
)

type devContainerParser struct{}

func newDevContainerParser(struct{}) (sourceAnalyzer, error) { return devContainerParser{}, nil }

func (devContainerParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	data, err := normalizeJSONC(content)
	if err != nil {
		return sourceAnalyzerResult{}, fmt.Errorf("parse dev container %q: %w", path, err)
	}
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		return sourceAnalyzerResult{}, fmt.Errorf("parse dev container %q: %w", path, err)
	}
	var deps []DependencyReference
	var messages []string
	add := func(raw, group string) (DependencyReference, bool) {
		dep, ok := dockerImageDependency(raw)
		if _, err := reference.Parse(raw); err != nil || !ok || group == "features" && !strings.Contains(dep.Name, "/") {
			messages = append(messages, group+": expected a literal container reference")
			return DependencyReference{}, false
		}
		dep.SourceGroup = group
		dep.Relationship = RelationshipDirect
		dep.Scope = ScopeDevelopment
		deps = append(deps, dep)
		return dep, true
	}
	if v, ok := doc["image"]; ok {
		image, _ := v.(string)
		add(image, "image")
	}
	if v, ok := doc["features"]; ok {
		features, ok := v.(map[string]any)
		if !ok {
			messages = append(messages, "features: expected an object")
		}
		for _, key := range sortedStringKeys(features) {
			options := features[key]
			switch value := options.(type) {
			case bool:
				if !value {
					continue
				}
			case string, map[string]any:
			default:
				messages = append(messages, "features: invalid feature options")
				continue
			}
			dep, ok := add(key, "features")
			if !ok {
				continue
			}
			fields, _ := options.(map[string]any)
			raw, _ := fields["version"].(string)
			if tool, ok := devContainerTool(dep.Name, raw, key); ok {
				deps = append(deps, tool)
			}
		}
	}
	if len(deps) == 0 && len(messages) == 0 {
		return sourceAnalyzerResult{}, nil
	}
	return semanticAnalyzerResult(deps, messages), nil
}

// Feature tags version the OCI artifact, independently of the installed tool.
func devContainerTool(feature, raw, key string) (DependencyReference, bool) {
	name, ok := strings.CutPrefix(feature, "ghcr.io/devcontainers/features/")
	if !ok {
		return DependencyReference{}, false
	}
	switch name {
	case "node", "go", "python", "ruby":
	default:
		return DependencyReference{}, false
	}
	version := strings.TrimPrefix(raw, "v")
	if !numericToolVersion.MatchString(version) && raw != "latest" && !(name == "node" && raw == "lts") {
		return DependencyReference{}, false
	}
	return DependencyReference{Name: name, PackageType: "generic", Raw: raw, VersionConstraint: version,
		SourceGroup: "features." + key + ".version", Scope: ScopeDevelopment, Relationship: RelationshipDirect}, true
}
