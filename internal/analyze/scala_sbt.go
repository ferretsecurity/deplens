package analyze

import (
	"cmp"
	"regexp"
	"strings"
)

type scalaSBTBuildMatcherConfig struct{}

type scalaSBTBuildParser struct{}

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

func (scalaSBTBuildParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	cleaned, err := stripExecutableDSLComments(path, string(content))
	if err != nil {
		return sourceAnalyzerResult{}, err
	}

	versions := make(map[string]string)
	counts := make(map[string]int)
	for _, match := range scalaSBTValDeclaration.FindAllStringSubmatch(cleaned, -1) {
		counts[match[1]]++
	}
	masked := scalaSBTString.ReplaceAllStringFunc(cleaned, func(value string) string { return strings.Repeat(" ", len(value)) })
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
	for _, match := range scalaSBTDependencyDeclaration.FindAllStringSubmatch(cleaned, -1) {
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
		if version == "" {
			dependency.Raw = match[1] + match[2] + match[3] + "@" + expression
			incomplete = append(incomplete, "libraryDependencies: cannot resolve version expression "+expression)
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
		VersionConstraint: normalizeMavenManifestConstraint(version),
		SourceGroup:       "libraryDependencies",
		OriginKind:        OriginRegistry,
		Relationship:      RelationshipDirect,
		Scope:             scope,
	}
}
