package analyze

import (
	"cmp"
	"regexp"
	"strings"
)

type scalaSBTBuildMatcherConfig struct{}

type scalaSBTBuildParser struct{ plugins bool }

var (
	scalaSBTDependencyDeclaration = regexp.MustCompile(`"([^"\r\n]+)"\s*(%%%|%%|%)\s*"([^"\r\n]+)"\s*%\s*((?:"[^"\r\n]*"|\([^)\r\n]*\)|[^%\r\n,;)])+)(?:\s*%\s*(?:"([^"\r\n]+)"|(Test)\b))?`)
	scalaSBTDependencyModifier    = regexp.MustCompile(`\s+exclude(?:All)?\s*\(`)
	scalaSBTValDeclaration        = regexp.MustCompile(`\bval\s+([A-Za-z_][A-Za-z0-9_]*)\b`)
	scalaSBTLiteralVal            = regexp.MustCompile(`(?m)^[ \t]*(?:lazy[ \t]+)?val[ \t]+([A-Za-z_][A-Za-z0-9_]*)[ \t]*=[ \t]*"([^"\\\r\n]+)"[ \t]*;?[ \t]*\r?$`)
	scalaSBTString                = regexp.MustCompile(`"(?:\\.|[^"\\])*"`)
)

func newScalaSBTBuildParser(scalaSBTBuildMatcherConfig) (sourceAnalyzer, error) {
	return scalaSBTBuildParser{}, nil
}

func newScalaSBTPluginParser(scalaSBTBuildMatcherConfig) (sourceAnalyzer, error) {
	return scalaSBTBuildParser{plugins: true}, nil
}

var sbtPluginStart = regexp.MustCompile(`(?m)^[ \t]*addSbtPlugin\s*\(\s*`)

func (p scalaSBTBuildParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	cleaned, err := stripExecutableDSLComments(path, string(content))
	if err != nil {
		return sourceAnalyzerResult{}, err
	}

	versions := make(map[string]string)
	masked := scalaSBTString.ReplaceAllStringFunc(cleaned, func(value string) string { return strings.Repeat("~", len(value)) })
	counts := make(map[string]int)
	for _, match := range scalaSBTValDeclaration.FindAllStringSubmatch(masked, -1) {
		counts[match[1]]++
	}

	cursor, depth := 0, 0
	for _, match := range scalaSBTLiteralVal.FindAllStringSubmatchIndex(cleaned, -1) {
		for ; cursor < match[0]; cursor++ {
			switch masked[cursor] {
			case '{':
				depth++
			case '}':
				depth--
			}
		}
		name := cleaned[match[2]:match[3]]
		if counts[name] == 1 && depth == 0 {
			versions[name] = cleaned[match[4]:match[5]]
		}
	}
	incomplete := make([]string, 0)
	dependencies := make([]DependencyReference, 0)
	seen := make(map[string]struct{})
	var matches [][]string
	if p.plugins {
		for _, loc := range sbtPluginStart.FindAllStringIndex(masked, -1) {
			start := loc[1]
			end := sbtExpressionEnd(masked, start, true)
			if end >= len(masked) || masked[end] != ')' {
				incomplete = append(incomplete, "addSbtPlugin: unsupported argument")
				continue
			}
			arg := strings.TrimSpace(cleaned[start:end])
			match := scalaSBTDependencyDeclaration.FindStringSubmatch(arg)
			if match == nil || match[0] != arg {
				incomplete = append(incomplete, "addSbtPlugin: unsupported coordinate")
				continue
			}
			matches = append(matches, match)
		}
	} else {
		expressions := sbtLibraryExpressions(cleaned, masked, counts)
		matches = scalaSBTDependencyDeclaration.FindAllStringSubmatch(expressions, -1)
	}
	for _, match := range matches {
		configuration := cmp.Or(match[5], match[6])
		expression := strings.TrimSpace(match[4])
		if modifier := scalaSBTDependencyModifier.FindStringIndex(expression); modifier != nil {
			expression = expression[:modifier[0]]
		}
		version := versions[expression]
		if scalaSBTString.FindString(expression) == expression {
			version = strings.Trim(expression, `"`)
		}
		dependency := scalaSBTDependency(match[1], match[2], match[3], version, configuration)
		if p.plugins {
			dependency.Scope = ScopeBuild
			dependency.SourceGroup = "addSbtPlugin"
		}
		if version == "" {
			dependency.Raw = match[1] + match[2] + match[3] + "@" + expression
			incomplete = append(incomplete, dependency.SourceGroup+": cannot resolve version expression "+expression)
		}
		key := dependency.Raw + "\x00" + string(dependency.Scope)
		dependencies = appendUniqueDependency(dependencies, seen, key, dependency)
	}

	sortDependencyReferences(dependencies)
	return semanticAnalyzerResult(dependencies, incomplete), nil
}

