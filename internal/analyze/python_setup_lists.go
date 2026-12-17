package analyze

import (
	"maps"
	"slices"
	"strings"

	sitter "github.com/tree-sitter/go-tree-sitter"
)

// A known list can have unknown elements. Forget the whole binding on
// possible aliases or mutations. A removal drops the known prefix, but
// fresh literals added afterwards are still declarations.
type pythonLists struct {
	src     []byte
	lists   map[string][]string
	markers map[string]string
	defined map[string]bool
}

func (l pythonLists) forget(stmt *sitter.Node) {
	l.forgetExcept(stmt, nil)
}

// Direct references in the consumed dictionary are reads. Other uses in
// the same statement may mutate the list before setup receives it.
func (l pythonLists) forgetExcept(stmt *sitter.Node, reads map[uint]bool) {
	walkNamedNodes(stmt, func(n *sitter.Node) bool {
		if n.Kind() == "identifier" && !reads[n.StartByte()] {
			parent := n.Parent()
			if parent.Kind() == "keyword_argument" && parent.ChildByFieldName("name").Equals(*n) {
				return false
			}
			name := n.Utf8Text(l.src)
			delete(l.lists, name)
			delete(l.markers, name)
		}
		return true
	})
}

func (l pythonLists) elements(n *sitter.Node, depth int) ([]string, bool) {
	if n == nil || depth > 32 {
		return nil, false
	}
	switch n.Kind() {
	case "list":
		values := pythonGroupLiterals(n, l.src)
		for _, item := range namedChildren(n) {
			if item.Kind() != "binary_operator" || item.ChildByFieldName("operator").Kind() != "%" {
				continue
			}
			raw, ok := pythonDependencyStringLiteral(item.ChildByFieldName("left").Utf8Text(l.src))
			marker := l.markers[item.ChildByFieldName("right").Utf8Text(l.src)]
			if ok && marker != "" && strings.HasSuffix(raw, "; %s") && strings.Count(raw, "%") == 1 {
				values = append(values, strings.TrimSuffix(raw, "%s")+marker)
			}
		}
		// An element expression can capture or mutate another list.
		for _, item := range namedChildren(n) {
			if item.Kind() == "list_splat" && item.NamedChildCount() == 1 && item.NamedChild(0).Kind() == "identifier" {
				continue
			}
			l.forget(item)
		}
		return values, true
	case "identifier":
		values, ok := l.lists[n.Utf8Text(l.src)]
		return values, ok
	case "binary_operator":
		if n.ChildByFieldName("operator").Kind() == "+" {
			a, ok := l.elements(n.ChildByFieldName("left"), depth+1)
			b, valid := l.elements(n.ChildByFieldName("right"), depth+1)
			if ok && valid && len(a)+len(b) <= 4096 {
				return slices.Concat(a, b), true
			}
		}
	}
	return nil, false
}

func pythonListSum(n *sitter.Node, depth int) bool {
	if depth > 32 {
		return false
	}
	if n.Kind() == "identifier" {
		return true
	}
	return n.Kind() == "binary_operator" && n.ChildByFieldName("operator").Kind() == "+" && pythonListSum(n.ChildByFieldName("left"), depth+1) && pythonListSum(n.ChildByFieldName("right"), depth+1)
}

// Only branches that can add requirements without replacing earlier
// entries are safe to combine. Treat the alternate install mode as possible.
func (l pythonLists) conditional(s *sitter.Node) bool {
	src := l.src
	condition := s.ChildByFieldName("condition")
	body := pythonStatements(s.ChildByFieldName("consequence"))
	alt := s.ChildByFieldName("alternative")
	names := pythonNames{}
	if names.match(condition, src, "sys . platform . startswith ( @string )") && alt == nil && len(body) == 1 {
		a := body[0].NamedChild(0)
		if a != nil && a.Kind() == "augmented_assignment" && a.ChildByFieldName("operator").Kind() == "+=" && a.ChildByFieldName("right").Kind() == "list" {
			l.step(body[0])
			return true
		}
	}
	if !names.match(condition, src, "os . getenv ( @string )") || alt == nil || alt.Kind() != "else_clause" || len(body) == 0 ||
		!names.match(body[0], src, "$extras [ @string ] = $defaults") ||
		!names.match(alt, src, "else : $install += $defaults") {
		return false
	}
	target, defaults := names["$install"], names["$defaults"]
	for _, other := range body[1:] {
		if !pythonNamespaceSafe(other, src, target) || !pythonNamespaceSafe(other, src, defaults) {
			return false
		}
	}
	base, ok := l.lists[target]
	add, valid := l.lists[defaults]
	if !ok || !valid || target == defaults || len(base)+len(add) > 4096 {
		return false
	}
	l.forget(s)
	l.lists[target] = append(base, add...)
	return true
}

