package analyze

import (
	"regexp"
	"strings"
)

type kotlinScriptParser struct{}

func newKotlinScriptParser(struct{}) (sourceAnalyzer, error) { return kotlinScriptParser{}, nil }

var kotlinFileAnnotation = regexp.MustCompile(`^\s*@file\s*:\s*([a-zA-Z_][\w.]*)\s*\(`)
var kotlinScriptCoordinate = regexp.MustCompile(`^"(([a-zA-Z0-9_][\w.-]*:[a-zA-Z0-9_][\w.-]*):([a-zA-Z0-9_][\w.+-]*|[\[(][\w.+-]*,[\w.+-]*[\])])(?:@([\w.-]+))?)"$`)

func (kotlinScriptParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	source, code, err := jvmBuildLexicalContent(path, strings.TrimPrefix(string(content), "\uFEFF"), "Kotlin script")
	if err != nil {
		return sourceAnalyzerResult{}, err
	}
	var deps []DependencyReference
	for {
		header := kotlinFileAnnotation.FindStringSubmatch(source)
		if header == nil {
			break
		}
		end := len(header[0])
		start := end
		var args []string
		// Only top-level arguments count. Ignore commas inside options and quoted strings.
		depth := 1
		for ; end < len(code) && depth > 0; end++ {
			switch code[end] {
			case '(', '[', '{':
				depth++
			case ')', ']', '}':
				depth--
			}
			if depth == 0 || depth == 1 && code[end] == ',' {
				args = append(args, strings.TrimSpace(source[start:end]))
				start = end + 1
			}
		}
		if depth != 0 || code[end-1] != ')' {
			break
		}
		source, code = source[end:], code[end:]
		if header[1] != "DependsOn" {
			continue
		}
		for _, arg := range args {
			m := kotlinScriptCoordinate.FindStringSubmatch(arg)
			if m == nil {
				continue
			}
			dep := DependencyReference{Raw: m[1], Name: m[2], VersionConstraint: m[3], SourceGroup: "@file:DependsOn", Relationship: RelationshipDirect, OriginKind: OriginRegistry, Scope: ScopeRuntime}
			if m[4] != "" {
				dep.Attributes = map[string]string{"extension": m[4]}
			}
			deps = append(deps, dep)
		}
	}
	if len(deps) == 0 {
		return sourceAnalyzerResult{}, nil
	}
	return semanticAnalyzerResult(deps, nil), nil
}
