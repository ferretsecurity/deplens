package analyze

import (
	"bytes"
	"fmt"
	"io"

	"github.com/distribution/reference"
	"go.yaml.in/yaml/v4"
)

type woodpeckerParser struct{}

func newWoodpeckerParser(struct{}) (sourceAnalyzer, error) { return woodpeckerParser{}, nil }

func (woodpeckerParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	return parseCIImages(path, content, "Woodpecker")
}

type droneCIParser struct{}

func newDroneCIParser(struct{}) (sourceAnalyzer, error) { return droneCIParser{}, nil }

func (droneCIParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	return parseCIImages(path, content, "Drone")
}

func parseCIImages(path string, content []byte, platform string) (sourceAnalyzerResult, error) {
	sections := []string{"steps", "pipeline", "services"}
	if platform == "Drone" {
		sections = append(sections, "compose")
	} else {
		sections = append(sections, "clone")
	}
	var deps []DependencyReference
	var notes []string
	// Decode only the image field. Conditions can contain unrelated YAML merges.
	addJob := func(job *yaml.Node, group string) {
		if job.Kind != yaml.MappingNode && job.Kind != yaml.AliasNode {
			return
		}
		var step struct{ Image any }
		if err := job.Decode(&step); err != nil {
			notes = append(notes, fmt.Sprintf("invalid %s job %s: %v", platform, group, err))
			return
		}
		if step.Image == nil {
			return
		}
		raw, _ := step.Image.(string)
		d, ok := dockerImageDependency(raw)
		if _, err := reference.Parse(raw); err != nil || !ok {
			notes = append(notes, "unresolved "+platform+" image in "+group)
			return
		}
		d.SourceGroup = group + ".image"
		d.Scope = ScopeBuild
		d.Relationship = RelationshipDirect
		deps = append(deps, d)
	}
	decoder := yaml.NewDecoder(bytes.NewReader(content))
	for {
		var root map[string]yaml.Node
		if err := decoder.Decode(&root); err != nil {
			if err == io.EOF {
				break
			}
			return sourceAnalyzerResult{}, fmt.Errorf("parse %s workflow %q: %w", platform, path, err)
		}
		if platform == "Drone" {
			if kind, ok := root["kind"]; ok && kind.Value != "pipeline" {
				continue
			}
			// Legacy Drone puts the image directly on build and clone.
			for _, section := range []string{"build", "clone"} {
				job := root[section]
				addJob(&job, section)
			}
		}
		for _, section := range sections {
			jobs := root[section]
			if jobs.Kind == yaml.AliasNode {
				jobs = *jobs.Alias
			}
			switch jobs.Kind {
			case yaml.SequenceNode:
				for i, job := range jobs.Content {
					addJob(job, fmt.Sprintf("%s[%d]", section, i))
				}
			case yaml.MappingNode:
				for i := 0; i < len(jobs.Content); i += 2 {
					addJob(jobs.Content[i+1], section+"."+jobs.Content[i].Value)
				}
			}
		}
	}
	if len(deps) == 0 && len(notes) == 0 {
		return sourceAnalyzerResult{}, nil
	}
	sortDependencyReferences(deps)
	return semanticAnalyzerResult(deps, notes), nil
}
