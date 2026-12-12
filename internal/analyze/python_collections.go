package analyze

import (
	"bytes"
	"strings"

	sitter "github.com/tree-sitter/go-tree-sitter"
	python "github.com/tree-sitter/tree-sitter-python/bindings/go"
)

type pythonCollectionBindings struct {
	values          map[string]string
	updatedExtras   []string
	updatedExtrasOK bool
}

func (b *pythonCollectionBindings) resolve(name string) string {
	for range len(b.values) {
		value := b.values[name]
		if !pythonIdentifierRegexp.MatchString(value) {
			return value
		}
		name = value
	}
	return ""
}

func readPythonCollectionBindings(text string, start int, extrasName string) *pythonCollectionBindings {
	result := &pythonCollectionBindings{values: map[string]string{}}
	bindings := result.values
	source := []byte(text)
	parser := sitter.NewParser()
	defer parser.Close()
	if parser.SetLanguage(sitter.NewLanguage(python.Language())) != nil {
		return result
	}
	tree := parser.Parse(source, nil)
	defer tree.Close()
	root := tree.RootNode()
	statements, call := pythonPrecedingStatements(root, source, start, extrasName != "")
	invalid := map[string]bool{}
	aliases := map[string][]string{}
	var visit func(*sitter.Node, bool)
	visit = func(n *sitter.Node, dirty bool) {
		if n == nil {
			return
		}
		switch n.Kind() {
		case "identifier":
			if dirty {
				invalid[n.Utf8Text(source)] = true
			}
			return
		case "assignment", "augmented_assignment":
			visit(n.ChildByFieldName("left"), true)
			visit(n.ChildByFieldName("right"), false)
			return
		case "for_in_clause", "for_statement":
			visit(n.ChildByFieldName("left"), true)
			for i := uint(0); i < n.NamedChildCount(); i++ {
				visit(n.NamedChild(i), false)
			}
			return
		case "call", "delete_statement", "named_expression", "as_pattern", "import_statement", "import_from_statement":
			dirty = true
		}
		for i := uint(0); i < n.NamedChildCount(); i++ {
			visit(n.NamedChild(i), dirty)
		}
	}
	for _, stmt := range statements {
		if stmt.Kind() == "expression_statement" && stmt.NamedChildCount() == 1 {
			a := stmt.NamedChild(0)
			if a.Kind() == "assignment" {
				left, right := a.ChildByFieldName("left"), a.ChildByFieldName("right")
				if left != nil && left.Kind() == "identifier" && right != nil {
					name := left.Utf8Text(source)
					if _, ok := bindings[name]; ok {
						invalid[name] = true
					}
					bindings[name] = ""
					switch right.Kind() {
					case "dictionary":
						// A dictionary captures the lists already bound when it is created.
						var dict strings.Builder
						pos := right.StartByte()
						for j := uint(0); j < right.NamedChildCount(); j++ {
							child := right.NamedChild(j)
							v := child.ChildByFieldName("value")
							if child.Kind() != "pair" || v == nil || v.Kind() != "identifier" {
								continue
							}
							target := v.Utf8Text(source)
							if _, ok := bindings[target]; ok {
								aliases[name] = append(aliases[name], target)
							} else {
								dict.Write(source[pos:v.StartByte()])
								dict.WriteString("...")
								pos = v.EndByte()
							}
						}
						dict.Write(source[pos:right.EndByte()])
						bindings[name] = stripPythonCallComments(dict.String())
					case "list":
						bindings[name] = stripPythonCallComments(right.Utf8Text(source))
					case "identifier":
						target := right.Utf8Text(source)
						if _, ok := bindings[target]; ok {
							bindings[name] = target
							aliases[name] = append(aliases[name], target)
							aliases[target] = append(aliases[target], name)
						}
					}
					visit(right, false)
					continue
				}
			}
		}
		visit(stmt, false)
	}
	var invalidate func(string)
	invalidate = func(name string) {
		if _, ok := bindings[name]; !ok {
			return
		}
		delete(bindings, name)
		for _, other := range aliases[name] {
			invalidate(other)
		}
	}
	for name := range invalid {
		invalidate(name)
	}
	if call != nil && !root.HasError() && pythonIdentifierRegexp.MatchString(extrasName) && result.resolve(extrasName) == "" {
		result.updatedExtras, result.updatedExtrasOK = pythonUpdatedExtras(statements, call, source, extrasName)
	}
	return result
}

