package analyze

import (
	"maps"
	"slices"
	"strings"

	sitter "github.com/tree-sitter/go-tree-sitter"
)

// Match a fixed Python expression against parsed tokens. Repeated $names
// must refer to the same identifier. Strings remain indivisible tokens.
type pythonNames map[string]string

func (names pythonNames) match(n *sitter.Node, src []byte, pattern string) bool {
	if n == nil {
		return false
	}
	parts := strings.Fields(pattern)
	bindings := maps.Clone(names)
	var visit func(*sitter.Node, int) bool
	visit = func(node *sitter.Node, depth int) bool {
		if depth > 32 {
			return false
		}
		if node.Kind() == "comment" {
			return true
		}
		if node.ChildCount() != 0 && node.Kind() != "string" {
			for i := uint(0); i < node.ChildCount(); i++ {
				if !visit(node.Child(i), depth+1) {
					return false
				}
			}
			return true
		}
		if len(parts) == 0 {
			return false
		}
		part := parts[0]
		parts = parts[1:]
		raw := node.Utf8Text(src)
		if part == "@string" {
			_, ok := pythonDependencyStringLiteral(raw)
			return ok
		}
		if !strings.HasPrefix(part, "$") {
			return raw == part
		}
		if node.Kind() != "identifier" {
			return false
		}
		if name, ok := bindings[part]; ok {
			return name == raw
		}
		bindings[part] = raw
		return true
	}
	if !visit(n, 0) || len(parts) != 0 {
		return false
	}
	maps.Copy(names, bindings)
	return true
}

func pythonStatements(block *sitter.Node) []*sitter.Node {
	return slices.DeleteFunc(namedChildren(block), func(n *sitter.Node) bool { return n.Kind() == "comment" })
}

// Follow an items() comprehension excluding literal keys. Extensions from
// another selected group add no new names. Reject aliases and other writes.
func pythonFilteredGroups(stmt *sitter.Node, src []byte, fields map[string]*sitter.Node, result map[string][]string) {
	extras := fields["extras_require"]
	if extras == nil || extras.Kind() != "identifier" {
		return
	}
	names := pythonNames{"$extras": extras.Utf8Text(src)}
	var filter *sitter.Node
	for _, s := range pythonStatements(stmt.Parent()) {
		if s.StartByte() >= stmt.StartByte() {
			break
		}
		if pythonNamespaceSafe(s, src, names["$extras"]) {
			continue
		}
		left, right := pythonPlainAssignment(s)
		if filter != nil || left == nil || left.Utf8Text(src) != names["$extras"] || right.Kind() != "dictionary_comprehension" {
			return
		}
		filter = right
	}
	if filter == nil {
		return
	}
	children := namedChildren(filter)
	if len(children) != 3 || !names.match(children[0], src, "$k : $v") || !names.match(children[1], src, "for $k , $v in $groups . items ( )") || names["$k"] == names["$v"] {
		return
	}
	test := children[2].NamedChild(0)
	if test == nil || test.Kind() != "comparison_operator" || test.ChildCount() != 3 || test.Child(0).Utf8Text(src) != names["$k"] || test.Child(1).Kind() != "not in" {
		return
	}
	excluded, ok := pythonStringListLiteral(test.Child(2).Utf8Text(src))
	if !ok {
		return
	}
	groups := names["$groups"]
	var install *sitter.Node
	var table map[string]*sitter.Node
	for _, s := range pythonStatements(stmt.Parent()) {
		if s.StartByte() >= stmt.StartByte() {
			break
		}
		if pythonNamespaceSafe(s, src, groups) {
			continue
		}
		l, r := pythonPlainAssignment(s)
		if table == nil {
			if l == nil || l.Utf8Text(src) != groups || r.Kind() != "dictionary" {
				return
			}
			table = pythonSetupFields(r, src)
			if len(table) == 0 {
				return
			}
			for _, list := range table {
				if list.Kind() != "list" || !pythonNamespaceSafe(list, src, groups) {
					return
				}
			}
			continue
		}
		if r != nil && r.Equals(*filter) {
			continue
		}
		if s.StartByte() > filter.StartByte() {
			return
		}
		if l != nil {
			name, key, ok := pythonLiteralSubscript(r, src)
			if !ok || name != groups || table[key] == nil || l.Kind() != "identifier" {
				return
			}
			field := l.Utf8Text(src)
			if field != "install_requires" && field != "tests_require" && field != "setup_requires" {
				return
			}
			if fields[field] == nil || fields[field].Utf8Text(src) != field {
				return
			}
			if field == "install_requires" {
				install = table[key]
			}
			for _, later := range namedChildren(stmt.Parent()) {
				if later.StartByte() > s.StartByte() && later.StartByte() < stmt.StartByte() && !pythonNamespaceSafe(later, src, field) {
					return
				}
			}
			continue
		}
		if s.Kind() != "expression_statement" || s.NamedChildCount() != 1 || s.NamedChild(0).Kind() != "call" || !names.match(s, src, "$groups [ @string ] . extend ( $groups [ @string ] )") {
			return
		}
		call := s.NamedChild(0)
		_, dest, _ := pythonLiteralSubscript(call.ChildByFieldName("function").ChildByFieldName("object"), src)
		_, from, _ := pythonLiteralSubscript(call.ChildByFieldName("arguments").NamedChild(0), src)
		if table[from] == nil || slices.Contains(excluded, dest) || table[dest] == nil || slices.Contains(excluded, from) {
			return
		}
	}
	if install != nil {
		result["install_requires"] = append(result["install_requires"], pythonGroupLiterals(install, src)...)
	}
	for _, key := range slices.Sorted(maps.Keys(table)) {
		if !slices.Contains(excluded, key) {
			result["extras_require"] = append(result["extras_require"], pythonGroupLiterals(table[key], src)...)
		}
	}
}
