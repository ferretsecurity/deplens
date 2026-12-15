package analyze

import (
	"regexp"
	"strings"

	sitter "github.com/tree-sitter/go-tree-sitter"
	python "github.com/tree-sitter/tree-sitter-python/bindings/go"
)

var parenthesizedSetuptoolsImport = regexp.MustCompile(`\bfrom[ \t]+setuptools[ \t]+import[ \t]*\(`)

// Resolve setup imports in module order. Keep byte offsets from the
// original source so the existing argument and collection readers can use them.
func pythonImportedSetupCalls(source []byte, module string) []int {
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
	aliases := map[string]string{}
	var starts []int
	for _, stmt := range namedChildren(root) {
		fromModule := stmt.Kind() == "import_from_statement" && stmt.ChildByFieldName("module_name").Utf8Text(source) == module
		if module == "setuptools" {
			fromModule = fromModule && parenthesizedSetuptoolsImport.Match(source[stmt.StartByte():stmt.EndByte()])
		}
		if fromModule || (module == "skbuild" && stmt.Kind() == "import_statement") {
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
				local := alias.Utf8Text(source)
				delete(aliases, local)
				if fromModule && name.Utf8Text(source) == "setup" {
					aliases[local] = local
				} else if !fromModule && name.Utf8Text(source) == module {
					aliases[local] = local + ".setup"
				}
			}
			continue
		}
		walkNamedNodes(stmt, func(n *sitter.Node) bool {
			switch n.Kind() {
			case "call":
				fn := n.ChildByFieldName("function")
				target := fn.Utf8Text(source)
				local, _, _ := strings.Cut(target, ".")
				if aliases[local] == target && target != "" {
					if n.Parent().Kind() == "expression_statement" && (n.Parent().Parent().Kind() == "module" || pythonSetupMainGuard(n, source) != nil) {
						starts = append(starts, int(n.ChildByFieldName("arguments").StartByte()))
					}
				}
			case "wildcard_import":
				clear(aliases)
			case "identifier":
				// A later assignment, import or other ambiguous use can rebind the name.
				parent := n.Parent()
				if parent.Kind() == "attribute" && parent.Parent().Kind() == "call" && parent.Parent().ChildByFieldName("function").Equals(*parent) {
					return true
				}
				if parent.Kind() != "call" || !parent.ChildByFieldName("function").Equals(*n) {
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
