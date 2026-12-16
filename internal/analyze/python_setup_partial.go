package analyze

import (
	"strings"

	sitter "github.com/tree-sitter/go-tree-sitter"
)

// Keep independently readable groups when a script also builds a combined
// extra. Never mark the result complete or follow an escaped mapping.
func pythonPartialExtras(stmts []*sitter.Node, call *sitter.Node, source []byte, name string, table pythonRequirementTable) []string {
	var items []string
	names := []string{name}
	known := map[string]bool{}
	conditional := map[string]bool{}
	initialized := false
	collected := map[string]bool{}
	for _, stmt := range stmts {
		if !pythonMayAccessExtraGroups(stmt, source, names, false) {
			continue
		}
		left, right := pythonPlainAssignment(stmt)
		if !initialized {
			if left == nil || left.Utf8Text(source) != name || right.Kind() != "dictionary" {
				if pythonNamespaceSafe(stmt, source, name) {
					continue
				}
				return nil
			}
			initialized = true
			for _, pair := range namedChildren(right) {
				if pair.Kind() == "comment" {
					continue
				}
				if pair.Kind() != "pair" {
					return nil
				}
				key, ok := pythonExtraKey(pair.ChildByFieldName("key"), source)
				if !ok || known[key] {
					return nil
				}
				known[key] = true
				val := pair.ChildByFieldName("value")
				if pythonMayAccessExtraGroups(val, source, names, false) {
					return nil
				}
				items = append(items, pythonGroupLiterals(val, source)...)
			}
			continue
		}
		if stmt.Kind() == "for_statement" {
			if target := pythonCollectedGroup(stmt, source, name); target != "" {
				collected[target] = true
				continue
			}
		}
		if stmt.Kind() == "with_statement" && pythonMarkerDefaults(stmt, source, name, known) {
			continue
		}
		if left != nil && left.Kind() == "identifier" && left.Utf8Text(source) != name && right.Kind() == "binary_operator" && right.ChildByFieldName("operator").Kind() == "-" {
			keys := right.ChildByFieldName("left")
			if keys.Utf8Text(source) == "set("+name+".keys())" && !pythonMayAccessExtraGroups(right.ChildByFieldName("right"), source, names, false) {
				continue
			}
		}
		if stmt.Kind() == "if_statement" {
			if !pythonConditionalExtras(stmt, source, name, known, conditional) {
				return nil
			}
			continue
		}
		if left == nil && stmt.Kind() == "expression_statement" && stmt.NamedChildCount() == 1 && stmt.NamedChild(0).Kind() == "augmented_assignment" {
			op := stmt.NamedChild(0)
			key, ok := pythonExtraSubscript(op.ChildByFieldName("left"), source, name)
			if !ok || !known[key] || op.ChildByFieldName("operator").Kind() != "+=" {
				return nil
			}
			other, ok := pythonExtraSubscript(op.ChildByFieldName("right"), source, name)
			if !ok || !known[other] {
				return nil
			}
			continue
		}
		if left == nil {
			return nil
		}
		key, ok := pythonExtraSubscript(left, source, name)
		if !ok || known[key] || conditional[key] || (right.Kind() == "identifier" && !collected[right.Utf8Text(source)]) {
			return nil
		}
		if pythonMayAccessExtraGroups(right, source, names, false) && !pythonGroupReads(right, source, name, known, conditional) {
			return nil
		}
		known[key] = true
		items = append(items, pythonGroupLiterals(right, source)...)
		if table != nil {
			items = append(items, table.group(right, source)...)
		}
	}
	for _, arg := range namedChildren(call.ChildByFieldName("arguments")) {
		if arg.Kind() == "keyword_argument" && arg.ChildByFieldName("name").Utf8Text(source) == "extras_require" && arg.ChildByFieldName("value").Utf8Text(source) == name {
			continue
		}
		if arg.Kind() == "keyword_argument" {
			if key, ok := pythonExtraSubscript(arg.ChildByFieldName("value"), source, name); ok && known[key] {
				continue
			}
		}
		if pythonMayAccessExtraGroups(arg, source, names, false) {
			return nil
		}
	}
	return items
}

