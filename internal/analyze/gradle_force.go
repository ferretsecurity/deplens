package analyze

import (
	"regexp"
	"strings"
)

var gradleForceCall = regexp.MustCompile(`^(?:resolutionStrategy\.)?force` + gradleQuotedArg + `$`)
var gradleForceCoordinate = regexp.MustCompile(`^([\w.-]+:[\w.-]+):([\w.+-]+|\$[a-zA-Z_]\w*(?:\.\w+)*|\$\{[a-zA-Z_]\w*(?:\.\w+)*\}[\w.-]*)$`)

// A force rule constrains resolution without declaring that the module is used.
// Only a resolutionStrategy block supplies the receiver for a bare force call.
func gradleForcedVersions(text, code string, kotlin bool) ([]DependencyReference, bool) {
	var deps []DependencyReference
	seen := map[string]struct{}{}
	stack := []bool{false}
	partial := false
	start := 0
	for i := 0; i <= len(code); i++ {
		if i < len(code) && !strings.ContainsRune("{};\n", rune(code[i])) {
			continue
		}
		statement := strings.TrimSpace(code[start:i])
		raw := strings.TrimSpace(text[start:i])
		start = i + 1
		if i < len(code) && code[i] == '{' {
			stack = append(stack, statement == "resolutionStrategy")
			continue
		}
		scoped := stack[len(stack)-1]
		if i < len(code) && code[i] == '}' && len(stack) > 1 {
			stack = stack[:len(stack)-1]
		}
		if !strings.HasPrefix(statement, "resolutionStrategy.force") && !(scoped && strings.HasPrefix(statement, "force")) {
			continue
		}
		m := gradleForceCall.FindStringSubmatch(raw)
		if m == nil {
			if statement == "force" || statement == "resolutionStrategy.force" {
				partial = true
			}
			continue
		}
		arg := m[1] + m[2]
		if kotlin && (m[1] == "" || arg[0] != '"') {
			continue
		}
		coordinate := arg[1 : len(arg)-1]
		parts := gradleForceCoordinate.FindStringSubmatch(coordinate)
		if parts == nil || arg[0] == '\'' && strings.Contains(coordinate, "$") {
			partial = true
			continue
		}
		dep := DependencyReference{Raw: coordinate, Name: parts[1], SourceGroup: "resolutionStrategy.force", Relationship: RelationshipInconclusive}
		if strings.HasPrefix(parts[2], "$") {
			partial = true
		} else {
			dep.VersionConstraint = normalizeGradleMavenConstraint(parts[2])
		}
		deps = appendUniqueDependency(deps, seen, coordinate, dep)
	}
	return deps, partial
}
