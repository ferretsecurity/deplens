package analyze

import (
	"strings"

	sitter "github.com/tree-sitter/go-tree-sitter"
)

// A group copied into a new extra already contributes all its requirements.
// Keep only newly declared literals so repeated list additions stay linear.
func pythonUpdatedExtras(statements []*sitter.Node, call *sitter.Node, source []byte, name string) ([]string, bool) {
	known := map[string]bool{}
	var requirements []string
	initialized, updated := false, false
	for _, stmt := range statements {
		if !pythonMayAccessExtraGroups(stmt, source, name) {
			continue
		}
		if stmt.Kind() != "expression_statement" || stmt.NamedChildCount() != 1 || stmt.NamedChild(0).Kind() != "assignment" {
			return nil, false
		}
		assignment := stmt.NamedChild(0)
		left, right := assignment.ChildByFieldName("left"), assignment.ChildByFieldName("right")
		if right == nil || left == nil || assignment.ChildCount() != 3 {
			return nil, false
		}
		if !initialized {
			if left.Kind() != "identifier" || left.Utf8Text(source) != name || right.Kind() != "dictionary" {
				return nil, false
			}
			for _, pair := range namedChildren(right) {
				if pair.Kind() == "comment" {
					continue
				}
				if pair.Kind() != "pair" {
					return nil, false
				}
				key, ok := pythonExtraKey(pair.ChildByFieldName("key"), source)
				items, readable := pythonStringListLiteral(stripPythonCallComments(pair.ChildByFieldName("value").Utf8Text(source)))
				if !ok || known[key] || !readable {
					return nil, false
				}
				known[key] = true
				requirements = append(requirements, items...)
			}
			initialized = true
			continue
		}
		key, ok := pythonExtraSubscript(left, source, name)
		if !ok || known[key] {
			return nil, false
		}
		if !collectPythonAddedRequirements(right, source, name, known, &requirements) {
			return nil, false
		}
		known[key] = true
		updated = true
	}
	// Reject aliases and mutations in other arguments to the same setup call.
	for _, arg := range namedChildren(call.ChildByFieldName("arguments")) {
		if arg.Kind() == "keyword_argument" && arg.ChildByFieldName("name").Utf8Text(source) == "extras_require" && arg.ChildByFieldName("value").Utf8Text(source) == name {
			continue
		}
		if pythonMayAccessExtraGroups(arg, source, name) {
			return nil, false
		}
	}
	return requirements, updated
}

func pythonMayAccessExtraGroups(node *sitter.Node, source []byte, name string) bool {
	found := false
	walkNamedNodes(node, func(n *sitter.Node) bool {
		switch n.Kind() {
		case "wildcard_import":
			found = true
		case "identifier":
			switch n.Utf8Text(source) {
			case name, "exec", "globals", "locals", "vars":
				found = true
			}
		}
		return !found
	})
	return found
}

func pythonExtraKey(node *sitter.Node, source []byte) (string, bool) {
	text := node.Utf8Text(source)
	if strings.Contains(text, "\\") {
		return "", false
	}
	return pythonDependencyStringLiteral(text)
}

func pythonExtraSubscript(n *sitter.Node, source []byte, name string) (string, bool) {
	if n.Kind() != "subscript" || n.ChildCount() != 4 || n.ChildByFieldName("value").Utf8Text(source) != name {
		return "", false
	}
	return pythonExtraKey(n.ChildByFieldName("subscript"), source)
}

func collectPythonAddedRequirements(n *sitter.Node, source []byte, name string, known map[string]bool, requirements *[]string) bool {
	switch n.Kind() {
	case "list":
		items, ok := pythonStringListLiteral(stripPythonCallComments(n.Utf8Text(source)))
		*requirements = append(*requirements, items...)
		return ok
	case "subscript":
		key, ok := pythonExtraSubscript(n, source, name)
		return ok && known[key]
	case "parenthesized_expression":
		return n.NamedChildCount() == 1 && collectPythonAddedRequirements(n.NamedChild(0), source, name, known, requirements)
	case "binary_operator":
		return n.ChildByFieldName("operator").Kind() == "+" &&
			collectPythonAddedRequirements(n.ChildByFieldName("left"), source, name, known, requirements) &&
			collectPythonAddedRequirements(n.ChildByFieldName("right"), source, name, known, requirements)
	}
	return false
}