func pythonGroupLiterals(val *sitter.Node, source []byte) []string {
	if val.Kind() != "list" && val.Kind() != "tuple" {
		return nil
	}
	var items []string
	for _, elem := range namedChildren(val) {
		if elem.Kind() == "string" {
			if raw, ok := pythonDependencyStringLiteral(elem.Utf8Text(source)); ok {
				items = append(items, raw)
			}
		}
	}
	return items
}

// Conditional groups can be referenced by later sums, but are never
// reported as unconditional declarations.
func pythonConditionalExtras(stmt *sitter.Node, source []byte, name string, known, conditional map[string]bool) bool {
	ok := true
	walkNamedNodes(stmt, func(n *sitter.Node) bool {
		if !ok {
			return false
		}
		if n.Kind() == "wildcard_import" {
			ok = false
			return false
		}
		if n.Kind() != "identifier" {
			return true
		}
		id := n.Utf8Text(source)
		switch id {
		case "globals", "locals", "exec", "vars":
			ok = false
			return false
		}
		if id != name {
			return true
		}
		sub := n.Parent()
		key, valid := pythonExtraSubscript(sub, source, name)
		if !valid {
			ok = false
			return false
		}
		op := sub.Parent()
		switch op.Kind() {
		case "assignment":
			ok = op.ChildByFieldName("left").Equals(*sub) && !known[key]
			conditional[key] = true
		case "augmented_assignment":
			ok = op.ChildByFieldName("operator").Kind() == "+=" && (known[key] || conditional[key])
		default:
			ok = false
		}
		return false
	})
	return ok
}

func pythonGroupReads(n *sitter.Node, source []byte, name string, known, conditional map[string]bool) bool {
	switch n.Kind() {
	case "subscript":
		key, ok := pythonExtraSubscript(n, source, name)
		return ok && (known[key] || conditional[key])
	case "parenthesized_expression":
		for _, c := range namedChildren(n) {
			if c.Kind() != "comment" && !pythonGroupReads(c, source, name, known, conditional) {
				return false
			}
		}
		return true
	case "binary_operator":
		return n.ChildByFieldName("operator").Kind() == "+" && pythonGroupReads(n.ChildByFieldName("left"), source, name, known, conditional) && pythonGroupReads(n.ChildByFieldName("right"), source, name, known, conditional)
	case "call", "list", "list_comprehension":
		return !pythonMayAccessExtraGroups(n, source, []string{name}, false) || pythonAggregateReads(n, source, name, known)
	}
	return !pythonMayAccessExtraGroups(n, source, []string{name}, false)
}

// Limit combined groups to read-only operations. Unknown calls could
// mutate a captured list even if their result is assigned to another key.
func pythonAggregateReads(expr *sitter.Node, source []byte, name string, known map[string]bool) bool {
	safe := true
	walkNamedNodes(expr, func(n *sitter.Node) bool {
		if !safe {
			return false
		}
		switch n.Kind() {
		case "call":
			fn := n.ChildByFieldName("function").Utf8Text(source)
			if (fn == name+".values" || fn == "*"+name+".values") && n.ChildByFieldName("arguments").NamedChildCount() == 0 {
				return false
			}
			switch fn {
			case "list", "set", "sum", "map", "itertools.chain.from_iterable":
			case "functools.reduce":
				args := n.ChildByFieldName("arguments")
				safe = args.NamedChildCount() == 2 && args.NamedChild(0).Utf8Text(source) == "operator.add"
			default:
				safe = false
			}
		case "subscript":
			if key, ok := pythonExtraSubscript(n, source, name); ok && known[key] {
				return false
			}
			if n.Parent().Kind() == "lambda" && n.Parent().ChildByFieldName("parameters") != nil && n.ChildByFieldName("value").Utf8Text(source) == name && n.ChildByFieldName("subscript").Kind() == "identifier" && n.Parent().ChildByFieldName("parameters").Utf8Text(source) == n.ChildByFieldName("subscript").Utf8Text(source) {
				return false
			}
			safe = false
		case "identifier":
			switch n.Utf8Text(source) {
			case name, "globals", "locals", "vars", "exec":
				safe = false
			}
		case "named_expression", "assignment", "augmented_assignment":
			safe = false
		}
		return safe
	})
	return safe
}