// pythonDictCallExtras reads keyword values from an inline dict(...) constructor.
func pythonDictCallExtras(source []byte, setupStart int, resolve func(string) string) ([]string, bool) {
	parser := sitter.NewParser()
	defer parser.Close()
	if parser.SetLanguage(sitter.NewLanguage(python.Language())) != nil {
		return nil, false
	}
	tree := parser.Parse(source, nil)
	defer tree.Close()
	root := tree.RootNode()
	if root.HasError() || !pythonUsesBuiltinDict(root, source) {
		return nil, false
	}
	args := root.NamedDescendantForByteRange(uint(setupStart), uint(setupStart+1))
	if args == nil || args.Kind() != "argument_list" || args.StartByte() != uint(setupStart) {
		return nil, false
	}
	for _, arg := range namedChildren(args) {
		if arg.Kind() != "keyword_argument" || arg.ChildByFieldName("name").Utf8Text(source) != "extras_require" {
			continue
		}
		call := arg.ChildByFieldName("value")
		if call.Kind() != "call" || call.ChildByFieldName("function").Utf8Text(source) != "dict" {
			return nil, false
		}
		var dependencies []string
		complete := true
		seen := map[string]bool{}
		for _, entry := range namedChildren(call.ChildByFieldName("arguments")) {
			if entry.Kind() == "comment" {
				continue
			}
			if entry.Kind() != "keyword_argument" {
				return nil, false
			}
			name := entry.ChildByFieldName("name").Utf8Text(source)
			if seen[name] {
				return nil, false
			}
			seen[name] = true
			value := stripPythonCallComments(entry.ChildByFieldName("value").Utf8Text(source))
			items, readable := pythonExtraRequirements(resolve(value))
			dependencies = append(dependencies, items...)
			complete = complete && readable
		}
		return dependencies, complete
	}
	return nil, false
}

func pythonUsesBuiltinDict(root *sitter.Node, source []byte) bool {
	// Only trust the constructor when dict occurs exclusively as a callee.
	// Wildcard imports and dynamic namespaces can also supply another dict.
	builtin := true
	walkNamedNodes(root, func(n *sitter.Node) bool {
		switch n.Kind() {
		case "wildcard_import":
			builtin = false
		case "identifier":
			switch n.Utf8Text(source) {
			case "exec", "globals", "locals", "__builtins__":
				builtin = false
			case "dict":
				parent := n.Parent()
				if parent.Kind() != "call" || !parent.ChildByFieldName("function").Equals(*n) {
					builtin = false
				}
			}
		}
		return builtin
	})
	return builtin
}

// Keep the existing module bindings for a bare or qualified call at column
// zero. The first call inside a module-level __main__ guard can also use them.
func pythonPrecedingStatements(root *sitter.Node, source []byte, start int, allowMainGuard bool) ([]*sitter.Node, *sitter.Node) {
	line := bytes.LastIndexByte(source[:start], '\n') + 1
	var call *sitter.Node
	if args := root.NamedDescendantForByteRange(uint(start), uint(start+1)); args != nil && args.Kind() == "argument_list" && args.StartByte() == uint(start) {
		call = args.Parent()
	}
	for _, part := range strings.Split(string(source[line:start]), ".") {
		if !pythonIdentifierRegexp.MatchString(part) {
			if !allowMainGuard || root.HasError() {
				return nil, nil
			}
			guard := pythonSetupMainGuard(call, source)
			if guard == nil {
				return nil, nil
			}
			line = int(guard.StartByte())
			break
		}
	}
	var preceding []*sitter.Node
	for _, stmt := range namedChildren(root) {
		if stmt.EndByte() > uint(line) {
			break
		}
		if stmt.Kind() != "comment" {
			preceding = append(preceding, stmt)
		}
	}
	return preceding, call
}

func pythonSetupMainGuard(call *sitter.Node, source []byte) *sitter.Node {
	if call == nil || call.Kind() != "call" {
		return nil
	}
	stmt := call.Parent()
	if stmt == nil || stmt.Kind() != "expression_statement" {
		return nil
	}
	block := stmt.Parent()
	if block == nil || block.Kind() != "block" || !block.NamedChild(0).Equals(*stmt) {
		return nil
	}
	guard := block.Parent()
	if guard.Kind() != "if_statement" || guard.Parent().Kind() != "module" || !guard.ChildByFieldName("consequence").Equals(*block) {
		return nil
	}
	cond := guard.ChildByFieldName("condition")
	if cond.Kind() != "comparison_operator" || cond.ChildCount() != 3 || cond.Child(0).Utf8Text(source) != "__name__" || cond.Child(1).Kind() != "==" {
		return nil
	}
	if value, ok := pythonDependencyStringLiteral(cond.Child(2).Utf8Text(source)); ok && value == "__main__" {
		return guard
	}
	return nil
}
