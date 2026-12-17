package analyze

import (
	"bytes"
	"strings"

	sitter "github.com/tree-sitter/go-tree-sitter"
)

// A helper may select a platform-specific string, split it into requirements,
// and return several independent lists. Follow only the tuple slot appended
// to the list passed to setup. These are possible, conditional requirements.
func pythonSplitRequirements(root, block, value *sitter.Node, source []byte) []string {
	if value == nil || value.Kind() != "identifier" || block.Kind() != "block" || block.Parent().Kind() != "function_definition" || !bytes.Contains(source, []byte(".split(")) {
		return nil
	}
	if !pythonNamespaceSafe(root, source, "") {
		return nil
	}
	uses := map[string]int{}
	functions := map[string]*sitter.Node{}
	for _, s := range namedChildren(root) {
		if s.Kind() == "function_definition" && s.Child(0).Kind() == "def" && s.ChildByFieldName("parameters").NamedChildCount() == 0 {
			functions[s.ChildByFieldName("name").Utf8Text(source)] = s.ChildByFieldName("body")
		}
	}
	walkNamedNodes(root, func(n *sitter.Node) bool {
		if n.Kind() == "identifier" {
			uses[n.Utf8Text(source)]++
		}
		return true
	})
	helper := func(scope, use *sitter.Node) (*sitter.Node, string) {
		if use.Kind() != "identifier" || pythonNameCount(scope, use.Utf8Text(source), source) != 2 {
			return nil, ""
		}
		for _, s := range namedChildren(scope) {
			if s.EndByte() > use.StartByte() {
				break
			}
			left, right := pythonPlainAssignment(s)
			if left == nil || (left.Kind() != "pattern_list" && left.Kind() != "tuple_pattern") {
				continue
			}
			if right.Kind() == "parenthesized_expression" && right.NamedChildCount() == 1 {
				right = right.NamedChild(0)
			}
			if right.Kind() != "call" || right.ChildByFieldName("arguments").NamedChildCount() != 0 {
				continue
			}
			fn := right.ChildByFieldName("function").Utf8Text(source)
			body := functions[fn]
			if uses[fn] != 2 || body == nil {
				continue
			}
			last := body.NamedChild(body.NamedChildCount() - 1)
			if last.Kind() != "return_statement" || last.NamedChildCount() != 1 {
				continue
			}
			tuple := last.NamedChild(0)
			if (tuple.Kind() != "tuple" && tuple.Kind() != "expression_list") || tuple.NamedChildCount() != left.NamedChildCount() {
				continue
			}
			for i, x := range namedChildren(left) {
				if x.Kind() != "identifier" || tuple.NamedChild(uint(i)).Kind() != "identifier" {
					return nil, ""
				}
			}
			for i, x := range namedChildren(left) {
				if x.Utf8Text(source) == use.Utf8Text(source) {
					return body, tuple.NamedChild(uint(i)).Utf8Text(source)
				}
			}
		}
		return nil, ""
	}
	wrapper, name := helper(block, value)
	if wrapper == nil {
		return nil
	}
	var result []string
	started := false
	count := 0
	for _, s := range namedChildren(wrapper) {
		left, right := pythonPlainAssignment(s)
		if left != nil && left.Utf8Text(source) == name && (right.Kind() == "call" || right.Kind() == "list") {
			started = true
			continue
		}
		if s.Kind() == "return_statement" && !s.Equals(*wrapper.NamedChild(wrapper.NamedChildCount() - 1)) {
			return nil
		}
		if !started || s.Kind() != "if_statement" || !pythonDynamicCondition(s) {
			continue
		}
		branch := s.ChildByFieldName("consequence")
		for _, line := range namedChildren(branch) {
			if line.Kind() != "expression_statement" || line.NamedChildCount() != 1 {
				continue
			}
			a := line.NamedChild(0)
			if a.Kind() != "augmented_assignment" || a.ChildByFieldName("operator").Kind() != "+=" || a.ChildByFieldName("left").Utf8Text(source) != name {
				continue
			}
			count++
			if count > 16 {
				return nil
			}
			part := a.ChildByFieldName("right")
			if body, slot := helper(branch, part); body != nil && pythonNameCount(wrapper, part.Utf8Text(source), source) == 2 {
				result = append(result, pythonSplitSlot(body, slot, source)...)
			}
		}
	}
	if !started || pythonNameCount(wrapper, name, source) != count+2 {
		return nil
	}
	return result
}