func scalaSBTDependency(group, crossVersion, artifact, version, configuration string) DependencyReference {
	scope := ScopeRuntime
	if strings.Contains(strings.ToLower(configuration), "test") {
		scope = ScopeTest
	}

	return DependencyReference{
		Raw:               group + crossVersion + artifact + "@" + version,
		Name:              group + ":" + artifact,
		VersionConstraint: strings.TrimSpace(version),
		SourceGroup:       "libraryDependencies",
		OriginKind:        OriginRegistry,
		Relationship:      RelationshipDirect,
		Scope:             scope,
	}
}

var (
	sbtLibrarySetting = regexp.MustCompile(`\blibraryDependencies\s*(?:\+\+?=|:=)\s*`)
	sbtModuleBinding  = regexp.MustCompile(`(?m)^[ \t]*(?:lazy[ \t]+)?val[ \t]+([a-zA-Z_]\w*)[ \t]*(?::[ \t]*ModuleID)?[ \t]*=\s*`)
	sbtModuleUse      = regexp.MustCompile(`(?:^|[(,])\s*([a-zA-Z_]\w*)\s*`)
)

// Select the right-hand sides of library settings, including multiline lists.
// Keep string offsets aligned so punctuation inside a coordinate has no effect.
func sbtLibraryExpressions(source, masked string, counts map[string]int) string {
	var selected strings.Builder
	used := map[string]bool{}
	for _, loc := range sbtLibrarySetting.FindAllStringIndex(masked, -1) {
		start := loc[1]
		end := sbtExpressionEnd(masked, start, false)
		selected.WriteString(source[start:end])
		selected.WriteString(";\n")
		expr := masked[start:end]
		for _, use := range sbtModuleUse.FindAllStringSubmatchIndex(expr, -1) {
			if use[1] == len(expr) || expr[use[1]] == ',' || expr[use[1]] == ')' {
				used[expr[use[2]:use[3]]] = true
			}
		}
	}
	cursor, depth := 0, 0
	for _, loc := range sbtModuleBinding.FindAllStringSubmatchIndex(masked, -1) {
		for ; cursor < loc[0]; cursor++ {
			switch masked[cursor] {
			case '{':
				depth++
			case '}':
				depth--
			}
		}
		name := source[loc[2]:loc[3]]
		if depth == 0 && used[name] && counts[name] == 1 {
			selected.WriteString(source[loc[1]:sbtExpressionEnd(masked, loc[1], false)])
			selected.WriteString(";\n")
		}
	}
	return selected.String()
}

func sbtExpressionEnd(masked string, start int, insideCall bool) int {
	depth := 0
	for i := start; i < len(masked); i++ {
		switch masked[i] {
		case '(', '{', '[':
			depth++
		case ')', '}', ']':
			if depth == 0 {
				return i
			}
			depth--
		case ',', ';', '\n':
			if depth == 0 && !(insideCall && masked[i] == '\n') {
				return i
			}
		}
	}
	return len(masked)
}
