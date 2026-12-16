package analyze

import (
	"regexp"

	sitter "github.com/tree-sitter/go-tree-sitter"
	python "github.com/tree-sitter/tree-sitter-python/bindings/go"
)

var parenthesizedSetuptoolsImport = regexp.MustCompile(`\bfrom[ \t]+setuptools[ \t]+import[ \t]*\(`)

// Resolve parenthesized imports in module order. Keep byte offsets from the
// original source so the existing argument and collection readers can use them.
func pythonImportedSetupCalls(source []byte) []int {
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
	aliases := map[string]bool{}
	var starts []int
	for _, stmt := range namedChildren(root) {
		if stmt.Kind() == "import_from_statement" && stmt.ChildByFieldName("module_name").Utf8Text(source) == "setuptools" && parenthesizedSetuptoolsImport.Match(source[stmt.StartByte():stmt.EndByte()]) {
			for i := uint(0); i < stmt.ChildCount(); i++ {
				entry := stmt.Child(i)
				if entry.Kind() == "wildcard_import" {
					clear(aliases)
				}
				if stmt.FieldNameForChild(uint32(i)) != "name" {
					continue
				}
				name, alias := entry, entry
				if entry.Kind() == "aliased_import" {
					name, alias = entry.ChildByFieldName("name"), entry.ChildByFieldName("alias")
				}
				aliases[alias.Utf8Text(source)] = name.Utf8Text(source) == "setup"
			}
			continue
		}
		walkNamedNodes(stmt, func(n *sitter.Node) bool {
			switch n.Kind() {
			case "call":
				fn := n.ChildByFieldName("function")
				if fn.Kind() == "identifier" && aliases[fn.Utf8Text(source)] {
					if n.Parent().Kind() == "expression_statement" && (n.Parent().Parent().Kind() == "module" || pythonSetupMainGuard(n, source) != nil) {
						starts = append(starts, int(n.ChildByFieldName("arguments").StartByte()))
					}
				}
			case "wildcard_import":
				clear(aliases)
			case "identifier":
				// A later assignment, import or other ambiguous use can rebind the name.
				if parent := n.Parent(); parent.Kind() != "call" || !parent.ChildByFieldName("function").Equals(*n) {
					delete(aliases, n.Utf8Text(source))
				}
				switch n.Utf8Text(source) {
				case "exec", "globals", "locals":
					clear(aliases)
				}
			}
			return true
		})
	}
	return starts
}
