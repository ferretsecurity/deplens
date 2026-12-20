package analyze

import (
	"fmt"
	"regexp"

	sitter "github.com/tree-sitter/go-tree-sitter"
	python "github.com/tree-sitter/tree-sitter-python/bindings/go"
)

type bazelModuleConfig struct{}
type bazelModuleParser struct{}

func newBazelModuleParser(bazelModuleConfig) (sourceAnalyzer, error) {
	return bazelModuleParser{}, nil
}

var bazelModuleName = regexp.MustCompile(`^[a-z](?:[a-z0-9._-]*[a-z0-9])?$`)

func (bazelModuleParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	return bazelCalls(path, content, bazelModuleFile)
}

type bazelFileKind int

const (
	bazelModuleFile bazelFileKind = iota
	bazelWorkspaceFile
	bazelMacroFile
)

func bazelCalls(path string, content []byte, kind bazelFileKind) (sourceAnalyzerResult, error) {
	// Starlark shares Python's call syntax. Inspect direct statements only,
	// without evaluating the file or following includes.
	parser := sitter.NewParser()
	defer parser.Close()
	if err := parser.SetLanguage(sitter.NewLanguage(python.Language())); err != nil {
		return sourceAnalyzerResult{}, err
	}
	tree := parser.Parse(content, nil)
	defer tree.Close()
	root := tree.RootNode()
	if root.HasError() {
		return sourceAnalyzerResult{}, fmt.Errorf("parse Bazel file %q: invalid syntax", path)
	}
	var deps []DependencyReference
	var incomplete []string
	statements, rules := bazelStatements(root, content, kind)
	extensions := bazelBindings{handles: make(map[string]bazelHandle), shadowed: make(map[string]bool)}
	for _, stmt := range statements {
		if stmt.Kind() != "expression_statement" || stmt.NamedChildCount() != 1 {
			continue
		}
		call := stmt.NamedChild(0)
		if kind == bazelModuleFile && (call.Kind() == "assignment" || call.Kind() == "augmented_assignment") {
			extensions.bind(call, content)
			continue
		}
		if call.Kind() != "call" {
			continue
		}
		fn := call.ChildByFieldName("function")
		if fn.Kind() != "identifier" && fn.Kind() != "attribute" {
			continue
		}
		args := call.ChildByFieldName("arguments")
		var dep DependencyReference
		var ok bool
		name := fn.Utf8Text(content)
		scope := ScopeBuild
		if fn.Kind() == "attribute" {
			obj := fn.ChildByFieldName("object")
			handle, bound := extensions.handles[obj.Utf8Text(content)]
			if !bound || handle.method != fn.ChildByFieldName("attribute").Utf8Text(content) {
				continue
			}
			name, scope = handle.group, handle.scope
		} else if handle, bound := extensions.handles[name]; bound {
			if handle.method != "" {
				continue
			}
			name, scope = handle.group, handle.scope
		}
		switch name {
		case "crate.spec", "oci.pull", "img.pull":
			dep, ok = bazelExtensionDependency(args, content, name, scope)
		case "bazel_dep":
			if kind != bazelModuleFile {
				continue
			}
			dep, ok = bazelDependency(args, content)
		case "git_repository", "new_git_repository":
			if kind == bazelModuleFile {
				if _, bound := extensions.handles[fn.Utf8Text(content)]; !bound {
					continue
				}
			} else if !rules[name] {
				continue
			}
			dep, ok = bazelGitRepository(args, content, name, scope)
		case "http_archive":
			if !rules[name] {
				continue
			}
			dep, ok = bazelArchive(args, content)
		case "maven_install", "maven.install":
			if name == "maven_install" && !rules[name] {
				continue
			}
			var artifacts []DependencyReference
			artifacts, ok = bazelMavenArtifacts(args, content, name, scope)
			deps = append(deps, artifacts...)
		default:
			continue
		}
		if !ok && len(incomplete) == 0 {
			incomplete = append(incomplete, "Bazel dependency arguments could not be statically extracted")
		}
		if dep.Name != "" {
			deps = append(deps, dep)
		}
	}
	sortDependencyReferences(deps)
	return semanticAnalyzerResult(deps, incomplete), nil
}

func bazelDependency(args *sitter.Node, content []byte) (DependencyReference, bool) {
	dep := DependencyReference{PackageType: "generic", SourceGroup: "bazel_dep", Relationship: RelationshipDirect, Scope: ScopeBuild}
	seen := map[string]bool{}
	complete := true
	for _, arg := range namedChildren(args) {
		if arg.Kind() == "comment" {
			continue
		}
		if arg.Kind() != "keyword_argument" {
			return DependencyReference{}, false
		}
		key := arg.ChildByFieldName("name").Utf8Text(content)
		if seen[key] {
			return DependencyReference{}, false
		}
		seen[key] = true
		value := arg.ChildByFieldName("value").Utf8Text(content)
		switch key {
		case "name":
			name, ok := pythonDependencyStringLiteral(value)
			if !ok || !bazelModuleName.MatchString(name) {
				return DependencyReference{}, false
			}
			dep.Name = name
		case "version":
			version, ok := pythonDependencyStringLiteral(value)
			if !ok {
				complete = false
				continue
			}
			dep.VersionConstraint = version
		case "dev_dependency":
			switch value {
			case "True":
				dep.Scope = ScopeDevelopment
			case "False":
			default:
				complete = false
				dep.Scope = ""
			}
		}
	}
	if dep.Name == "" {
		return DependencyReference{}, false
	}
	dep.Raw = dep.Name
	if dep.VersionConstraint != "" {
		dep.Raw += "@" + dep.VersionConstraint
	}
	return dep, complete
}
