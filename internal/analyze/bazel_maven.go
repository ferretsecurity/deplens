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

type bazelMavenExtensions struct {
	handles  map[string]DependencyScope
	shadowed bool
}

// Reassignment invalidates a handle even if its replacement also exposes install.
func (m *bazelMavenExtensions) bind(assignment *sitter.Node, content []byte) {
	left := assignment.ChildByFieldName("left")
	walkNamedNodes(left, func(n *sitter.Node) bool {
		if n.Kind() == "identifier" {
			name := n.Utf8Text(content)
			delete(m.handles, name)
			if name == "use_extension" {
				m.shadowed = true
			}
		}
		return true
	})
	call := assignment.ChildByFieldName("right")
	if m.shadowed || left.Kind() != "identifier" || assignment.Kind() != "assignment" || call.Kind() != "call" || call.ChildByFieldName("function").Utf8Text(content) != "use_extension" {
		return
	}
	want := []string{"@rules_jvm_external//:extensions.bzl", "maven"}
	scope := ScopeBuild
	seenDev := false
	for _, arg := range namedChildren(call.ChildByFieldName("arguments")) {
		if arg.Kind() == "comment" {
			continue
		}
		if len(want) > 0 {
			value, ok := pythonDependencyStringLiteral(arg.Utf8Text(content))
			if !ok || value != want[0] {
				return
			}
			want = want[1:]
			continue
		}
		if arg.Kind() != "keyword_argument" {
			return
		}
		if arg.ChildByFieldName("name").Utf8Text(content) == "dev_dependency" {
			if seenDev {
				return
			}
			seenDev = true
			switch arg.ChildByFieldName("value").Utf8Text(content) {
			case "True":
				scope = ScopeDevelopment
			case "False":
			default:
				return
			}
		}
	}
	if len(want) == 0 {
		m.handles[left.Utf8Text(content)] = scope
	}
}