func pythonNameCount(scope *sitter.Node, name string, source []byte) int {
	count := 0
	walkNamedNodes(scope, func(n *sitter.Node) bool {
		if n.Kind() == "identifier" && n.Utf8Text(source) == name {
			count++
		}
		return true
	})
	return count
}

func pythonDynamicCondition(s *sitter.Node) bool {
	cond := s.ChildByFieldName("condition")
	switch cond.Kind() {
	case "identifier", "call":
		return true
	case "comparison_operator", "boolean_operator":
		dynamic := false
		walkNamedNodes(cond, func(n *sitter.Node) bool {
			if n.Kind() == "identifier" {
				dynamic = true
			}
			return !dynamic
		})
		return dynamic
	}
	return false
}

// Require a guarded table lookup, with no other assignments to the returned
// list except an initial empty default. Early tuple returns may read it.
func pythonSplitSlot(body *sitter.Node, slot string, source []byte) []string {
	var guard *sitter.Node
	var table string
	valid := true
	walkNamedNodes(body, func(n *sitter.Node) bool {
		switch n.Kind() {
		case "yield", "function_definition", "class_definition":
			valid = false
		case "identifier":
			if n.Utf8Text(source) != slot {
				return false
			}
			parent := n.Parent()
			if (parent.Kind() == "tuple" || parent.Kind() == "expression_list") && parent.Parent().Kind() == "return_statement" {
				return false
			}
			if parent.Kind() != "assignment" || !parent.ChildByFieldName("left").Equals(*n) || guard != nil {
				valid = false
				return false
			}
			rhs := parent.ChildByFieldName("right")
			if rhs.Kind() == "list" && rhs.NamedChildCount() == 0 {
				return false
			}
			stmt := parent.Parent()
			if stmt.Kind() != "expression_statement" || stmt.Parent().Kind() != "block" {
				valid = false
				return false
			}
			guard = stmt.Parent().Parent()
			table = pythonGuardedSplit(guard, stmt, rhs, source)
			if table == "" {
				valid = false
			}
		}
		return valid
	})
	if !valid || guard == nil {
		return nil
	}
	return pythonSplitTable(body, guard, table, source)
}

func pythonGuardedSplit(guard, stmt, rhs *sitter.Node, source []byte) string {
	if guard.Kind() != "if_statement" || rhs.Kind() != "call" {
		return ""
	}
	branch := guard.ChildByFieldName("consequence")
	if branch.NamedChildCount() != 1 || !branch.NamedChild(0).Equals(*stmt) {
		return ""
	}
	cond := guard.ChildByFieldName("condition")
	if cond.Kind() != "comparison_operator" || cond.ChildCount() != 3 || cond.Child(1).Kind() != "in" || cond.Child(0).Kind() != "identifier" || cond.Child(2).Kind() != "identifier" {
		return ""
	}
	method := rhs.ChildByFieldName("function")
	args := rhs.ChildByFieldName("arguments")
	if method.Kind() != "attribute" || method.ChildByFieldName("attribute").Utf8Text(source) != "split" || args.NamedChildCount() != 1 {
		return ""
	}
	sep, ok := pythonDependencyStringLiteral(args.NamedChild(0).Utf8Text(source))
	sub := method.ChildByFieldName("object")
	if !ok || sep != "|" || sub.Kind() != "subscript" || sub.NamedChildCount() != 2 {
		return ""
	}
	if cond.Child(0).Utf8Text(source) != sub.NamedChild(1).Utf8Text(source) || cond.Child(2).Utf8Text(source) != sub.NamedChild(0).Utf8Text(source) {
		return ""
	}
	return sub.NamedChild(0).Utf8Text(source)
}

