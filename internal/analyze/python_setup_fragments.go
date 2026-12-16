package analyze

import (
	"maps"
	"slices"

	sitter "github.com/tree-sitter/go-tree-sitter"
	python "github.com/tree-sitter/tree-sitter-python/bindings/go"
)

// Keep literal parts of setup arguments when the complete expression cannot
// be resolved. Only follow single-use bindings in the call's own block.
func pythonSetupFragments(source []byte, start int) map[string][]string {
	parser := sitter.NewParser()
	defer parser.Close()
	if parser.SetLanguage(sitter.NewLanguage(python.Language())) != nil {
		return nil
	}
	tree := parser.Parse(source, nil)
	defer tree.Close()
	root := tree.RootNode()
	if root.HasError() {
		return nil
	}
	args := root.NamedDescendantForByteRange(uint(start), uint(start+1))
	if args == nil || args.Kind() != "argument_list" || args.StartByte() != uint(start) {
		return nil
	}
	stmt := args.Parent().Parent()
	if stmt == nil || stmt.Kind() != "expression_statement" {
		return nil
	}
	block := stmt.Parent()
	if block.Kind() == "block" {
		owner := block.Parent()
		if owner.Parent().Kind() != "module" {
			return nil
		}
		switch owner.Kind() {
		case "try_statement":
			if !owner.ChildByFieldName("body").Equals(*block) {
				return nil
			}
		case "function_definition":
			if !pythonInvokedMain(owner, source) {
				return nil
			}
		case "if_statement":
			if !pythonMainBlock(block, source) {
				return nil
			}
		default:
			return nil
		}
	} else if block.Kind() != "module" {
		return nil
	}

	resolve := pythonFragmentBindings(block, stmt, source)
	if resolve == nil {
		return nil
	}
	fields := pythonSetupFields(args, source)
	if args.NamedChildCount() == 1 && args.NamedChild(0).Kind() == "dictionary_splat" {
		unpack := args.NamedChild(0)
		if unpack.NamedChildCount() != 1 {
			return nil
		}
		mapping := resolve(unpack.NamedChild(0))
		if mapping != nil && mapping.Kind() == "call" && mapping.ChildByFieldName("function").Utf8Text(source) == "dict" && pythonUsesBuiltin(root, source, "dict") {
			mapping = mapping.ChildByFieldName("arguments")
		}
		fields = pythonSetupFields(mapping, source)
	}
	if len(fields) == 0 {
		return nil
	}
	var sequence func(*sitter.Node, int) []string
	sequence = func(n *sitter.Node, depth int) []string {
		n = resolve(n)
		if n == nil || depth > 32 {
			return nil
		}
		switch n.Kind() {
		case "parenthesized_expression":
			if n.NamedChildCount() == 1 {
				return sequence(n.NamedChild(0), depth+1)
			}
		case "binary_operator":
			if n.ChildByFieldName("operator").Kind() == "+" {
				return append(sequence(n.ChildByFieldName("left"), depth+1), sequence(n.ChildByFieldName("right"), depth+1)...)
			}
		case "list", "tuple":
			return pythonGroupLiterals(n, source)
		}
		return nil
	}
	result := map[string][]string{}
	result["install_requires"] = sequence(fields["install_requires"], 0)
	// Build and test requirements keep their stricter binding rules. Only
	// recover inline literals from unpacked options for those scopes.
	for _, key := range []string{"setup_requires", "tests_require"} {
		if value := fields[key]; value != nil {
			result[key] = pythonGroupLiterals(value, source)
		}
	}
	extras := pythonSetupFields(resolve(fields["extras_require"]), source)
	for _, key := range slices.Sorted(maps.Keys(extras)) {
		v := extras[key]
		result["extras_require"] = append(result["extras_require"], sequence(v, 0)...)
	}
	return result
}

func pythonSetupFields(n *sitter.Node, source []byte) map[string]*sitter.Node {
	if n == nil || (n.Kind() != "dictionary" && n.Kind() != "argument_list") {
		return nil
	}
	fields := map[string]*sitter.Node{}
	for _, pair := range namedChildren(n) {
		if pair.Kind() == "comment" {
			continue
		}
		var key string
		switch pair.Kind() {
		case "pair":
			var ok bool
			key, ok = pythonDependencyStringLiteral(pair.ChildByFieldName("key").Utf8Text(source))
			if !ok {
				return nil
			}
		case "keyword_argument":
			key = pair.ChildByFieldName("name").Utf8Text(source)
		default:
			return nil
		}
		if fields[key] != nil {
			return nil
		}
		fields[key] = pair.ChildByFieldName("value")
	}
	return fields
}

func pythonInvokedMain(fn *sitter.Node, source []byte) bool {
	if fn.ChildByFieldName("name").Utf8Text(source) != "main" || fn.ChildByFieldName("parameters").NamedChildCount() != 0 {
		return false
	}
	for _, stmt := range namedChildren(fn.Parent()) {
		if stmt.StartByte() < fn.EndByte() || stmt.Kind() == "comment" {
			continue
		}
		if stmt.Kind() != "if_statement" {
			return false
		}
		body := stmt.ChildByFieldName("consequence")
		return pythonMainBlock(body, source) && body.Utf8Text(source) == "main()"
	}
	return false
}

func pythonFragmentBindings(block, stmt *sitter.Node, source []byte) func(*sitter.Node) *sitter.Node {
	// Count every access, including captures and writes through aliases. A key
	// in a keyword argument is a label, not a read of the local variable.
	uses := map[string]int{}
	values := map[string]*sitter.Node{}
	for _, s := range namedChildren(block) {
		if s.StartByte() > stmt.StartByte() {
			break
		}
		if !pythonNamespaceSafe(s, source, "") {
			return nil
		}
		walkNamedNodes(s, func(n *sitter.Node) bool {
			if n.Kind() == "identifier" {
				parent := n.Parent()
				// Appending does not invalidate items already in the list.
				if parent.Kind() == "attribute" && parent.Parent().Kind() == "call" && pythonMethodArguments(parent.Parent(), source, n.Utf8Text(source), "append") != nil && parent.ChildByFieldName("object").Equals(*n) {
					return false
				}
				if parent.Kind() != "keyword_argument" || !parent.ChildByFieldName("name").Equals(*n) {
					uses[n.Utf8Text(source)]++
				}
			}
			return true
		})
		if s.Kind() == "expression_statement" && s.NamedChildCount() == 1 && s.NamedChild(0).Kind() == "assignment" {
			a := s.NamedChild(0)
			if left := a.ChildByFieldName("left"); left != nil && left.Kind() == "identifier" && a.ChildByFieldName("type") == nil {
				values[left.Utf8Text(source)] = a.ChildByFieldName("right")
			}
		}
	}
	return func(n *sitter.Node) *sitter.Node {
		if n != nil && n.Kind() == "identifier" {
			key := n.Utf8Text(source)
			if v := values[key]; uses[key] == 2 && v != nil && v.EndByte() < n.StartByte() {
				return v
			}
			return nil
		}
		return n
	}
}
