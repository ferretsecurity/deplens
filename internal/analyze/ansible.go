package analyze

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v4"
)

type ansibleConfig struct{}
type ansibleParser struct{}

func newAnsibleParser(ansibleConfig) (sourceAnalyzer, error) { return ansibleParser{}, nil }

var galaxyName = regexp.MustCompile(`^[a-zA-Z0-9_-]+\.[a-zA-Z0-9_-]+$`)

type galaxyRequirement struct {
	Name    string
	Src     string
	Version string
	Type    string
	SCM     string
}

func (ansibleParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(content, &doc); err != nil {
		return sourceAnalyzerResult{}, fmt.Errorf("parse %q: %w", path, err)
	}
	var fields map[string]yaml.Node
	if len(doc.Content) > 0 {
		root := doc.Content[0]
		if root.Kind == yaml.SequenceNode {
			fields = map[string]yaml.Node{"roles": *root}
		} else if root.Kind == yaml.MappingNode {
			if err := root.Decode(&fields); err != nil {
				return sourceAnalyzerResult{}, err
			}
		}
	}
	var deps []DependencyReference
	var incomplete []string
	add := func(group, name, version string) {
		if !galaxyName.MatchString(name) || strings.ContainsAny(version, "{}") {
			incomplete = append(incomplete, group+" contains a non-literal Galaxy requirement")
			return
		}
		raw := name
		if version != "" {
			raw += ":" + version
		}
		deps = append(deps, DependencyReference{Raw: raw, Name: name, VersionConstraint: version, SourceGroup: group, OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeRuntime})
	}
	if strings.HasPrefix(filepath.Base(path), "galaxy.") {
		if fields["namespace"].Value == "" || fields["name"].Value == "" {
			return sourceAnalyzerResult{}, nil
		}
		d := fields["dependencies"]
		if d.Kind == yaml.MappingNode {
			for i := 0; i < len(d.Content); i += 2 {
				if d.Content[i+1].Kind != yaml.ScalarNode {
					incomplete = append(incomplete, "expected a Galaxy version constraint")
					continue
				}
				add("dependencies", d.Content[i].Value, d.Content[i+1].Value)
			}
		} else if d.Kind != 0 && d.Tag != "!!null" {
			incomplete = append(incomplete, "expected a Galaxy dependency map")
		}
	} else {
		for _, group := range []string{"roles", "collections"} {
			list := fields[group]
			if list.Kind == 0 || list.Tag == "!!null" {
				continue
			}
			if list.Kind != yaml.SequenceNode {
				incomplete = append(incomplete, group+" must be a list")
				continue
			}
			for _, item := range list.Content {
				if item.Kind == yaml.ScalarNode {
					name, v, _ := strings.Cut(item.Value, ":")
					add(group, name, v)
					continue
				}
				var req galaxyRequirement
				if err := item.Decode(&req); err != nil || req.SCM != "" || (req.Type != "" && req.Type != "galaxy") {
					incomplete = append(incomplete, "unsupported "+group+" source")
					continue
				}
				if req.Src != "" {
					req.Name = req.Src
				}
				add(group, req.Name, req.Version)
			}
		}
	}
	return semanticAnalyzerResult(deps, incomplete), nil
}
