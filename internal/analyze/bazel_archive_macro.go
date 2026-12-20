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
	if !bytes.Contains(content, []byte(bazelHTTPRules)) && !bytes.Contains(content, []byte(bazelJVMRules)) && !bytes.Contains(content, []byte(bazelGitRules)) {
		return sourceAnalyzerResult{}, nil
	}
	result, err := bazelCalls(path, content, bazelMacroFile)
	if len(result.Dependencies) == 0 && len(result.Diagnostics) == 0 {
		return sourceAnalyzerResult{}, nil
	}
	return result, err
}

// A local binding can shadow an imported rule. Suppress only that rule.
func bazelStatements(root *sitter.Node, content []byte, kind bazelFileKind) ([]*sitter.Node, map[string]bool) {
	statements := namedChildren(root)
	if kind == bazelModuleFile {
		return statements, nil
	}
	rules := map[string]bool{
		"http_archive":       kind == bazelWorkspaceFile || loadsBazelRule(root, content, bazelHTTPRules, "http_archive"),
		"maven_install":      loadsBazelRule(root, content, bazelJVMRules, "maven_install"),
		"git_repository":     loadsBazelRule(root, content, bazelGitRules, "git_repository"),
		"new_git_repository": loadsBazelRule(root, content, bazelGitRules, "new_git_repository"),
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
			delete(rules, n.Utf8Text(content))
		}
		return true
	})
	return statements, rules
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
