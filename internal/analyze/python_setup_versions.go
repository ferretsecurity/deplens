package analyze

import (
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	sitter "github.com/tree-sitter/go-tree-sitter"
	python "github.com/tree-sitter/tree-sitter-python/bindings/go"
)

type pythonSetupFile struct{ root, path string }

// Only accept literal segments relative to the setup script, inside the scan.
// A missing helper is not evidence that the fallback has the same behavior.
func (file pythonSetupFile) readHelper(parts []*sitter.Node, src []byte) []byte {
	rel, err := filepath.Rel(file.root, file.path)
	if err != nil || !filepath.IsLocal(rel) {
		return nil
	}
	path := filepath.Dir(rel)
	for _, part := range parts {
		name, ok := pythonDependencyStringLiteral(part.Utf8Text(src))
		if !ok || name == "" || strings.ContainsAny(name, "/\\:") {
			return nil
		}
		path = filepath.Join(path, name)
		if !filepath.IsLocal(path) {
			return nil
		}
	}
	if filepath.Ext(path) != ".py" {
		return nil
	}
	root, err := os.OpenRoot(file.root)
	if err != nil {
		return nil
	}
	defer root.Close()
	const limit = 256 << 10
	info, err := root.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return nil
	}
	f, err := root.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || len(data) > limit {
		return nil
	}
	return data
}

func pythonLoaderImports(body []*sitter.Node, src []byte) bool {
	var osImport, utilImport bool
	for _, s := range body {
		switch s.Utf8Text(src) {
		case "import os":
			osImport = true
		case "import importlib.util":
			utilImport = true
		default:
			if !pythonNamespaceSafe(s, src, "os") || !pythonNamespaceSafe(s, src, "importlib") || !pythonNamespaceSafe(s, src, "__file__") {
				return false
			}
		}
	}
	return osImport && utilImport
}

func (file pythonSetupFile) versionMappedGroups(stmt *sitter.Node, src []byte, fields map[string]*sitter.Node, result map[string][]string) {
	module := stmt.Parent().Parent().Parent()
	body := pythonStatements(module)
	for i, s := range body {
		names := pythonNames{}
		if i+6 > len(body) || !names.match(s, src, "$dir = os . path . abspath ( os . path . dirname ( __file__ ) )") {
			continue
		}
		left, right := pythonPlainAssignment(body[i+1])
		if left == nil || left.Kind() != "identifier" || right.Kind() != "call" || right.ChildByFieldName("function").Utf8Text(src) != "os.path.join" {
			return
		}
		args := namedChildren(right.ChildByFieldName("arguments"))
		if len(args) < 2 || args[0].Utf8Text(src) != names["$dir"] {
			return
		}
		names["$path"] = left.Utf8Text(src)
		if !names.match(body[i+2], src, "if not os . path . exists ( $path ) : $path = os . path . join ( $dir , @string )") ||
			!names.match(body[i+3], src, "$spec = importlib . util . spec_from_file_location ( @string , $path )") ||
			!names.match(body[i+4], src, "$module = importlib . util . module_from_spec ( $spec )") ||
			!names.match(body[i+5], src, "$spec . loader . exec_module ( $module )") {
			return
		}
		if !pythonLoaderImports(body[:i], src) || body[i+5].EndByte() >= stmt.StartByte() {
			return
		}
		helper := file.readHelper(args[1:], src)
		if len(helper) == 0 {
			return
		}
		for _, field := range []string{"install_requires", "extras_require"} {
			value := fields[field]
			if value == nil || value.Kind() != "identifier" {
				continue
			}
			vars := maps.Clone(names)
			vars["$input"] = value.Utf8Text(src)
			literals := mappedInputs(body[i+6:], stmt, src, vars, field)
			if len(literals) == 0 {
				continue
			}
			keys := versionLookupKeys(helper, vars["$fn"])
			if keys == nil {
				continue
			}
			for _, raw := range literals {
				if !keys[raw] {
					result[field] = append(result[field], raw)
				}
			}
		}
		return
	}
}

