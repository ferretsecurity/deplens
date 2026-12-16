package analyze

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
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
		obj := args[0]
		data, err := normalizeJSONConfig(content[obj.StartByte():obj.EndByte()], true)
		var specs map[string]string
		if err != nil || json.Unmarshal(data, &specs) != nil {
			notes = append(notes, "unsupported Npm.depends object")
			continue
		}
		for _, name := range slices.Sorted(maps.Keys(specs)) {
			spec := strings.TrimSpace(specs[name])
			if !npmOverrideName.MatchString(name) || spec == "" {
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
