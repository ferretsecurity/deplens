package analyze

import (
	"slices"
	"strings"

	sitter "github.com/tree-sitter/go-tree-sitter"
)

// A group copied into a new extra already contributes all its requirements.
// Keep only newly declared literals so repeated list additions stay linear.
func pythonUpdatedExtras(statements []*sitter.Node, call *sitter.Node, source []byte, name string) ([]string, bool) {
	known := map[string]bool{}
	var requirements []string
	// A fresh list that only extends each existing group adds no new declarations.
	combined, hasCombined := pythonCombinedExtraTail(statements, source, name)
	names := []string{name}
	if hasCombined {
		statements = statements[:len(statements)-3]
		names = append(names, combined.list, combined.item)
	}
	initialized, updated := false, false
	for _, stmt := range statements {
		if !pythonMayAccessExtraGroups(stmt, source, names, hasCombined && !initialized) {
			continue
		}
		left, right := pythonPlainAssignment(stmt)
		if left == nil {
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
	if hasCombined {
		if !initialized || known[combined.key] {
			return nil, false
		}
		updated = true
	}
	// Reject aliases and mutations in other arguments to the same setup call.
	for _, arg := range namedChildren(call.ChildByFieldName("arguments")) {
		if arg.Kind() == "keyword_argument" && arg.ChildByFieldName("name").Utf8Text(source) == "extras_require" && arg.ChildByFieldName("value").Utf8Text(source) == name {
			continue
		}
		if pythonMayAccessExtraGroups(arg, source, names, false) {
			return nil, false
		}
	}
	return requirements, updated
}

func pythonMayAccessExtraGroups(node *sitter.Node, source []byte, names []string, beforeCombinedMapping bool) bool {
	found := false
	walkNamedNodes(node, func(n *sitter.Node) bool {
		if found {
			return false
		}
		switch n.Kind() {
		case "wildcard_import":
			found = true
		case "identifier":
			id := n.Utf8Text(source)
			switch id {
			case "exec":
				found = !beforeCombinedMapping || !pythonExecIntoSeparateLocals(n)
			case "globals", "locals", "vars":
				found = true
			default:
				found = slices.Contains(names, id)
			}
		}
		return !found
	})
	return found
}

// Allow loading metadata into an explicit locals dictionary before the fresh
// extras mapping exists. Deferred calls can still access that mapping later.
func pythonExecIntoSeparateLocals(id *sitter.Node) bool {
	call := id.Parent()
	if call.Kind() != "call" || !call.ChildByFieldName("function").Equals(*id) {
		return false
	}
	args := call.ChildByFieldName("arguments")
	if args.NamedChildCount() != 3 || args.NamedChild(1).Kind() != "none" || args.NamedChild(2).Kind() != "identifier" {
		return false
	}
	for parent := call.Parent(); parent != nil; parent = parent.Parent() {
		switch parent.Kind() {
		case "module":
			return true
		case "expression_statement", "block", "with_statement":
		default:
			return false
		}
	}
	return false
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

type pythonCombinedExtra struct {
	key, list, item string
}

// Match a fresh list filled from the mapping's values and assigned to a new key:
//
//	total = []
//	for group in extras.values():
//	    total.extend(group)
//	extras["all"] = total
func pythonCombinedExtraTail(stmts []*sitter.Node, source []byte, name string) (pythonCombinedExtra, bool) {
	var zero pythonCombinedExtra
	if len(stmts) < 3 {
		return zero, false
	}
	tail := stmts[len(stmts)-3:]
	loop := tail[1]
	if loop.Kind() != "for_statement" || loop.Child(0).Kind() != "for" || loop.ChildByFieldName("alternative") != nil {
		return zero, false
	}
	list, empty := pythonPlainAssignment(tail[0])
	target, value := pythonPlainAssignment(tail[2])
	if list == nil || list.Kind() != "identifier" || empty.Kind() != "list" || empty.NamedChildCount() != 0 ||
		target == nil || value.Kind() != "identifier" || value.Utf8Text(source) != list.Utf8Text(source) {
		return zero, false
	}
	key, ok := pythonExtraSubscript(target, source, name)
	item := loop.ChildByFieldName("left")
	if !ok || item.Kind() != "identifier" {
		return zero, false
	}
	total, group := list.Utf8Text(source), item.Utf8Text(source)
	if name == group || name == total || total == group {
		return zero, false
	}
	args := pythonMethodArguments(loop.ChildByFieldName("right"), source, name, "values")
	if args == nil || args.NamedChildCount() != 0 {
		return zero, false
	}
	body := slices.DeleteFunc(namedChildren(loop.ChildByFieldName("body")), func(n *sitter.Node) bool { return n.Kind() == "comment" })
	if len(body) != 1 || body[0].Kind() != "expression_statement" || body[0].NamedChildCount() != 1 {
		return zero, false
	}
	args = pythonMethodArguments(body[0].NamedChild(0), source, total, "extend")
	if args == nil || args.NamedChildCount() != 1 || args.NamedChild(0).Utf8Text(source) != group {
		return zero, false
	}
	return pythonCombinedExtra{key: key, list: total, item: group}, true
}

func pythonPlainAssignment(stmt *sitter.Node) (left, right *sitter.Node) {
	if stmt.Kind() != "expression_statement" || stmt.NamedChildCount() != 1 {
		return nil, nil
	}
	a := stmt.NamedChild(0)
	if a.Kind() != "assignment" || a.ChildCount() != 3 || a.Child(1).Kind() != "=" {
		return nil, nil
	}
	return a.ChildByFieldName("left"), a.ChildByFieldName("right")
}

func pythonMethodArguments(call *sitter.Node, source []byte, receiver, method string) *sitter.Node {
	if call.Kind() != "call" {
		return nil
	}
	fn := call.ChildByFieldName("function")
	if fn.Kind() != "attribute" || fn.ChildByFieldName("object").Utf8Text(source) != receiver || fn.ChildByFieldName("attribute").Utf8Text(source) != method {
		return nil
	}
	return call.ChildByFieldName("arguments")
}
