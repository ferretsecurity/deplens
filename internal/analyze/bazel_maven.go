package analyze

import (
	"regexp"
	"strings"

	sitter "github.com/tree-sitter/go-tree-sitter"
)

const bazelJVMRules = "@rules_jvm_external//:defs.bzl"

var bazelMavenCoordinate = regexp.MustCompile(`^(?:\w[\w.-]*:){2,4}\w[\w.-]*(?:\+[\w.-]+)?$`)

func bazelMavenArtifacts(args *sitter.Node, content []byte, group string, scope DependencyScope) ([]DependencyReference, bool) {
	var list *sitter.Node
	for _, arg := range namedChildren(args) {
		if arg.Kind() == "comment" {
			continue
		}
		if arg.Kind() != "keyword_argument" {
			return nil, false
		}
		if arg.ChildByFieldName("name").Utf8Text(content) != "artifacts" {
			continue
		}
		if list != nil {
			return nil, false
		}
		list = arg.ChildByFieldName("value")
	}
	if list == nil || list.Kind() != "list" {
		return nil, false
	}
	var deps []DependencyReference
	complete := true
	for _, item := range namedChildren(list) {
		if item.Kind() == "comment" {
			continue
		}
		raw, ok := pythonDependencyStringLiteral(item.Utf8Text(content))
		if !ok || !bazelMavenCoordinate.MatchString(raw) {
			complete = false
			continue
		}
		// Maven coordinates place packaging and classifier before the version.
		parts := strings.Split(raw, ":")
		d := DependencyReference{
			Raw: raw, Name: parts[0] + ":" + parts[1], PackageType: "maven",
			OriginKind: OriginRegistry, Relationship: RelationshipDirect,
			Scope: scope, SourceGroup: group,
			VersionConstraint: normalizeMavenManifestConstraint(parts[len(parts)-1]),
		}
		if len(parts) >= 4 {
			d.Attributes = map[string]string{"type": parts[2]}
		}
		if len(parts) == 5 {
			d.Attributes["classifier"] = parts[3]
		}
		deps = append(deps, d)
	}
	return deps, complete
}
