package analyze

import sitter "github.com/tree-sitter/go-tree-sitter"

func pythonLiteralSubscript(n *sitter.Node, source []byte) (string, string, bool) {
	if n == nil || n.Kind() != "subscript" || n.NamedChildCount() != 2 || n.NamedChild(0).Kind() != "identifier" {
		return "", "", false
	}
	key, ok := pythonDependencyStringLiteral(n.NamedChild(1).Utf8Text(source))
	return n.NamedChild(0).Utf8Text(source), key, ok
}

// Accept direct writes to a fresh options dictionary only. Any other use
// could replace a dependency field or leak the dictionary through an alias.
func pythonAssignedOptions(block, stmt, name *sitter.Node, source []byte) map[string]*sitter.Node {
	if name.Kind() != "identifier" || block.Kind() != "module" {
		return nil
	}
	id := name.Utf8Text(source)
	var fields map[string]*sitter.Node
	for _, s := range namedChildren(block) {
		if s.StartByte() >= stmt.StartByte() {
			break
		}
		if pythonNamespaceSafe(s, source, id) {
			continue
		}
		left, right := pythonPlainAssignment(s)
		if left != nil && left.Utf8Text(source) == id && fields == nil && pythonNamespaceSafe(right, source, id) {
			if right.Kind() == "call" && right.ChildByFieldName("function").Utf8Text(source) == "dict" && pythonUsesBuiltin(block, source, "dict") {
				right = right.ChildByFieldName("arguments")
			}
			fields = pythonSetupFields(right, source)
			if fields == nil {
				return nil
			}
			continue
		}
		if fields == nil {
			return nil
		}
		if obj, key, ok := pythonLiteralSubscript(left, source); ok && obj == id && fields[key] == nil && pythonNamespaceSafe(right, source, id) {
			fields[key] = right
			continue
		}
		if s.Kind() == "expression_statement" && s.NamedChildCount() == 1 {
			args := pythonMethodArguments(s.NamedChild(0), source, id, "pop")
			if args != nil && args.NamedChildCount() == 2 && args.NamedChild(1).Kind() == "none" {
				if key, ok := pythonDependencyStringLiteral(args.NamedChild(0).Utf8Text(source)); ok {
					delete(fields, key)
					continue
				}
			}
		}
		return nil
	}
	return fields
}

// A release list can gain literal requirements before a conditional filter
// for development builds. Keep the unfiltered branch as a partial result.
func pythonAugmentedOption(block, stmt, value *sitter.Node, source []byte) []string {
	if value == nil || value.Kind() != "identifier" {
		return nil
	}
	id := value.Utf8Text(source)
	var additions []string
	var initial *sitter.Node
	started, assigned := false, false
	for _, s := range namedChildren(block) {
		if s.StartByte() >= stmt.StartByte() {
			break
		}
		if pythonNamespaceSafe(s, source, id) {
			continue
		}
		left, right := pythonPlainAssignment(s)
		if !started {
			if left != nil && left.Utf8Text(source) == id && (right.Kind() == "call" || right.Kind() == "list") {
				started = true
				initial = right
			}
			continue
		}
		if assigned {
			return nil
		}
		if right != nil && right.Equals(*value) {
			assigned = true
			continue
		}
		if s.Kind() == "expression_statement" && s.NamedChildCount() == 1 {
			a := s.NamedChild(0)
			if a.Kind() == "augmented_assignment" && a.ChildByFieldName("left").Utf8Text(source) == id && a.ChildByFieldName("operator").Kind() == "+=" {
				list := a.ChildByFieldName("right")
				if list.Kind() != "list" || !pythonNamespaceSafe(list, source, id) {
					return nil
				}
				if initial != nil {
					additions = append(additions, pythonGroupLiterals(initial, source)...)
					initial = nil
				}
				additions = append(additions, pythonGroupLiterals(list, source)...)
				continue
			}
		}
		if pythonOptionalFilter(s, id, source) {
			continue
		}
		return nil
	}
	if !assigned {
		return nil
	}
	return additions
}

func pythonOptionalFilter(stmt *sitter.Node, id string, source []byte) bool {
	if stmt.Kind() != "if_statement" || stmt.ChildByFieldName("alternative") != nil {
		return false
	}
	cond := stmt.ChildByFieldName("condition")
	if cond.Kind() != "comparison_operator" || cond.ChildCount() != 3 || cond.Child(0).Kind() != "string" || cond.Child(1).Kind() != "in" || cond.Child(2).Kind() != "identifier" || cond.Child(2).Utf8Text(source) == id {
		return false
	}
	filtered := false
	for _, s := range namedChildren(stmt.ChildByFieldName("consequence")) {
		if pythonNamespaceSafe(s, source, id) {
			continue
		}
		left, right := pythonPlainAssignment(s)
		if !filtered && left != nil && left.Utf8Text(source) == id && right.Kind() == "list_comprehension" {
			for _, part := range namedChildren(right) {
				if part.Kind() == "for_in_clause" && part.ChildByFieldName("right").Utf8Text(source) == id {
					filtered = true
					break
				}
			}
			if filtered {
				continue
			}
		}
		if !filtered || s.Kind() != "expression_statement" || s.NamedChildCount() != 1 || pythonMethodArguments(s.NamedChild(0), source, id, "append") == nil {
			return false
		}
	}
	return filtered
}

type pythonGroupRead struct {
	name, key, field string
	pos              uint
}

// Require one dictionary definition before every lookup. Additional uses
// might mutate the dictionary or leak it through an alias.
func pythonSelectedGroups(block, stmt *sitter.Node, source []byte, order []pythonGroupRead, result map[string][]string) {
	if len(order) == 0 {
		return
	}
	expected := map[string]int{}
	for _, ref := range order {
		expected[ref.name]++
	}
	tables := map[string]map[string]*sitter.Node{}
	uses := map[string]int{}
	for _, s := range namedChildren(block) {
		if s.StartByte() > stmt.StartByte() {
			break
		}
		left, right := pythonPlainAssignment(s)
		if left != nil && left.Kind() == "identifier" && right.Kind() == "dictionary" {
			name := left.Utf8Text(source)
			if expected[name] > 0 && uses[name] == 0 {
				tables[name] = pythonSetupFields(right, source)
			}
		}
		walkNamedNodes(s, func(n *sitter.Node) bool {
			if n.Kind() == "identifier" {
				uses[n.Utf8Text(source)]++
			}
			return true
		})
	}
	// Many extras can include the same large base list.
	seen := map[pythonGroupRead]bool{}
	for _, ref := range order {
		list := tables[ref.name][ref.key]
		if uses[ref.name] == 1+expected[ref.name] && list != nil && list.EndByte() < ref.pos {
			ref.pos = 0
			if !seen[ref] {
				seen[ref] = true
				result[ref.field] = append(result[ref.field], pythonGroupLiterals(list, source)...)
			}
		}
	}
}