// Recover only the original lists. A group added later is not an alias
// for a literal group, and an overwrite invalidates the original key.
func mappedInputs(body []*sitter.Node, stmt *sitter.Node, src []byte, names pythonNames, field string) []string {
	var groups map[string]*sitter.Node
	transformed := false
	id, mod := names["$input"], names["$module"]
	statements := append([]*sitter.Node{}, body...)
	for i, s := range statements {
		if s.Equals(*stmt.Parent().Parent()) {
			statements = append(statements[:i], pythonStatements(stmt.Parent())...)
			break
		}
	}
	for _, s := range statements {
		if s.StartByte() >= stmt.StartByte() {
			break
		}
		l, r := pythonPlainAssignment(s)
		if l != nil && l.Utf8Text(src) == id {
			if transformed {
				return nil
			}
			if groups == nil {
				if !pythonNamespaceSafe(r, src, id) || !pythonNamespaceSafe(r, src, mod) {
					return nil
				}
				if field == "extras_require" && r.Kind() == "dictionary" {
					groups = pythonSetupFields(r, src)
				} else if field == "install_requires" && r.Kind() == "list" {
					groups = map[string]*sitter.Node{"": r}
				}
				if groups == nil {
					return nil
				}
				continue
			}
			pattern := "$module . $fn ( $input )"
			if field == "extras_require" {
				pattern = "{ $k : $module . $fn ( $v ) for $k , $v in $input . items ( ) }"
			}
			if !names.match(r, src, pattern) || field == "extras_require" && (names["$k"] == names["$v"] || names["$k"] == mod || names["$v"] == mod) {
				return nil
			}
			transformed = true
			continue
		}
		if !pythonNamespaceSafe(s, src, mod) {
			// The other setup field can have an independent transform.
			if field == "install_requires" && pythonNamespaceSafe(s, src, id) {
				other := pythonNames{"$module": mod}
				if other.match(s, src, "$group = { $k : $module . $fn ( $v ) for $k , $v in $group . items ( ) }") && other["$group"] != mod {
					continue
				}
			}
			// Other calls may read metadata, but never accept a rebind or write.
			call := s.NamedChild(0)
			if l != nil && l.Kind() == "identifier" && l.Utf8Text(src) != mod {
				call = r
			}
			if call == nil || call.Kind() != "call" {
				return nil
			}
			fn := call.ChildByFieldName("function")
			if fn.Kind() != "attribute" || fn.ChildByFieldName("object").Utf8Text(src) != mod {
				return nil
			}
		}
		if pythonNamespaceSafe(s, src, id) {
			continue
		}
		if field != "extras_require" || groups == nil || transformed {
			return nil
		}
		if obj, key, ok := pythonLiteralSubscript(l, src); ok && obj == id && r.Kind() == "identifier" && r.Utf8Text(src) != id {
			delete(groups, key)
			continue
		}
		if s.Kind() != "for_statement" || s.ChildByFieldName("alternative") != nil {
			return nil
		}
		loop := maps.Clone(names)
		if !loop.match(s.ChildByFieldName("left"), src, "$key") || s.ChildByFieldName("right").Kind() != "list" ||
			!loop.match(s.ChildByFieldName("body"), src, "$dest += $input [ $key ]") || loop["$dest"] == id || loop["$key"] == id {
			return nil
		}
	}
	if !transformed {
		return nil
	}
	var values []string
	for _, key := range slices.Sorted(maps.Keys(groups)) {
		values = append(values, pythonGroupLiterals(groups[key], src)...)
	}
	return values
}

// Prove that the helper maps exact dictionary hits and otherwise returns
// its input unchanged, optionally flattening list-valued version pins.
func versionLookupKeys(src []byte, fn string) map[string]bool {
	parser := sitter.NewParser()
	defer parser.Close()
	if parser.SetLanguage(sitter.NewLanguage(python.Language())) != nil {
		return nil
	}
	tree := parser.Parse(src, nil)
	defer tree.Close()
	root := tree.RootNode()
	if root.HasError() {
		return nil
	}
	names := pythonNames{}
	stmts := pythonStatements(root)
	var definition *sitter.Node
	for _, s := range stmts {
		if s.Kind() == "function_definition" && s.ChildByFieldName("name").Utf8Text(src) == fn {
			if definition != nil || s.Child(0).Kind() != "def" {
				return nil
			}
			definition = s
			params := s.ChildByFieldName("parameters")
			block := pythonStatements(s.ChildByFieldName("body"))
			if len(block) != 2 || (!names.match(params, src, "( $args : list )") && !names.match(params, src, "( $args )")) ||
				!names.match(block[0], src, "$resolved = [ $table . get ( $pkg , $pkg ) for $pkg in $args ]") ||
				!names.match(block[1], src, "return [ $req for $item in $resolved for $req in ( $item if isinstance ( $item , list ) else [ $item ] ) ]") {
				return nil
			}
		} else if !pythonNamespaceSafe(s, src, fn) {
			return nil
		}
	}
	if definition == nil || names["$resolved"] == names["$table"] || names["$args"] == "list" || names["$args"] == "isinstance" || names["$args"] == names["$table"] || names["$pkg"] == names["$table"] {
		return nil
	}
	var keys map[string]*sitter.Node
	rewritten := false
	for _, s := range stmts {
		if s.Equals(*definition) {
			continue
		}
		if l, _ := pythonPlainAssignment(s); l != nil && (l.Utf8Text(src) == "list" || l.Utf8Text(src) == "isinstance") {
			return nil
		}
		if pythonNamespaceSafe(s, src, names["$table"]) {
			continue
		}
		l, r := pythonPlainAssignment(s)
		if l == nil || l.Utf8Text(src) != names["$table"] || rewritten {
			return nil
		}
		if keys == nil {
			if r.Kind() != "dictionary" {
				return nil
			}
			keys = pythonSetupFields(r, src)
			if keys == nil {
				return nil
			}
			continue
		}
		if !names.match(r, src, "{ $name : [ $name + $v for $v in $ver ] if isinstance ( $ver , list ) else $name + $ver for $name , $ver in $table . items ( ) }") || names["$name"] == names["$ver"] {
			return nil
		}
		rewritten = true
	}
	out := make(map[string]bool, len(keys))
	if keys == nil {
		return nil
	}
	for key := range keys {
		out[key] = true
	}
	return out
}