func (l pythonLists) step(s *sitter.Node) {
	src := l.src
	if s.Kind() == "if_statement" && l.conditional(s) {
		return
	}
	left, right := pythonPlainAssignment(s)
	if left != nil && left.Kind() == "identifier" {
		name := left.Utf8Text(src)
		delete(l.lists, name)
		delete(l.markers, name)
		if l.defined[name] {
			l.forget(right)
			return
		}
		l.defined[name] = true
		if right.Kind() == "list" || right.Kind() == "binary_operator" {
			if vals, ok := l.elements(right, 0); ok {
				l.lists[name] = vals
				return
			}
		}
		if right.Kind() == "parenthesized_expression" && right.NamedChildCount() == 1 && right.NamedChild(0).Kind() == "concatenated_string" {
			var text strings.Builder
			for _, piece := range namedChildren(right.NamedChild(0)) {
				lit, ok := pythonDependencyStringLiteral(piece.Utf8Text(src))
				if !ok {
					return
				}
				text.WriteString(lit)
			}
			l.markers[name] = text.String()
			return
		}
		// A helper receiving a newly concatenated list cannot mutate the
		// original lists through that argument.
		if right.Kind() == "call" {
			args := namedChildren(right.ChildByFieldName("arguments"))
			if len(args) == 1 && args[0].Kind() == "binary_operator" {
				if pythonListSum(args[0], 0) {
					if _, ok := l.elements(args[0], 0); !ok {
						l.forget(s)
						return
					}
					l.forget(right.ChildByFieldName("function"))
					return
				}
			}
		}
		names := pythonNames{}
		if names.match(right, src, "copy . deepcopy ( $source )") {
			if _, known := l.lists[names["$source"]]; known {
				l.lists[name] = nil
			}
			return
		}
	}
	if s.Kind() == "expression_statement" && s.NamedChildCount() == 1 {
		a := s.NamedChild(0)
		if a.Kind() == "augmented_assignment" && a.ChildByFieldName("operator").Kind() == "+=" {
			name := a.ChildByFieldName("left").Utf8Text(src)
			base, ok := l.lists[name]
			add, valid := l.elements(a.ChildByFieldName("right"), 0)
			if ok && valid && len(base)+len(add) <= 4096 && pythonNamespaceSafe(a.ChildByFieldName("right"), src, name) {
				l.lists[name] = append(base, add...)
				return
			}
		}
	}
	names := pythonNames{}
	if names.match(s, src, "$list . remove ( @string )") || names.match(s, src, "for $item in $other : $list . remove ( $item )") {
		name := names["$list"]
		if _, ok := l.lists[name]; ok {
			l.lists[name] = nil
		}
		return
	}
	l.forget(s)
}

// Only inherit earlier module bindings into an invoked function or the
// body of a top-level try. Stop adding values once the extras are captured.
func pythonScopedLists(stmt *sitter.Node, src []byte, fields, extras map[string]*sitter.Node, result map[string][]string) {
	block := stmt.Parent()
	var stmts []*sitter.Node
	if block.Kind() == "block" {
		owner := block.Parent()
		if owner.Kind() != "function_definition" && owner.Kind() != "try_statement" {
			return
		}
		for _, s := range pythonStatements(owner.Parent()) {
			if s.StartByte() >= owner.StartByte() {
				break
			}
			stmts = append(stmts, s)
		}
	}
	for _, s := range pythonStatements(block) {
		if s.StartByte() >= stmt.StartByte() {
			break
		}
		stmts = append(stmts, s)
	}
	if block.Kind() == "module" {
		for _, field := range []string{"install_requires", "extras_require"} {
			result[field] = append(result[field], pythonReturnedLists(stmts, fields[field], src, field)...)
		}
	}
	l := pythonLists{src: src, lists: map[string][]string{}, markers: map[string]string{}, defined: map[string]bool{}}
	reads := map[uint]bool{}
	var captured *sitter.Node
	for _, v := range extras {
		if v.Kind() == "identifier" {
			reads[v.StartByte()] = true
			captured = v
		}
	}
	install := fields["install_requires"]
	if install != nil && install.Kind() == "identifier" && install.StartByte() > stmt.StartByte() {
		reads[install.StartByte()] = true
	} else {
		install = nil
	}
	if len(reads) == 0 || len(stmts) > 4096 {
		return
	}
	frozen := false
	for _, s := range stmts {
		if !pythonNamespaceSafe(s, src, "") {
			return
		}
		if captured != nil && captured.StartByte() >= s.StartByte() && captured.EndByte() <= s.EndByte() {
			l.forgetExcept(s, reads)
			frozen = true
			continue
		}
		if frozen {
			// A later assignment must not replace the captured value.
			l.forget(s)
			continue
		}
		l.step(s)
	}
	l.forgetExcept(stmt, reads)
	if install != nil {
		result["install_requires"] = append(result["install_requires"], l.lists[install.Utf8Text(src)]...)
	}
	seen := map[string]bool{}
	for _, key := range slices.Sorted(maps.Keys(extras)) {
		n := extras[key]
		if n.Kind() != "identifier" {
			continue
		}
		name := n.Utf8Text(src)
		if seen[name] {
			continue
		}
		seen[name] = true
		result["extras_require"] = append(result["extras_require"], l.lists[name]...)
	}
}

