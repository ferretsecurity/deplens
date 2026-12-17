package analyze

import (
	"regexp"
	"strings"

	"github.com/distribution/reference"
	sitter "github.com/tree-sitter/go-tree-sitter"
)

type bazelHandle struct {
	method, group string
	scope         DependencyScope
}

type bazelBindings struct {
	handles  map[string]bazelHandle
	shadowed map[string]bool
}

type bazelBindingKey struct{ factory, label, symbol string }

var bazelHandles = map[bazelBindingKey]bazelHandle{
	{"use_repo_rule", bazelGitRules, "git_repository"}:                       {group: "git_repository"},
	{"use_repo_rule", bazelGitRules, "new_git_repository"}:                   {group: "new_git_repository"},
	{"use_extension", "@rules_jvm_external//:extensions.bzl", "maven"}:       {method: "install", group: "maven.install"},
	{"use_extension", "@rules_rust//crate_universe:extension.bzl", "crate"}:  {method: "spec", group: "crate.spec"},
	{"use_extension", "@rules_rust//crate_universe:extensions.bzl", "crate"}: {method: "spec", group: "crate.spec"},
	{"use_extension", "@rules_oci//oci:extensions.bzl", "oci"}:               {method: "pull", group: "oci.pull"},
	{"use_repo_rule", "@rules_img//img:pull.bzl", "pull"}:                    {group: "img.pull"},
}

// Only a direct assignment to a known factory establishes a binding.
func (m *bazelBindings) bind(assignment *sitter.Node, content []byte) {
	left := assignment.ChildByFieldName("left")
	walkNamedNodes(left, func(n *sitter.Node) bool {
		if n.Kind() == "identifier" {
			name := n.Utf8Text(content)
			delete(m.handles, name)
			if name == "use_extension" || name == "use_repo_rule" {
				m.shadowed[name] = true
			}
		}
		return true
	})
	call := assignment.ChildByFieldName("right")
	if left.Kind() != "identifier" || assignment.Kind() != "assignment" || call.Kind() != "call" {
		return
	}
	factory := call.ChildByFieldName("function").Utf8Text(content)
	if m.shadowed[factory] || (factory != "use_extension" && factory != "use_repo_rule") {
		return
	}
	var positional []string
	scope := ScopeBuild
	seenDev := false
	for _, arg := range namedChildren(call.ChildByFieldName("arguments")) {
		if arg.Kind() == "comment" {
			continue
		}
		if len(positional) < 2 {
			value, ok := pythonDependencyStringLiteral(arg.Utf8Text(content))
			if !ok {
				return
			}
			positional = append(positional, value)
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
	if len(positional) != 2 {
		return
	}
	if handle, ok := bazelHandles[bazelBindingKey{factory, positional[0], positional[1]}]; ok {
		handle.scope = scope
		m.handles[left.Utf8Text(content)] = handle
	}
}

var bazelCrateName = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)

func bazelExtensionDependency(args *sitter.Node, content []byte, group string, scope DependencyScope) (DependencyReference, bool) {
	var empty DependencyReference
	fields := make(map[string]string)
	for _, arg := range namedChildren(args) {
		if arg.Kind() == "comment" {
			continue
		}
		if arg.Kind() != "keyword_argument" {
			return empty, false
		}
		key := arg.ChildByFieldName("name").Utf8Text(content)
		switch key {
		case "package", "version", "image", "registry", "repository", "tag", "digest":
		case "git", "path", "registries":
			return empty, false
		default:
			continue
		}
		if _, duplicate := fields[key]; duplicate {
			return empty, false
		}
		value, ok := pythonDependencyStringLiteral(arg.ChildByFieldName("value").Utf8Text(content))
		if !ok || strings.TrimSpace(value) == "" {
			return empty, false
		}
		fields[key] = value
	}
	if group == "crate.spec" {
		name, version := fields["package"], fields["version"]
		if !bazelCrateName.MatchString(name) || version == "" {
			return empty, false
		}
		return DependencyReference{PackageType: "cargo", Name: name, Raw: name + "@" + version, VersionConstraint: version,
			SourceGroup: group, OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: scope}, true
	}
	image := fields["image"]
	if group == "img.pull" {
		if fields["registry"] == "" || fields["repository"] == "" {
			return empty, false
		}
		image = fields["registry"] + "/" + fields["repository"]
	}
	if image == "" {
		return empty, false
	}
	if tag := fields["tag"]; tag != "" {
		image += ":" + tag
	}
	if digest := fields["digest"]; digest != "" {
		image += "@" + digest
	}
	if _, err := reference.Parse(image); err != nil {
		return empty, false
	}
	dep, ok := dockerImageDependency(image)
	dep.SourceGroup, dep.Scope, dep.Relationship = group, scope, RelationshipDirect
	return dep, ok
}
