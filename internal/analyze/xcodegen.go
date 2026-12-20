package analyze

import (
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"
)

type xcodeGenParser struct{}

func newXcodeGenParser(struct{}) (sourceAnalyzer, error) { return xcodeGenParser{}, nil }

func (xcodeGenParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(content, &doc); err != nil {
		return sourceAnalyzerResult{}, fmt.Errorf("parse XcodeGen project %q: %w", path, err)
	}
	if len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return sourceAnalyzerResult{}, nil
	}
	var project struct {
		Name     yaml.Node
		Targets  yaml.Node
		Packages yaml.Node
	}
	if err := doc.Decode(&project); err != nil {
		return sourceAnalyzerResult{}, fmt.Errorf("parse XcodeGen project %q: %w", path, err)
	}
	if project.Name.ShortTag() != "!!str" || strings.TrimSpace(project.Name.Value) == "" || project.Targets.Kind != yaml.MappingNode || project.Packages.Kind != yaml.MappingNode {
		return sourceAnalyzerResult{}, nil
	}
	var packages map[string]yaml.Node
	if err := project.Packages.Decode(&packages); err != nil {
		return sourceAnalyzerResult{}, err
	}
	var deps []DependencyReference
	var notes []string
	for _, alias := range slices.Sorted(maps.Keys(packages)) {
		node := packages[alias]
		dep, ok := xcodeGenDependency(alias, node)
		if !ok {
			notes = append(notes, "unsupported XcodeGen package "+alias)
			continue
		}
		deps = append(deps, dep)
	}
	return semanticAnalyzerResult(deps, notes), nil
}

func xcodeGenDependency(name string, node yaml.Node) (DependencyReference, bool) {
	var spec map[string]yaml.Node
	if node.Kind != yaml.MappingNode || node.Decode(&spec) != nil || strings.TrimSpace(name) == "" || !xcodeGenLiteral(name) {
		return DependencyReference{}, false
	}
	local, remote := spec["path"].Value, spec["url"].Value
	if (local == "") == (remote == "") || !xcodeGenLiteral(local+remote) {
		return DependencyReference{}, false
	}
	dep := DependencyReference{Name: name, Raw: name, SourceGroup: "packages", Relationship: RelationshipDirect, Scope: ScopeRuntime}
	if local != "" {
		if spec["path"].Tag != "!!str" {
			return DependencyReference{}, false
		}
		dep.OriginKind = OriginPath
		dep.Attributes = map[string]string{"source_path": local}
	} else {
		u, err := url.Parse(remote)
		if spec["url"].Tag != "!!str" || err != nil || u.Hostname() == "" || u.Path == "" || (u.Scheme != "https" && u.Scheme != "http" && u.Scheme != "ssh" && u.Scheme != "git") {
			return DependencyReference{}, false
		}
		dep.OriginKind = OriginGit
		dep.Attributes = map[string]string{"source_url": remote}
	}
	for _, key := range []string{"from", "version", "exactVersion", "majorVersion", "minorVersion", "branch", "revision", "minVersion", "maxVersion"} {
		field, ok := spec[key]
		if !ok {
			continue
		}
		v := field.Value
		if local != "" || !xcodeGenLiteral(v) || (field.Tag != "!!str" && field.Tag != "!!float" && field.Tag != "!!int") {
			return DependencyReference{}, false
		}
		if key == "maxVersion" && dep.Attributes["requirement"] == "minVersion" {
			dep.Attributes["requirement"] = "range"
			dep.VersionConstraint += " - " + v
			continue
		}
		if dep.VersionConstraint != "" {
			return DependencyReference{}, false
		}
		dep.Attributes["requirement"] = key
		dep.VersionConstraint = v
	}
	if dep.VersionConstraint != "" {
		dep.Raw += "@" + dep.VersionConstraint
	}
	return dep, true
}

func xcodeGenLiteral(s string) bool {
	return strings.TrimSpace(s) != "" && !strings.ContainsAny(s, "$\r\n") && !strings.Contains(s, "{{")
}
