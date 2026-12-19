package analyze

import (
	"bytes"
	"fmt"
	"slices"
	"strings"

	sitter "github.com/tree-sitter/go-tree-sitter"
	tstypescript "github.com/tree-sitter/tree-sitter-typescript/bindings/go"
)

type meteorParser struct{}

func newMeteorParser(struct{}) (sourceAnalyzer, error) { return meteorParser{}, nil }

func (meteorParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	if !bytes.Contains(content, []byte("Npm")) || !bytes.Contains(content, []byte("Package")) {
		return sourceAnalyzerResult{}, nil
	}
	parser := sitter.NewParser()
	defer parser.Close()
	if err := parser.SetLanguage(sitter.NewLanguage(tstypescript.LanguageTypescript())); err != nil {
		return sourceAnalyzerResult{}, fmt.Errorf("configure Meteor parser for %q: %w", path, err)
	}
	tree := parser.Parse(content, nil)
	defer tree.Close()
	var deps []DependencyReference
	var notes []string
	described := false
	for _, stmt := range namedChildren(tree.RootNode()) {
		if stmt.Kind() != "expression_statement" || stmt.HasError() {
			continue
		}
		call := stmt.NamedChild(0)
		if call == nil || call.Kind() != "call_expression" {
			continue
		}
		switch nodeText(call.ChildByFieldName("function"), content) {
		case "Package.describe":
			described = true
			continue
		case "Npm.depends":
		default:
			continue
		}
		args := namedChildren(call.ChildByFieldName("arguments"))
		args = slices.DeleteFunc(args, func(n *sitter.Node) bool { return n.Kind() == "comment" })
		if len(args) != 1 || args[0].Kind() != "object" {
			notes = append(notes, "expected a literal Npm.depends object")
			continue
		}
		for _, pair := range namedChildren(args[0]) {
			if pair.Kind() == "comment" {
				continue
			}
			key, value := pair.ChildByFieldName("key"), pair.ChildByFieldName("value")
			if pair.Kind() != "pair" || key == nil || value == nil || value.Kind() != "string" ||
				(key.Kind() != "property_identifier" && key.Kind() != "string") {
				notes = append(notes, "expected a literal Npm.depends entry")
				continue
			}
			name := nodeText(key, content)
			if key.Kind() == "string" {
				name = name[1 : len(name)-1]
			}
			raw := nodeText(value, content)
			spec := strings.TrimSpace(raw[1 : len(raw)-1])
			if !npmOverrideName.MatchString(name) || spec == "" || strings.Contains(spec, `\`) {
				notes = append(notes, "invalid Npm.depends entry")
				continue
			}
			deps = append(deps, packageJSONDependency(name, spec, "Npm.depends", ScopeRuntime))
		}
	}
	if !described || len(deps) == 0 && len(notes) == 0 {
		return sourceAnalyzerResult{}, nil
	}
	return semanticAnalyzerResult(deps, notes), nil
}