// Collect mutually exclusive dictionary literals from a single if/elif chain.
// Only literal delimited suffixes may be added before selection.
func pythonSplitTable(body, guard *sitter.Node, name string, source []byte) []string {
	scope := guard.Parent()
	if scope.Kind() != "block" {
		return nil
	}
	if !scope.Equals(*body) && (scope.Parent().Kind() != "if_statement" || !scope.Parent().Parent().Equals(*body) || !pythonDynamicCondition(scope.Parent())) {
		return nil
	}
	var result []string
	reads := 2
	found := false
	for _, s := range namedChildren(scope) {
		if s.StartByte() >= guard.StartByte() {
			break
		}
		if s.Kind() != "if_statement" || pythonNamespaceSafe(s, source, name) {
			continue
		}
		if found || !pythonDynamicCondition(s) {
			return nil
		}
		found = true
		arms := []*sitter.Node{s.ChildByFieldName("consequence")}
		for _, c := range namedChildren(s) {
			if c.Kind() == "elif_clause" {
				if !pythonDynamicCondition(c) {
					return nil
				}
				arms = append(arms, c.ChildByFieldName("consequence"))
			}
			if c.Kind() == "else_clause" {
				arms = append(arms, c.ChildByFieldName("body"))
			}
		}
		for _, arm := range arms {
			items, n := pythonSplitArm(arm, name, source)
			if n == 0 {
				return nil
			}
			reads += n
			result = append(result, items...)
		}
	}
	if !found || pythonNameCount(body, name, source) != reads || !pythonSplitSelector(guard, source) {
		return nil
	}
	for i, raw := range result {
		result[i] = strings.TrimSpace(raw)
		if _, err := parsePythonRequirement(result[i]); err != nil {
			return nil
		}
	}
	return result
}

// A fixed selector would make the other entries unreachable. Require a
// runtime lookup in the same block, optionally inside a try statement.
func pythonSplitSelector(guard *sitter.Node, source []byte) bool {
	name := guard.ChildByFieldName("condition").Child(0).Utf8Text(source)
	found := false
	for _, s := range namedChildren(guard.Parent()) {
		if s.StartByte() >= guard.StartByte() {
			break
		}
		if pythonNamespaceSafe(s, source, name) {
			continue
		}
		items := []*sitter.Node{s}
		if s.Kind() == "try_statement" {
			items = namedChildren(s.ChildByFieldName("body"))
		}
		if found || pythonNameCount(s, name, source) != 1 {
			return false
		}
		for _, item := range items {
			left, right := pythonPlainAssignment(item)
			if left != nil && left.Utf8Text(source) == name && right.Kind() == "call" {
				found = true
			}
		}
		if !found {
			return false
		}
	}
	return found
}

func pythonJoinedLiteral(n *sitter.Node, source []byte) (string, bool) {
	if n.Kind() == "parenthesized_expression" && n.NamedChildCount() == 1 {
		n = n.NamedChild(0)
	}
	if n.Kind() == "string" {
		return pythonDependencyStringLiteral(n.Utf8Text(source))
	}
	if n.Kind() != "concatenated_string" {
		return "", false
	}
	var out strings.Builder
	for _, part := range namedChildren(n) {
		s, ok := pythonDependencyStringLiteral(part.Utf8Text(source))
		if !ok {
			return "", false
		}
		out.WriteString(s)
	}
	return out.String(), true
}

func pythonSplitArm(arm *sitter.Node, name string, source []byte) ([]string, int) {
	var result []string
	reads := 0
	var fields map[string]*sitter.Node
	for _, line := range namedChildren(arm) {
		if pythonNamespaceSafe(line, source, name) {
			continue
		}
		left, right := pythonPlainAssignment(line)
		if left != nil && left.Utf8Text(source) == name && right.Kind() == "dictionary" && fields == nil {
			fields = pythonSetupFields(right, source)
			if len(fields) == 0 {
				return nil, 0
			}
			reads++
			for _, pair := range namedChildren(right) {
				if pair.Kind() != "pair" {
					continue
				}
				raw, ok := pythonJoinedLiteral(pair.ChildByFieldName("value"), source)
				if !ok {
					return nil, 0
				}
				result = append(result, strings.Split(raw, "|")...)
			}
			continue
		}
		if fields == nil || line.Kind() != "if_statement" || !pythonDynamicCondition(line) {
			return nil, 0
		}
		for _, extra := range namedChildren(line.ChildByFieldName("consequence")) {
			if extra.Kind() == "comment" {
				continue
			}
			if extra.Kind() != "expression_statement" || extra.NamedChildCount() != 1 {
				return nil, 0
			}
			a := extra.NamedChild(0)
			if a.Kind() != "augmented_assignment" || a.ChildByFieldName("operator").Kind() != "+=" {
				return nil, 0
			}
			obj, key, ok := pythonLiteralSubscript(a.ChildByFieldName("left"), source)
			if !ok || obj != name || fields[key] == nil {
				return nil, 0
			}
			raw, ok := pythonJoinedLiteral(a.ChildByFieldName("right"), source)
			if !ok || !strings.HasPrefix(strings.TrimSpace(raw), "|") {
				return nil, 0
			}
			result = append(result, strings.Split(raw, "|")[1:]...)
			reads++
		}
	}

	return result, reads
}
