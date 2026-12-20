package analyze

import (
	"bytes"
	"fmt"
	"io"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v4"
)

type buildkiteParser struct{}

func newBuildkiteParser(struct{}) (sourceAnalyzer, error) { return buildkiteParser{}, nil }

var buildkitePlugin = regexp.MustCompile(`^([a-zA-Z0-9][a-zA-Z0-9_-]*/)?([a-zA-Z0-9][a-zA-Z0-9._-]*)#([a-zA-Z0-9][a-zA-Z0-9._+-]*)$`)

func buildkitePluginReference(raw, group string) (DependencyReference, bool) {
	m := buildkitePlugin.FindStringSubmatch(raw)
	if m == nil {
		return DependencyReference{}, false
	}
	owner := m[1]
	if owner == "" {
		owner = "buildkite-plugins/"
	}
	name := strings.ToLower(owner + m[2] + "-buildkite-plugin")
	ref := m[3]
	attrs := map[string]string{"alias": m[1] + m[2], "source_ref": ref, "source_url": "https://github.com/" + name}
	if githubFullSHA.MatchString(ref) {
		attrs["source_ref_kind"] = "revision"
	} else if githubVersionLabel.MatchString(ref) {
		attrs["source_ref_kind"] = "tag"
	}
	return DependencyReference{Raw: raw, Name: name, SourceGroup: group, VersionConstraint: ref, Relationship: RelationshipDirect, Scope: ScopeBuild, OriginKind: OriginGit, Attributes: attrs}, true
}

type buildkitePipeline struct {
	deps  []DependencyReference
	notes []string
}

func (p *buildkitePipeline) plugins(value any, group string) {
	if value == nil {
		return
	}
	entries, ok := value.([]any)
	if !ok {
		p.notes = append(p.notes, "expected a Buildkite plugin list in "+group)
		return
	}
	for i, entry := range entries {
		raw, _ := entry.(string)
		if config, ok := asStringMap(entry); ok && len(config) == 1 {
			for key := range config {
				raw = key
			}
		}
		path := fmt.Sprintf("%s[%d]", group, i)
		dep, ok := buildkitePluginReference(raw, path)
		if !ok {
			p.notes = append(p.notes, "unsupported Buildkite plugin in "+path)
			continue
		}
		p.deps = append(p.deps, dep)
	}
}

func (p *buildkitePipeline) steps(value any, group string, depth int) {
	steps, _ := value.([]any)
	if depth > 64 {
		p.notes = append(p.notes, "Buildkite step nesting limit exceeded")
		return
	}
	for i, item := range steps {
		step, _ := asStringMap(item)
		path := fmt.Sprintf("%s[%d]", group, i)
		p.plugins(step["plugins"], path+".plugins")
		if children, ok := step["steps"]; ok {
			p.steps(children, path+".steps", depth+1)
		}
	}
}

func (buildkiteParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	var p buildkitePipeline
	decoder := yaml.NewDecoder(bytes.NewReader(content))
	for {
		var doc any
		if err := decoder.Decode(&doc); err != nil {
			if err == io.EOF {
				break
			}
			return sourceAnalyzerResult{}, fmt.Errorf("parse Buildkite pipeline %q: %w", path, err)
		}
		root, _ := asStringMap(doc)
		if root["kind"] == nil {
			p.steps(root["steps"], "steps", 0)
			continue
		}
		// Backstage resources may wrap a Buildkite pipeline definition.
		spec, _ := asStringMap(root["spec"])
		impl, _ := asStringMap(spec["implementation"])
		if root["kind"] == "Resource" && root["apiVersion"] == "backstage.io/v1alpha1" && spec["type"] == "buildkite-pipeline" && impl["kind"] == "Pipeline" && impl["apiVersion"] == "buildkite.elastic.dev/v1" {
			config, _ := asStringMap(impl["spec"])
			p.plugins(config["initial_step_plugins"], "spec.implementation.spec.initial_step_plugins")
		}
	}
	if len(p.deps) == 0 && len(p.notes) == 0 {
		return sourceAnalyzerResult{}, nil
	}
	return semanticAnalyzerResult(p.deps, p.notes), nil
}
