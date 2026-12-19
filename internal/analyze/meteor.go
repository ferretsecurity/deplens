package analyze

import (
	"bytes"
	"fmt"
	"maps"
	"slices"
	"strconv"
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
		specs, ok := meteorSpecs(args[0], content)
		if !ok {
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

func meteorSpecs(obj *sitter.Node, content []byte) (map[string]string, bool) {
	specs := make(map[string]string)
	for _, pair := range namedChildren(obj) {
		if pair.Kind() == "comment" {
			continue
		}
		if pair.Kind() != "pair" {
			return nil, false
		}
		key := pair.ChildByFieldName("key")
		name, ok := meteorString(key, content)
		if key != nil && key.Kind() == "property_identifier" {
			name, ok = nodeText(key, content), true
		}
		spec, literal := meteorString(pair.ChildByFieldName("value"), content)
		if !ok || !literal {
			return nil, false
		}
		specs[name] = spec
	}
	return specs, true
}

func meteorString(node *sitter.Node, content []byte) (string, bool) {
	if node == nil || node.Kind() != "string" {
		return "", false
	}
	raw := nodeText(node, content)
	var value strings.Builder
	for rest := raw[1 : len(raw)-1]; rest != ""; {
		r, _, tail, err := strconv.UnquoteChar(rest, raw[0])
		if err != nil {
			return "", false
		}
		value.WriteRune(r)
		rest = tail
	}
	return value.String(), true
}