// for key in ["a", "b"]: combined += groups[key]
func pythonCollectedGroup(loop *sitter.Node, source []byte, name string) string {
	body := loop.ChildByFieldName("body")
	if loop.ChildByFieldName("alternative") != nil || body.NamedChildCount() != 1 || loop.ChildByFieldName("left").Kind() != "identifier" {
		return ""
	}
	if _, ok := pythonStringListLiteral(loop.ChildByFieldName("right").Utf8Text(source)); !ok {
		return ""
	}
	stmt := body.NamedChild(0)
	if stmt.Kind() != "expression_statement" || stmt.NamedChildCount() != 1 {
		return ""
	}
	op := stmt.NamedChild(0)
	if op.Kind() != "augmented_assignment" || op.ChildByFieldName("operator").Kind() != "+=" {
		return ""
	}
	left, right := op.ChildByFieldName("left"), op.ChildByFieldName("right")
	key := loop.ChildByFieldName("left").Utf8Text(source)
	if key == name || left.Kind() != "identifier" || left.Utf8Text(source) == name || right.Utf8Text(source) != name+"["+key+"]" {
		return ""
	}
	return left.Utf8Text(source)
}

// A marker group added with setdefault cannot replace a named extra.
// Only allow a literal ':' prefix disjoint from every original key.
func pythonMarkerDefaults(stmt *sitter.Node, source []byte, name string, known map[string]bool) bool {
	for key := range known {
		if strings.HasPrefix(key, ":") {
			return false
		}
	}
	safe := true
	walkNamedNodes(stmt, func(n *sitter.Node) bool {
		if !safe {
			return false
		}
		if n.Kind() != "identifier" {
			return true
		}
		switch n.Utf8Text(source) {
		case "exec", "vars", "globals", "locals":
			safe = false
		case name:
			parent := n.Parent()
			if parent.Kind() != "attribute" || parent.Parent().Kind() != "call" {
				safe = false
				return false
			}
			args := pythonMethodArguments(parent.Parent(), source, name, "setdefault")
			if args == nil || args.NamedChildCount() != 2 || args.NamedChild(1).Utf8Text(source) != "[]" {
				safe = false
				return false
			}
			key := args.NamedChild(0)
			if key.Kind() != "call" {
				safe = false
				return false
			}
			fn := key.ChildByFieldName("function")
			safe = fn.Kind() == "attribute" && fn.ChildByFieldName("attribute").Utf8Text(source) == "format"
			if safe {
				prefix, ok := pythonExtraKey(fn.ChildByFieldName("object"), source)
				safe = ok && strings.HasPrefix(prefix, ":")
			}
		}
		return safe
	})
	return safe
}

// A fresh metadata dictionary isolates version-loading code from setup bindings.
func pythonNamespaceSafe(stmt *sitter.Node, source []byte, name string) bool {
	safe := true
	walkNamedNodes(stmt, func(n *sitter.Node) bool {
		if n.Kind() == "wildcard_import" {
			safe = false
		}
		if n.Kind() == "identifier" {
			switch n.Utf8Text(source) {
			case name, "globals", "locals", "vars":
				safe = false
			case "exec":
				safe = safe && (pythonSeparateNamespace(n, source) || pythonExecIntoSeparateLocals(n))
			}
		}
		return safe
	})
	return safe
}
