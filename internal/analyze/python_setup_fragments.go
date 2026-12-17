package analyze

import (
	"maps"
	"regexp"
	"slices"
	"strings"

	sitter "github.com/tree-sitter/go-tree-sitter"
	python "github.com/tree-sitter/tree-sitter-python/bindings/go"
)

// Keep literal parts of setup arguments when the complete expression cannot
// be resolved. Use the local resolver first, then check supported cross-scope lists.
func pythonSetupFragments(source []byte, start int) map[string][]string {
	return (pythonSetupFile{}).fragments(source, start)
}
func (file pythonSetupFile) fragments(source []byte, start int) map[string][]string {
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
	var augmented []string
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
		if mapping == nil {
			fields = pythonAssignedOptions(block, stmt, unpack.NamedChild(0), source)
			augmented = pythonAugmentedOption(block, stmt, fields["install_requires"], source)
		}
	}
	if len(fields) == 0 {
		return nil
	}
	var reads []pythonGroupRead
	field := "install_requires"
	var sequence func(*sitter.Node, int) []string
	sequence = func(n *sitter.Node, depth int) []string {
		n = resolve(n)
		if n == nil || depth > 32 {
			return nil
		}
		switch n.Kind() {
		case "subscript":
			if name, key, ok := pythonLiteralSubscript(n, source); ok {
				reads = append(reads, pythonGroupRead{name, key, field, n.StartByte()})
			}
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
	result["install_requires"] = append(sequence(fields["install_requires"], 0), augmented...)
	// Build and test requirements keep their stricter binding rules. Only
	// recover inline literals from unpacked options for those scopes.
	for _, key := range []string{"setup_requires", "tests_require"} {
		if value := fields[key]; value != nil {
			result[key] = pythonGroupLiterals(value, source)
		}
	}
	field = "extras_require"
	extras := pythonSetupFields(resolve(fields["extras_require"]), source)
	for _, key := range slices.Sorted(maps.Keys(extras)) {
		v := extras[key]
		result["extras_require"] = append(result["extras_require"], sequence(v, 0)...)
	}
	pythonSelectedGroups(block, stmt, source, reads, result)
	pythonScopedLists(stmt, source, fields, extras, result)
	if block.Kind() == "module" {
		pythonFilteredGroups(stmt, source, fields, result)
	} else if block.Parent().Kind() == "if_statement" && file.root != "" && strings.Contains(string(source), "spec_from_file_location") {
		file.versionMappedGroups(stmt, source, fields, result)
	}
	if len(result["install_requires"]) == 0 {
		result["install_requires"] = pythonSplitRequirements(root, block, fields["install_requires"], source)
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
	name := fn.ChildByFieldName("name").Utf8Text(source)
	if fn.Child(0).Kind() != "def" || fn.ChildByFieldName("parameters").NamedChildCount() != 0 {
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
		return pythonMainBlock(body, source) && body.Utf8Text(source) == name+"()"
	}
	return false
}

func pythonFragmentBindings(block, stmt *sitter.Node, source []byte) func(*sitter.Node) *sitter.Node {
	// Count every access, including captures and writes through aliases. A key
	// in a keyword argument is a label, not a read of the local variable.
	uses := map[string]int{}
	values := map[string]*sitter.Node{}
	helpers := map[string]*sitter.Node{}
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
		if s.Kind() == "function_definition" {
			helpers[s.ChildByFieldName("name").Utf8Text(source)] = s
		}
		if s.Kind() == "expression_statement" && s.NamedChildCount() == 1 && s.NamedChild(0).Kind() == "assignment" {
			a := s.NamedChild(0)
			if left := a.ChildByFieldName("left"); left != nil && left.Kind() == "identifier" && a.ChildByFieldName("type") == nil {
				values[left.Utf8Text(source)] = a.ChildByFieldName("right")
			}
		}
	}
	return func(n *sitter.Node) *sitter.Node {
		if n != nil && n.Kind() == "call" && n.ChildByFieldName("arguments").NamedChildCount() == 0 {
			name := n.ChildByFieldName("function").Utf8Text(source)
			if fn := helpers[name]; uses[name] == 2 && fn != nil && fn.EndByte() < n.StartByte() {
				return pythonLiteralReturn(fn)
			}
		}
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

// A final literal return can be a fallback. Retain the partial diagnostic
// and never evaluate the helper or follow other calls inside it.
func pythonLiteralReturn(fn *sitter.Node) *sitter.Node {
	if fn.Child(0).Kind() != "def" || fn.ChildByFieldName("parameters").NamedChildCount() != 0 {
		return nil
	}
	body := fn.ChildByFieldName("body")
	generator := false
	walkNamedNodes(body, func(n *sitter.Node) bool {
		if n.Kind() == "yield" {
			generator = true
		}
		return !generator
	})
	if generator {
		return nil
	}
	var result *sitter.Node
	for _, child := range namedChildren(body) {
		if child.Kind() == "comment" {
			continue
		}
		if result != nil {
			return nil
		}
		switch child.Kind() {
		case "expression_statement":
		case "if_statement":
			if child.ChildByFieldName("alternative") != nil {
				return nil
			}
			switch child.ChildByFieldName("condition").Kind() {
			case "call", "not_operator", "comparison_operator":
			default:
				return nil
			}
		case "return_statement":
			if child.NamedChildCount() != 1 {
				return nil
			}
			result = child.NamedChild(0)
			if result.Kind() != "list" && result.Kind() != "tuple" {
				return nil
			}
		default:
			return nil
		}
	}
	return result
}

// The expression stays in raw. Parse only the literal name and extras.
const pythonRequirementBase = `([a-zA-Z0-9][a-zA-Z0-9_.-]*(?:\[[\w.-]+(?:,[\w.-]+)*\])?)`
const pythonComparison = `\s*(?:==|>=|<=|~=|!=|>|<)\s*`
const pythonVersionExpr = `[a-zA-Z_]\w*(?:\.[a-zA-Z_]\w*)*(?:\(\))?`
const pythonFStringPin = pythonComparison + `\{` + pythonVersionExpr + `\}`

var pythonFStringRequirement = regexp.MustCompile(`^[fF](['"])` + pythonRequirementBase + pythonFStringPin + `(?:\s*,` + pythonFStringPin + `)*(['"])$`)
var pythonFormattedPin = regexp.MustCompile(`^(['"])` + pythonRequirementBase + pythonComparison + `(%s|\{\w*\})(['"])(.*)$`)
var pythonFormatArg = regexp.MustCompile(`^` + pythonVersionExpr + `$`)

func pythonFormattedRequirement(expr string) string {
	if m := pythonFStringRequirement.FindStringSubmatch(expr); m != nil && m[1] == m[3] {
		return m[2]
	}
	m := pythonFormattedPin.FindStringSubmatch(expr)
	if m == nil || m[1] != m[4] {
		return ""
	}
	tail := strings.TrimSpace(m[5])
	var arg string
	if m[3] == "%s" {
		if !strings.HasPrefix(tail, "%") {
			return ""
		}
		arg = tail[1:]
	} else {
		if !strings.HasPrefix(tail, ".format(") || !strings.HasSuffix(tail, ")") {
			return ""
		}
		arg = tail[8 : len(tail)-1]
		if key := strings.Trim(m[3], "{}"); key != "" {
			label, value, ok := strings.Cut(arg, "=")
			if !ok || strings.TrimSpace(label) != key {
				return ""
			}
			arg = value
		}
	}
	if !pythonFormatArg.MatchString(strings.TrimSpace(arg)) {
		return ""
	}
	return m[2]
}
