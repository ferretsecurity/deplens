package analyze

import (
	"fmt"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v4"
)

type ansibleConfig struct{}
type ansibleParser struct{}

func newAnsibleParser(ansibleConfig) (sourceAnalyzer, error) { return ansibleParser{}, nil }

var galaxyGitSCP = regexp.MustCompile(`^git@[a-zA-Z0-9][a-zA-Z0-9.-]*:[^@:/][^@]*$`)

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
				if err := item.Decode(&req); err != nil {
					incomplete = append(incomplete, "invalid "+group+" requirement")
					continue
				}
				if dep, ok := req.gitReference(group); ok {
					deps = append(deps, dep)
					continue
				}
				if req.SCM != "" || (req.Type != "" && req.Type != "galaxy") {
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

// A role's name can be a local alias. Only src identifies its repository.
func (req galaxyRequirement) gitReference(group string) (DependencyReference, bool) {
	var raw string
	switch {
	case group == "roles" && req.Type == "" && (req.SCM == "git" || req.SCM == "" && strings.HasPrefix(req.Src, "git+")):
		raw = req.Src
	case group == "collections" && req.Type == "git" && req.SCM == "" && req.Src == "":
		raw = req.Name
	default:
		return DependencyReference{}, false
	}
	source := strings.TrimPrefix(raw, "git+")
	if strings.ContainsAny(source+req.Version, "{}$ \t\r\n?#") {
		return DependencyReference{}, false
	}
	if !galaxyGitSCP.MatchString(source) && !galaxyGitURL(source) {
		return DependencyReference{}, false
	}
	attrs := map[string]string{"source_url": source}
	if req.Version != "" {
		attrs["source_ref"] = req.Version
		attrs["source_ref_kind"] = "revision"
	}
	return DependencyReference{Name: source, Raw: raw, Attributes: attrs, SourceGroup: group,
		OriginKind: OriginGit, Relationship: RelationshipDirect, Scope: ScopeRuntime}, true
}

func galaxyGitURL(source string) bool {
	u, err := url.Parse(source)
	if err != nil || strings.Trim(u.Path, "/") == "" {
		return false
	}
	if u.User != nil {
		_, password := u.User.Password()
		if u.Scheme != "ssh" || u.User.Username() != "git" || password {
			return false
		}
	}
	switch u.Scheme {
	case "https", "http", "ssh", "git":
		if u.Hostname() == "" {
			return false
		}
	case "file":
		if u.Host != "" || !strings.HasPrefix(source, "file:///") {
			return false
		}
	default:
		return false
	}
	return true
}