// A setup helper may return one of several literal lists, or a dictionary
// of locally defined lists. Only follow a single, unshadowed definition.
func pythonReturnedLists(stmts []*sitter.Node, call *sitter.Node, src []byte, field string) []string {
	if call == nil || call.Kind() != "call" || call.ChildByFieldName("arguments").NamedChildCount() != 0 {
		return nil
	}
	name := call.ChildByFieldName("function").Utf8Text(src)
	var fn *sitter.Node
	for _, s := range stmts {
		if s.Kind() == "function_definition" && s.ChildByFieldName("name").Utf8Text(src) == name {
			if fn != nil || s.Child(0).Kind() != "def" || s.ChildByFieldName("parameters").NamedChildCount() != 0 || s.EndByte() >= call.StartByte() {
				return nil
			}
			fn = s
		} else if !pythonNamespaceSafe(s, src, name) {
			return nil
		}
	}
	if fn == nil {
		return nil
	}
	body := pythonStatements(fn.ChildByFieldName("body"))
	if len(body) > 0 && body[0].Kind() == "expression_statement" && body[0].NamedChild(0).Kind() == "string" {
		body = body[1:]
	}
	if len(body) < 2 {
		return nil
	}
	last := body[len(body)-1]
	if field == "install_requires" && len(body) == 2 && last.Kind() == "if_statement" {
		return pythonDispatchLists(body[0], last, src)
	}
	if field != "extras_require" || last.Kind() != "return_statement" || last.NamedChildCount() != 1 || last.NamedChild(0).Kind() != "dictionary" {
		return nil
	}
	local := map[string][]string{}
	for _, s := range body[:len(body)-1] {
		l, r := pythonPlainAssignment(s)
		if l == nil || l.Kind() != "identifier" || r.Kind() != "list" {
			return nil
		}
		for _, item := range namedChildren(r) {
			if item.Kind() != "comment" && item.Kind() != "string" {
				return nil
			}
		}
		if _, exists := local[l.Utf8Text(src)]; exists {
			return nil
		}
		local[l.Utf8Text(src)] = pythonGroupLiterals(r, src)
	}
	groups := pythonSetupFields(last.NamedChild(0), src)
	var out []string
	for _, k := range slices.Sorted(maps.Keys(groups)) {
		v := groups[k]
		if v.Kind() != "identifier" {
			return nil
		}
		id := v.Utf8Text(src)
		out = append(out, local[id]...)
		delete(local, id)
	}
	return out
}

// Report possible dependencies across literal selector branches. Reject
// overlapping labels so unreachable returns cannot contribute names.
func pythonDispatchLists(init, branches *sitter.Node, src []byte) []string {
	left, right := pythonPlainAssignment(init)
	if left == nil || left.Kind() != "identifier" || right.Kind() != "call" {
		return nil
	}
	selector := left.Utf8Text(src)
	seen := map[string]bool{}
	var out []string
	for _, branch := range append([]*sitter.Node{branches}, namedChildren(branches)...) {
		switch branch.Kind() {
		case "if_statement", "elif_clause":
			cond := branch.ChildByFieldName("condition")
			if cond.Kind() != "comparison_operator" || cond.ChildCount() != 3 || cond.Child(0).Utf8Text(src) != selector {
				return nil
			}
			var labels []string
			switch cond.Child(1).Kind() {
			case "==":
				lit, ok := pythonDependencyStringLiteral(cond.Child(2).Utf8Text(src))
				if !ok {
					return nil
				}
				labels = []string{lit}
			case "in":
				var ok bool
				labels, ok = pythonStringListLiteral(cond.Child(2).Utf8Text(src))
				if !ok || len(labels) == 0 {
					return nil
				}
			default:
				return nil
			}
			for _, label := range labels {
				if seen[label] {
					return nil
				}
				seen[label] = true
			}
		case "else_clause":
			return nil
		default:
			continue
		}
		body := pythonStatements(branch.ChildByFieldName("consequence"))
		if len(body) != 1 || body[0].Kind() != "return_statement" || body[0].NamedChildCount() != 1 || body[0].NamedChild(0).Kind() != "list" {
			return nil
		}
		out = append(out, pythonGroupLiterals(body[0].NamedChild(0), src)...)
	}
	return out
}
