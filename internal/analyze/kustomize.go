package analyze

import (
	"fmt"
	"strings"

	"github.com/distribution/reference"
	"go.yaml.in/yaml/v4"
)

type kustomizeConfig struct{}
type kustomizeParser struct{}

func newKustomizeParser(kustomizeConfig) (sourceAnalyzer, error) { return kustomizeParser{}, nil }

type kustomizeImage struct {
	Name    string `yaml:"name"`
	NewName string `yaml:"newName"`
	NewTag  string `yaml:"newTag"`
	Digest  string `yaml:"digest"`
}

func (kustomizeParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	var file struct {
		APIVersion string           `yaml:"apiVersion"`
		Kind       string           `yaml:"kind"`
		Images     []kustomizeImage `yaml:"images"`
	}
	if err := yaml.Unmarshal(content, &file); err != nil {
		return sourceAnalyzerResult{}, fmt.Errorf("parse Kustomize file %q: %w", path, err)
	}
	if len(file.Images) == 0 || (file.Kind != "" && file.Kind != "Kustomization" && file.Kind != "Component") ||
		(file.APIVersion != "" && !strings.HasPrefix(file.APIVersion, "kustomize.config.k8s.io/")) {
		return sourceAnalyzerResult{}, nil
	}
	var deps []DependencyReference
	var messages []string
	for i, image := range file.Images {
		group := fmt.Sprintf("images[%d]", i)
		if strings.TrimSpace(image.Name) == "" {
			messages = append(messages, group+".name is required")
			continue
		}
		raw := image.NewName
		if raw == "" {
			raw = image.Name
		}
		if image.NewTag != "" {
			raw += ":" + image.NewTag
		}
		if image.Digest != "" {
			raw += "@" + image.Digest
		}
		parsed, err := reference.Parse(raw)
		if _, named := parsed.(reference.Named); err != nil || !named {
			messages = append(messages, group+" is not a literal image reference")
			continue
		}
		dep, ok := dockerImageDependency(raw)
		if !ok {
			messages = append(messages, group+" could not be parsed")
			continue
		}
		dep.SourceGroup = group
		dep.Relationship = RelationshipDirect
		dep.Scope = ScopeRuntime
		deps = append(deps, dep)
	}
	sortDependencyReferences(deps)
	return semanticAnalyzerResult(deps, messages), nil
}
