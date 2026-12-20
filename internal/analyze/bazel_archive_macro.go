package analyze

import (
	"bytes"

	sitter "github.com/tree-sitter/go-tree-sitter"
)

type bazelArchiveMacroParser struct{}

func newBazelArchiveMacroParser(struct{}) (sourceAnalyzer, error) {
	return bazelArchiveMacroParser{}, nil
}

const bazelHTTPRules = "@bazel_tools//tools/build_defs/repo:http.bzl"

func (bazelArchiveMacroParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	if !bytes.Contains(content, []byte(bazelHTTPRules)) && !bytes.Contains(content, []byte(bazelJVMRules)) {
		return sourceAnalyzerResult{}, nil
	}
	result, err := bazelCalls(path, content, bazelMacroFile)
	if len(result.Dependencies) == 0 && len(result.Diagnostics) == 0 {
		return sourceAnalyzerResult{}, nil
	}
	return result, err
}

// A local binding can shadow an imported rule. Suppress only that rule.
func bazelStatements(root *sitter.Node, content []byte, kind bazelFileKind) ([]*sitter.Node, bool, bool) {
	statements := namedChildren(root)
	if kind == bazelModuleFile {
		return statements, false, false
	}
	archive := kind == bazelWorkspaceFile || loadsBazelRule(root, content, bazelHTTPRules, "http_archive")
	maven := loadsBazelRule(root, content, bazelJVMRules, "maven_install")
	if kind == bazelWorkspaceFile && !maven {
		return statements, archive, false
	}
	if kind == bazelMacroFile {
		statements = nil
	}
	walkNamedNodes(root, func(n *sitter.Node) bool {
		switch n.Kind() {
		case "expression_statement":
			if kind == bazelMacroFile {
				statements = append(statements, n)
			}
		case "identifier":
			switch n.Parent().Kind() {
			case "call", "argument_list", "attribute":
				return true
			}
			switch n.Utf8Text(content) {
			case "http_archive":
				archive = false
			case "maven_install":
				maven = false
			}
		}
		return archive || maven
	})
	return statements, archive, maven
}

func loadsBazelRule(root *sitter.Node, content []byte, module, symbol string) bool {
	for _, stmt := range namedChildren(root) {
		if stmt.Kind() != "expression_statement" || stmt.NamedChildCount() != 1 {
			continue
		}
		call := stmt.NamedChild(0)
		if call.Kind() != "call" || call.ChildByFieldName("function").Utf8Text(content) != "load" {
			continue
		}
		first := true
		for _, arg := range namedChildren(call.ChildByFieldName("arguments")) {
			if arg.Kind() == "comment" {
				continue
			}
			value, ok := pythonDependencyStringLiteral(arg.Utf8Text(content))
			if first {
				if !ok || value != module {
					break
				}
				first = false
			} else if ok && value == symbol {
				return true
			}
		}
	}
	return false
}
