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
	if !bytes.Contains(content, []byte(bazelHTTPRules)) || !bytes.Contains(content, []byte("http_archive")) {
		return sourceAnalyzerResult{}, nil
	}
	statements := func(root *sitter.Node) []*sitter.Node {
		if !loadsBazelArchive(root, content) {
			return nil
		}
		var calls []*sitter.Node
		shadowed := false
		walkNamedNodes(root, func(n *sitter.Node) bool {
			switch n.Kind() {
			case "expression_statement":
				calls = append(calls, n)
			case "identifier":
				// Ignore files that could bind a different function to this name.
				if n.Utf8Text(content) != "http_archive" {
					return true
				}
				switch n.Parent().Kind() {
				case "call", "argument_list", "attribute":
				default:
					shadowed = true
				}
			}
			return !shadowed
		})
		if shadowed {
			return nil
		}
		return calls
	}
	result, err := bazelCalls(path, content, statements, "http_archive", bazelArchive)
	if len(result.Dependencies) == 0 && len(result.Diagnostics) == 0 {
		return sourceAnalyzerResult{}, nil
	}
	return result, err
}

func loadsBazelArchive(root *sitter.Node, content []byte) bool {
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
				if !ok || value != bazelHTTPRules {
					break
				}
				first = false
			} else if ok && value == "http_archive" {
				return true
			}
		}
	}
	return false
}
