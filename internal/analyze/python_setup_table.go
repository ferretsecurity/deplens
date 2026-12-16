package analyze

import (
	"regexp"
	"strings"

	sitter "github.com/tree-sitter/go-tree-sitter"
)

// A setup script may index requirement strings by the leading package name.
// Recognize the mapping and its consumer together. Never run a supplied regexp.
type pythonRequirementTable map[string]string

var pythonDepsIndex = regexp.MustCompile(`^\{b:\s*a for a,\s*b in \(re\.findall\(r?(".*"|'.*'),\s*x\)\[0\] for x in ([a-zA-Z_]\w*)\)\}$`)
var pythonDepsHelper = regexp.MustCompile(`^def deps_list\(\*pkgs\):\s+return \[deps\[pkg\] for pkg in pkgs\]$`)

func pythonTableIndex(expr string) (string, string) {
	m := pythonDepsIndex.FindStringSubmatch(expr)
	if m == nil || (strings.Contains(m[1], "\\") && !strings.Contains(expr, "findall(r")) {
		return "", ""
	}
	switch m[1][1 : len(m[1])-1] {
	case "^(([^!=<>]+)(?:[!=<>].*)?$)":
		return m[2], "!=<>"
	case "^(([^!=<>~]+)(?:[!=<>~].*)?$)":
		return m[2], "!=<>~"
	case "^(([^!=<>~ ]+)(?:[!=<>~ ].*)?$)":
		return m[2], "!=<>~ "
	case `^(([^!=<>~ \[\]]+)(?:\[[^\]]+\])?(?:[!=<>~ ].*)?$)`:
		return m[2], "!=<>~ []"
	}
	return "", ""
}

func pythonSetupTable(stmts []*sitter.Node, source []byte) pythonRequirementTable {
	var values []string
	var table pythonRequirementTable
	var imported, helper bool
	for _, stmt := range stmts {
		left, right := pythonPlainAssignment(stmt)
		switch {
		case stmt.Kind() == "import_statement" && stmt.Utf8Text(source) == "import re":
			imported = true
		case left != nil && left.Utf8Text(source) == "_deps":
			if values != nil || right.Kind() != "list" {
				return nil
			}
			var ok bool
			values, ok = pythonStringListLiteral(stripPythonCallComments(right.Utf8Text(source)))
			if !ok {
				return nil
			}
		case left != nil && left.Utf8Text(source) == "deps":
			if table != nil || !imported || len(values) == 0 || right.Kind() != "dictionary_comprehension" {
				return nil
			}
			name, delims := pythonTableIndex(right.Utf8Text(source))
			if name != "_deps" {
				return nil
			}
			table = pythonRequirementTable{}
			for _, raw := range values {
				key := raw
				if i := strings.IndexAny(raw, delims); i >= 0 {
					key = raw[:i]
				}
				if key == "" || strings.ContainsAny(raw, "\r\n") {
					return nil
				}
				table[key] = raw
			}
		case stmt.Kind() == "function_definition" && pythonDepsHelper.MatchString(stmt.Utf8Text(source)):
			if helper || table == nil {
				return nil
			}
			helper = true
		default:
			if !pythonTableReadsOnly(stmt, source, helper) {
				return nil
			}
		}
	}
	if !helper {
		return nil
	}
	return table
}

// Reject shadowing, aliases and mutations, including inside deferred functions.
func pythonTableReadsOnly(stmt *sitter.Node, source []byte, ready bool) bool {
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
		p := n.Parent()
		switch n.Utf8Text(source) {
		case "globals", "locals", "vars", "exec", "_deps":
			ok = false
		case "re":
			ok = p.Kind() == "attribute" && p.ChildByFieldName("object").Equals(*n) && p.Parent().Kind() == "call" && p.Parent().ChildByFieldName("function").Equals(*p)
		case "deps_list":
			ok = ready && p.Kind() == "call" && p.ChildByFieldName("function").Equals(*n)
		case "deps":
			ok = false
			if ready && p.Kind() == "subscript" && p.ChildByFieldName("value").Equals(*n) {
				ok = p.Parent().Kind() == "list" || p.Parent().Kind() == "binary_operator"
			}
			if ready && p.Kind() == "attribute" && p.Parent().Kind() == "call" && p.Parent().Utf8Text(source) == "deps.items()" {
				ok = true
			}
		}
		return ok
	})
	return ok
}

func (table pythonRequirementTable) lookups(node *sitter.Node, source []byte) []string {
	var items []string
	for _, elem := range namedChildren(node) {
		if elem.Kind() == "binary_operator" && elem.ChildByFieldName("operator").Kind() == "+" {
			suffix, ok := pythonExtraKey(elem.ChildByFieldName("right"), source)
			if !ok || !strings.HasPrefix(suffix, ";") {
				continue
			}
			key, ok := pythonExtraSubscript(elem.ChildByFieldName("left"), source, "deps")
			if ok && table[key] != "" {
				items = append(items, table[key]+suffix)
			}
			continue
		}
		if key, ok := pythonExtraSubscript(elem, source, "deps"); ok && table[key] != "" {
			items = append(items, table[key])
		}
	}
	return items
}

func (table pythonRequirementTable) group(n *sitter.Node, source []byte) []string {
	var items []string
	walkNamedNodes(n, func(part *sitter.Node) bool {
		switch part.Kind() {
		case "parenthesized_expression":
			return true
		case "binary_operator":
			return part.ChildByFieldName("operator").Kind() == "+"
		case "call":
			if part.ChildByFieldName("function").Utf8Text(source) != "deps_list" {
				return false
			}
			for _, arg := range namedChildren(part.ChildByFieldName("arguments")) {
				if key, ok := pythonExtraKey(arg, source); ok && table[key] != "" {
					items = append(items, table[key])
				}
			}
		}
		return false
	})
	return items
}

func pythonOtherArgumentAccess(call, arg *sitter.Node, source []byte, name string) bool {
	for _, other := range namedChildren(call.ChildByFieldName("arguments")) {
		if !arg.Equals(*other) && pythonMayAccessExtraGroups(other, source, []string{name}, false) {
			return true
		}
	}
	return false
}
