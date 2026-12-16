package analyze

import (
	"bytes"
	"strings"

	sitter "github.com/tree-sitter/go-tree-sitter"
	python "github.com/tree-sitter/tree-sitter-python/bindings/go"
)

type pythonCollectionBindings struct {
	values          map[string]string
	builtinList     bool
	sets            map[string]bool
	updatedExtras   []string
	updatedExtrasOK bool
	tableInstall    []string
	setRequirements map[string][]string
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

func readPythonCollectionBindings(text string, start int, extrasName string, setup bool) *pythonCollectionBindings {
	result := &pythonCollectionBindings{values: map[string]string{}, sets: map[string]bool{}}
	bindings := result.values
	definitions := map[string]*sitter.Node{}
	source := []byte(text)
	parser := sitter.NewParser()
	defer parser.Close()
	if parser.SetLanguage(sitter.NewLanguage(python.Language())) != nil {
		return result
	}
	tree := parser.Parse(source, nil)
	defer tree.Close()
	root := tree.RootNode()
	statements, call := pythonPrecedingStatements(root, source, start, setup)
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
		case "call":
			// set.union returns a new set. Its arguments can still mutate bindings.
			fn := n.ChildByFieldName("function")
			if fn != nil && fn.Kind() == "attribute" {
				receiver, method := fn.ChildByFieldName("object"), fn.ChildByFieldName("attribute")
				// Updating a literal extras dictionary replaces entries without
				// mutating the lists it captured. The mapping itself is now
				// unresolved. Still check arguments for list mutations.
				if setup && receiver != nil && method != nil && receiver.Utf8Text(source) == extrasName && method.Utf8Text(source) == "update" && strings.HasPrefix(bindings[extrasName], "{") {
					bindings[extrasName] = ""
					visit(n.ChildByFieldName("arguments"), true)
					return
				}
				// Updating a set consumes its arguments without mutating them.
				if setup && receiver != nil && method != nil && method.Utf8Text(source) == "update" && result.sets[receiver.Utf8Text(source)] && !invalid[receiver.Utf8Text(source)] {
					visit(receiver, true)
					visit(n.ChildByFieldName("arguments"), false)
					return
				}
				if setup && receiver != nil && method != nil && method.Utf8Text(source) == "items" && n.Parent().Kind() == "for_in_clause" && n.Parent().Parent().Kind() == "list_comprehension" && n.ChildByFieldName("arguments").NamedChildCount() == 0 {
					if d := definitions[receiver.Utf8Text(source)]; d != nil && d.Kind() == "dictionary" {
						return
					}
				}
				if receiver != nil && method != nil && result.sets[receiver.Utf8Text(source)] && method.Utf8Text(source) == "union" {
					visit(n.ChildByFieldName("arguments"), true)
					return
				}
			}
			dirty = true
		case "delete_statement", "named_expression", "as_pattern", "import_statement", "import_from_statement":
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
					definitions[name] = right
					switch right.Kind() {
					case "subscript":
						// Mutating an alias to a dictionary member also mutates the stored set.
						if obj := right.ChildByFieldName("value"); obj != nil && obj.Kind() == "identifier" {
							target := obj.Utf8Text(source)
							aliases[name] = append(aliases[name], target)
						}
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
					case "list", "tuple", "set":
						result.sets[name] = right.Kind() == "set"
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
	result.builtinList = setup && strings.Contains(text, "list(") && call != nil && !root.HasError() && pythonUsesBuiltin(root, source, "list")
	if result.builtinList {
		for name := range definitions {
			if _, ok := bindings[name]; !ok {
				delete(definitions, name)
			}
		}
		result.setRequirements = pythonSetupSetRequirements(source, call, definitions)
	}
	if setup && call != nil && !root.HasError() {
		var table pythonRequirementTable
		if strings.Contains(text, "deps_list") {
			table = pythonSetupTable(statements, source)
		}
		if table != nil && !pythonTableReadsOnly(call, source, true) {
			table = nil
		}
		if table != nil {
			for _, arg := range namedChildren(call.ChildByFieldName("arguments")) {
				if arg.Kind() != "keyword_argument" || arg.ChildByFieldName("name").Utf8Text(source) != "install_requires" {
					continue
				}
				v := arg.ChildByFieldName("value").Utf8Text(source)
				if result.builtinList && strings.HasPrefix(v, "list(") && strings.HasSuffix(v, ")") {
					v = strings.TrimSpace(v[5 : len(v)-1])
				}
				if def := definitions[v]; def != nil && def.Kind() == "list" && bindings[v] != "" && !pythonOtherArgumentAccess(call, arg, source, v) {
					result.tableInstall = table.lookups(def, source)
				}
			}
		}
		if pythonIdentifierRegexp.MatchString(extrasName) {
			for _, stmt := range append(statements, call) {
				if !pythonNamespaceSafe(stmt, source, "") {
					delete(bindings, extrasName)
				}
			}
			if result.resolve(extrasName) == "" {
				result.updatedExtras, result.updatedExtrasOK = pythonUpdatedExtras(statements, call, source, extrasName)
				if !result.updatedExtrasOK {
					result.updatedExtras = pythonPartialExtras(statements, call, source, extrasName, table)
				}
			}
		}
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
	if root.HasError() || !pythonUsesBuiltin(root, source, "dict") {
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

func pythonUsesBuiltin(root *sitter.Node, source []byte, name string) bool {
	// Only trust a constructor used as a callee or in type annotations.
	// Wildcard imports and dynamic namespaces can also shadow builtins.
	builtin := true
	walkNamedNodes(root, func(n *sitter.Node) bool {
		switch n.Kind() {
		case "wildcard_import":
			builtin = false
		case "identifier":
			switch n.Utf8Text(source) {
			case "exec":
				// exec(code, namespace) writes into a separate mapping. Never
				// inspect the executed code or resolve values from that mapping.
				if name != "list" || !pythonSeparateNamespace(n, source) {
					builtin = false
				}
			case "globals", "locals", "__builtins__":
				builtin = false
			case name:
				parent := n.Parent()
				if parent.Kind() == "generic_type" && name == "list" {
					break
				}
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
	var call, guard *sitter.Node
	if args := root.NamedDescendantForByteRange(uint(start), uint(start+1)); args != nil && args.Kind() == "argument_list" && args.StartByte() == uint(start) {
		call = args.Parent()
	}
	for _, part := range strings.Split(string(source[line:start]), ".") {
		if !pythonIdentifierRegexp.MatchString(part) {
			if !allowMainGuard || root.HasError() {
				return nil, nil
			}
			guard = pythonSetupMainGuard(call, source)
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
	if guard != nil {
		for _, stmt := range namedChildren(guard.ChildByFieldName("consequence")) {
			if stmt.StartByte() >= call.StartByte() {
				break
			}
			if stmt.Kind() != "comment" {
				preceding = append(preceding, stmt)
			}
		}
	}
	return preceding, call
}

func pythonMainBlock(block *sitter.Node, source []byte) bool {
	guard := block.Parent()
	if guard.Kind() != "if_statement" || guard.Parent().Kind() != "module" || !guard.ChildByFieldName("consequence").Equals(*block) {
		return false
	}
	cond := guard.ChildByFieldName("condition")
	if cond.Kind() != "comparison_operator" || cond.ChildCount() != 3 || cond.Child(0).Utf8Text(source) != "__name__" || cond.Child(1).Kind() != "==" {
		return false
	}
	value, ok := pythonDependencyStringLiteral(cond.Child(2).Utf8Text(source))
	return ok && value == "__main__"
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
	if block == nil || block.Kind() != "block" {
		return nil
	}
	if pythonMainBlock(block, source) {
		// Do not accept a guarded call after writes to its arguments.
		names := []string{call.ChildByFieldName("function").Utf8Text(source)}
		for _, arg := range namedChildren(call.ChildByFieldName("arguments")) {
			if arg.Kind() != "keyword_argument" {
				continue
			}
			switch arg.ChildByFieldName("name").Utf8Text(source) {
			case "install_requires", "extras_require", "setup_requires", "tests_require":
				walkNamedNodes(arg.ChildByFieldName("value"), func(n *sitter.Node) bool {
					if n.Kind() == "identifier" {
						names = append(names, n.Utf8Text(source))
					}
					return true
				})
			}
		}
		for _, prior := range namedChildren(block) {
			if prior.StartByte() >= stmt.StartByte() {
				break
			}
			if pythonMayAccessExtraGroups(prior, source, names, false) {
				return nil
			}
		}
		return block.Parent()
	}
	return nil
}

// A list conversion copies an existing collection. Only accept set unions
// when every operand is a known set, never dictionaries or overloaded values.
func (b *pythonCollectionBindings) listItems(expr string) ([]string, bool) {
	if !b.builtinList {
		return nil, false
	}
	names := strings.Split(expr, "|")
	var items []string
	complete := true
	for _, part := range names {
		name := strings.TrimSpace(part)
		if !pythonIdentifierRegexp.MatchString(name) {
			return nil, false
		}
		value := b.resolve(name)
		if len(value) < 2 {
			return nil, false
		}
		switch value[0] {
		case '{':
			if !b.sets[name] {
				return nil, false
			}
		case '[', '(':
			if len(names) != 1 {
				return nil, false
			}
		default:
			return nil, false
		}
		values, ok := pythonStringListLiteral("[" + value[1:len(value)-1] + "]")
		items = append(items, values...)
		complete = complete && ok
	}
	return items, complete
}

func pythonSeparateNamespace(n *sitter.Node, source []byte) bool {
	call := n.Parent()
	if call.Kind() != "call" || !call.ChildByFieldName("function").Equals(*n) {
		return false
	}
	args := namedChildren(call.ChildByFieldName("arguments"))
	if len(args) != 2 || args[1].Kind() != "identifier" {
		return false
	}
	// Require a freshly bound dictionary just before the enclosing statement.
	stmt := call
	for stmt.Parent() != nil && stmt.Parent().Kind() != "module" {
		stmt = stmt.Parent()
	}
	prev := stmt.PrevNamedSibling()
	if prev == nil || prev.Kind() != "expression_statement" || prev.NamedChildCount() != 1 {
		return false
	}
	a := prev.NamedChild(0)
	if a.Kind() != "assignment" {
		return false
	}
	left, right := a.ChildByFieldName("left"), a.ChildByFieldName("right")
	return left != nil && left.Kind() == "identifier" && left.Utf8Text(source) == args[1].Utf8Text(source) && right != nil && right.Kind() == "dictionary" && right.NamedChildCount() == 0
}
