package analyze

import (
	"fmt"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v4"
)

type pipelineImages struct {
	deps  []DependencyReference
	notes []string
}

func (p *pipelineImages) image(value any, group string) {
	raw, _ := value.(string)
	d, ok := literalContainerImage(raw, group)
	if !ok {
		p.notes = append(p.notes, "unresolved image in "+group)
		return
	}
	d.Scope = ScopeBuild
	p.deps = append(p.deps, d)
}

func (p *pipelineImages) result() sourceAnalyzerResult {
	if len(p.deps) == 0 && len(p.notes) == 0 {
		return sourceAnalyzerResult{}
	}
	sortDependencyReferences(p.deps)
	return semanticAnalyzerResult(p.deps, p.notes)
}

type azurePipelinesParser struct{}

func newAzurePipelinesParser(struct{}) (sourceAnalyzer, error) { return azurePipelinesParser{}, nil }

func (azurePipelinesParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	var root map[string]any
	if err := yaml.Unmarshal(content, &root); err != nil {
		return sourceAnalyzerResult{}, fmt.Errorf("parse Azure Pipelines file %q: %w", path, err)
	}
	var p pipelineImages
	resources, _ := asStringMap(root["resources"])
	containers, _ := resources["containers"].([]any)
	aliases := make(map[string]bool)
	for i, item := range containers {
		resource, _ := asStringMap(item)
		if alias, _ := resource["container"].(string); alias != "" {
			aliases[alias] = true
		}
		if image, ok := resource["image"]; ok {
			p.image(image, fmt.Sprintf("resources.containers[%d].image", i))
		}
	}
	// Agent pools, build matrices and template arguments can all have fields
	// called image. Only inspect the job's container and container resources.
	job := func(m map[string]any, group string) {
		v, ok := m["container"]
		if !ok {
			return
		}
		if container, ok := asStringMap(v); ok {
			if image, ok := container["image"]; ok {
				p.image(image, group+".image")
			}
			return
		}
		if name, ok := v.(string); ok && aliases[name] {
			return
		}
		p.image(v, group)
	}
	jobs := func(v any, group string) {
		entries, _ := v.([]any)
		for i, val := range entries {
			m, _ := asStringMap(val)
			job(m, fmt.Sprintf("%s[%d].container", group, i))
		}
	}
	if _, ok := root["steps"].([]any); ok {
		job(root, "container")
	}
	jobs(root["jobs"], "jobs")
	stages, _ := root["stages"].([]any)
	for i, v := range stages {
		m, _ := asStringMap(v)
		jobs(m["jobs"], fmt.Sprintf("stages[%d].jobs", i))
	}
	return p.result(), nil
}

type bitbucketPipelinesParser struct{}

func newBitbucketPipelinesParser(struct{}) (sourceAnalyzer, error) {
	return bitbucketPipelinesParser{}, nil
}

func (bitbucketPipelinesParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	var root map[string]any
	if err := yaml.Unmarshal(content, &root); err != nil {
		return sourceAnalyzerResult{}, fmt.Errorf("parse Bitbucket Pipelines file %q: %w", path, err)
	}
	pipelines, ok := asStringMap(root["pipelines"])
	if !ok {
		return sourceAnalyzerResult{}, nil
	}
	var p pipelineImages
	p.bitbucketImage(root, "image")
	definitions, _ := asStringMap(root["definitions"])
	services, _ := asStringMap(definitions["services"])
	for _, key := range sortedAnyMapKeys(services) {
		service, _ := asStringMap(services[key])
		p.bitbucketImage(service, "definitions.services."+key+".image")
	}
	p.bitbucketSteps(definitions["steps"], "definitions.steps")
	p.bitbucketSteps(pipelines["default"], "pipelines.default")
	for _, kind := range []string{"branches", "pull-requests", "tags", "custom"} {
		triggers, _ := asStringMap(pipelines[kind])
		for _, key := range sortedAnyMapKeys(triggers) {
			p.bitbucketSteps(triggers[key], "pipelines."+kind+"."+key)
		}
	}
	return p.result(), nil
}

func (p *pipelineImages) bitbucketImage(entry map[string]any, group string) {
	v, ok := entry["image"]
	if !ok {
		return
	}
	if config, ok := asStringMap(v); ok {
		v = config["name"]
		group += ".name"
	}
	p.image(v, group)
}

var bitbucketPipe = regexp.MustCompile(`^([a-zA-Z0-9_-]+/[a-zA-Z0-9_-]+):([a-zA-Z0-9_][a-zA-Z0-9_.-]*)$`)

func (p *pipelineImages) bitbucketSteps(v any, group string) {
	items, _ := v.([]any)
	for i, item := range items {
		entry, _ := asStringMap(item)
		prefix := fmt.Sprintf("%s[%d]", group, i)
		for _, kind := range []string{"stage", "parallel"} {
			if nested, ok := asStringMap(entry[kind]); ok {
				p.bitbucketSteps(nested["steps"], prefix+"."+kind+".steps")
			} else if kind == "parallel" {
				p.bitbucketSteps(entry[kind], prefix+".parallel")
			}
		}
		step, _ := asStringMap(entry["step"])
		p.bitbucketImage(step, prefix+".step.image")
		for _, field := range []string{"script", "after-script"} {
			lines, _ := step[field].([]any)
			for j, line := range lines {
				action, _ := asStringMap(line)
				value, present := action["pipe"]
				if !present {
					continue
				}
				raw, _ := value.(string)
				key := fmt.Sprintf("%s.step.%s[%d].pipe", prefix, field, j)
				if image, ok := strings.CutPrefix(raw, "docker://"); ok {
					p.image(image, key)
				} else if m := bitbucketPipe.FindStringSubmatch(raw); m != nil {
					p.deps = append(p.deps, DependencyReference{Name: m[1], Raw: raw, VersionConstraint: m[2], PackageType: "generic", SourceGroup: key, Scope: ScopeBuild, Relationship: RelationshipDirect})
				} else {
					p.notes = append(p.notes, "unresolved pipe in "+key)
				}
			}
		}
	}
}
