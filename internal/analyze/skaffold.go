package analyze

import (
	"bytes"
	"fmt"
	"io"
	"maps"
	"regexp"

	"github.com/distribution/reference"
	"go.yaml.in/yaml/v4"
)

type skaffoldConfig struct{}
type skaffoldParser struct{}

func newSkaffoldParser(skaffoldConfig) (sourceAnalyzer, error) { return skaffoldParser{}, nil }

var skaffoldV4 = regexp.MustCompile(`^skaffold/v4(beta[1-9][0-9]*)?$`)

type skaffoldImage struct {
	Image any `yaml:"image"`
}

type skaffoldPipeline struct {
	Build struct {
		Artifacts []struct {
			Image    string          `yaml:"image"`
			Requires []skaffoldImage `yaml:"requires"`
		} `yaml:"artifacts"`
	} `yaml:"build"`
	CustomActions []struct {
		Containers []skaffoldImage `yaml:"containers"`
	} `yaml:"customActions"`
	Verify []struct {
		Container skaffoldImage `yaml:"container"`
	} `yaml:"verify"`
}

func (skaffoldParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	if !bytes.Contains(content, []byte("skaffold/v4")) || !bytes.Contains(content, []byte("image")) {
		return sourceAnalyzerResult{}, nil
	}
	var deps []DependencyReference
	var messages []string
	decoder := yaml.NewDecoder(bytes.NewReader(content))
	for {
		var doc struct {
			APIVersion string             `yaml:"apiVersion"`
			Kind       string             `yaml:"kind"`
			Pipeline   skaffoldPipeline   `yaml:",inline"`
			Profiles   []skaffoldPipeline `yaml:"profiles"`
		}
		err := decoder.Decode(&doc)
		if err == io.EOF {
			break
		}
		if err != nil {
			if len(deps)+len(messages) > 0 {
				messages = append(messages, fmt.Sprintf("parse %q: %v", path, err))
			}
			break
		}
		if doc.Kind != "Config" || !skaffoldV4.MatchString(doc.APIVersion) {
			continue
		}
		base := doc.Pipeline.inputs("", map[string]bool{}, &deps, &messages)
		for i, profile := range doc.Profiles {
			profile.inputs(fmt.Sprintf("profiles[%d].", i), maps.Clone(base), &deps, &messages)
		}
	}
	if len(deps)+len(messages) == 0 {
		return sourceAnalyzerResult{}, nil
	}
	sortDependencyReferences(deps)
	return semanticAnalyzerResult(deps, messages), nil
}

func (p skaffoldPipeline) inputs(prefix string, outputs map[string]bool, deps *[]DependencyReference, messages *[]string) map[string]bool {
	for _, artifact := range p.Build.Artifacts {
		if artifact.Image != "" {
			outputs[artifact.Image] = true
		}
	}
	add := func(input skaffoldImage, group string, scope DependencyScope, localOnly bool) {
		if input.Image == nil {
			return
		}
		raw, _ := input.Image.(string)
		dep, ok := dockerImageDependency(raw)
		if _, err := reference.Parse(raw); !ok || err != nil {
			*messages = append(*messages, prefix+group+" is not a literal container image")
			return
		}
		if outputs[raw] {
			dep.OriginKind = OriginWorkspace
		} else if localOnly {
			*messages = append(*messages, prefix+group+" has no matching build artifact")
			return
		}
		dep.SourceGroup = prefix + group
		dep.Scope = scope
		dep.Relationship = RelationshipDirect
		*deps = append(*deps, dep)
	}
	for i, artifact := range p.Build.Artifacts {
		for j, input := range artifact.Requires {
			add(input, fmt.Sprintf("build.artifacts[%d].requires[%d].image", i, j), ScopeBuild, true)
		}
	}
	for i, action := range p.CustomActions {
		for j, input := range action.Containers {
			add(input, fmt.Sprintf("customActions[%d].containers[%d].image", i, j), ScopeBuild, false)
		}
	}
	for i, check := range p.Verify {
		add(check.Container, fmt.Sprintf("verify[%d].container.image", i), ScopeTest, false)
	}
	return outputs
}
