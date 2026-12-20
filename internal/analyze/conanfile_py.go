package analyze

import (
	"fmt"
	"regexp"
	"strings"

	sitter "github.com/tree-sitter/go-tree-sitter"
	python "github.com/tree-sitter/tree-sitter-python/bindings/go"
)

type conanfilePyParser struct{}

var (
	conanfilePyConanImport     = regexp.MustCompile(`(?m)^\s*from\s+conans?\s+import\b.*\bConanFile\b`)
	conanfilePyRequirementCall = regexp.MustCompile(`(?m)^[\t ]*self\.(requires|build_requires|tool_requires|test_requires|python_requires)[\t ]*\(`)
)

func newConanfilePyParser(conanfilePyMatcherConfig) (sourceAnalyzer, error) {
	return conanfilePyParser{}, nil
}

func (conanfilePyParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	source := string(content)
	if !conanfilePyConanImport.MatchString(source) {
		return sourceAnalyzerResult{}, nil
	}

	dependencies := make([]DependencyReference, 0)
	incomplete := make([]string, 0)
	seen := make(map[string]struct{})
	for _, match := range conanfilePyRequirementCall.FindAllStringSubmatchIndex(source, -1) {
		group := conanfileDependencyGroups[source[match[2]:match[3]]]
		reference, ok := conanfilePyFirstStringArgument(source, match[1])
		if !ok {
			incomplete = append(incomplete, fmt.Sprintf("conanfile.py %s call has a dynamic dependency reference", group.name))
			continue
		}
		dependency, ok := conanfileReference(reference)
		if !ok {
			incomplete = append(incomplete, fmt.Sprintf("conanfile.py %s call has an invalid dependency reference", group.name))
			continue
		}
		dependency.SourceGroup = group.name
		dependency.Scope = group.scope
		key := dependency.SourceGroup + "\x00" + dependency.Raw
		dependencies = appendUniqueDependency(dependencies, seen, key, dependency)
	}

	attributes, err := conanRecipeAttributes(content)
	if err != nil {
		return sourceAnalyzerResult{}, err
	}
	for _, attribute := range attributes {
		group := attribute.group
		references := attribute.values
		if len(references) == 0 {
			incomplete = append(incomplete, fmt.Sprintf("conanfile.py %s attribute has a dynamic dependency reference", group.name))
			continue
		}
		for _, reference := range references {
			dependency, ok := conanfileReference(reference)
			if !ok {
				incomplete = append(incomplete, fmt.Sprintf("conanfile.py %s attribute has an invalid dependency reference", group.name))
				continue
			}
			dependency.SourceGroup = group.name
			dependency.Scope = group.scope
			key := dependency.SourceGroup + "\x00" + dependency.Raw
			dependencies = appendUniqueDependency(dependencies, seen, key, dependency)
		}
	}

	sortDependencyReferences(dependencies)
	return semanticAnalyzerResult(dependencies, incomplete), nil
}

func conanfilePyFirstStringArgument(source string, offset int) (string, bool) {
	value, next, ok := conanfilePyString(source, offset)
	if !ok {
		return "", false
	}
	if next <= offset {
		return "", false
	}
	return value, true
}

func conanfilePyString(source string, offset int) (string, int, bool) {
	for offset < len(source) {
		if strings.ContainsRune(" \t\r\n", rune(source[offset])) {
			offset++
			continue
		}
		if source[offset] == '#' {
			for offset < len(source) && source[offset] != '\n' {
				offset++
			}
			continue
		}
		break
	}
	start := offset
	for offset < len(source) && strings.ContainsRune("rRuUbBfF", rune(source[offset])) {
		offset++
	}
	if offset == len(source) || (source[offset] != '\'' && source[offset] != '"') || strings.ContainsRune(source[start:offset], 'f') || strings.ContainsRune(source[start:offset], 'F') {
		return "", start, false
	}
	quote := source[offset]
	offset++
	var value strings.Builder
	escaped := false
	for offset < len(source) {
		char := source[offset]
		offset++
		if escaped {
			value.WriteByte(char)
			escaped = false
			continue
		}
		if char == '\\' {
			escaped = true
			continue
		}
		if char == quote {
			return value.String(), offset, true
		}
		value.WriteByte(char)
	}
	return "", start, false
}

type conanRecipeAttribute struct {
	group  conanfileDependencyGroup
	values []string
}

// Restrict attribute declarations to the class body. Method locals and
// examples in docstrings can also look like multiline requirements.
func conanRecipeAttributes(content []byte) ([]conanRecipeAttribute, error) {
	var attrs []conanRecipeAttribute
	parser := sitter.NewParser()
	defer parser.Close()
	if err := parser.SetLanguage(sitter.NewLanguage(python.Language())); err != nil {
		return nil, err
	}
	tree := parser.Parse(content, nil)
	defer tree.Close()
	for _, stmt := range namedChildren(tree.RootNode()) {
		if stmt.Kind() == "decorated_definition" {
			stmt = stmt.ChildByFieldName("definition")
		}
		if stmt == nil || stmt.Kind() != "class_definition" {
			continue
		}
		body := stmt.ChildByFieldName("body")
		if body == nil {
			continue
		}
		for _, item := range namedChildren(body) {
			left, right := pythonPlainAssignment(item)
			if left == nil || right == nil || item.HasError() {
				continue
			}
			group, ok := conanfileDependencyGroups[left.Utf8Text(content)]
			if !ok {
				continue
			}
			attrs = append(attrs, conanRecipeAttribute{group, conanRecipeValues(right, content)})
		}
	}
	return attrs, nil
}

// Older recipes may pair a requirement with flags such as "override".
// The flags themselves are never package references.
func conanRecipeValues(value *sitter.Node, content []byte) []string {
	items := []*sitter.Node{value}
	switch value.Kind() {
	case "list", "tuple", "expression_list":
		items = namedChildren(value)
	}
	var refs []string
	for _, item := range items {
		if item.Kind() == "comment" {
			continue
		}
		if item.Kind() == "tuple" || item.Kind() == "parenthesized_expression" {
			var ref *sitter.Node
			for _, part := range namedChildren(item) {
				if part.Kind() == "comment" {
					continue
				}
				if ref == nil {
					ref = part
					continue
				}
				flag, ok := pythonDependencyStringLiteral(part.Utf8Text(content))
				if !ok || (flag != "override" && flag != "private") {
					return nil
				}
			}
			if ref == nil {
				return nil
			}
			item = ref
		}
		if item.Kind() != "string" {
			return nil
		}
		ref, ok := pythonDependencyStringLiteral(item.Utf8Text(content))
		if !ok {
			return nil
		}
		refs = append(refs, ref)
	}
	return refs
}
