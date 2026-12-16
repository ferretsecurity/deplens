package analyze

import (
	"regexp"
	"strings"
)

var gradleForceCall = regexp.MustCompile(`(?s)^(?:resolutionStrategy\.)?force(?:\s*\((.*)\)|\s+(.+))$`)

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
		if i < len(code) && code[i] == '\n' {
			line := strings.TrimSpace(text[start:i])
			if (strings.HasPrefix(line, "force") || strings.HasPrefix(line, "resolutionStrategy.force")) &&
				(strings.HasSuffix(line, ",") || strings.HasSuffix(line, "(") || strings.HasPrefix(strings.TrimSpace(text[i:]), ")")) {
				continue
			}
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
			if strings.HasPrefix(statement, "force(") || strings.HasPrefix(statement, "resolutionStrategy.force(") || statement == "force" || statement == "resolutionStrategy.force" {
				partial = true
			}
			continue
		}
		args := gradleCoordinateList(m[1]+m[2], kotlin)
		if len(args) == 0 || kotlin && m[1] == "" || gradleConflictingForces(args) {
			partial = true
			continue
		}
		for _, arg := range args {
			coordinate := arg[1 : len(arg)-1]
			parts := gradleModuleVersion.FindStringSubmatch(coordinate)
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
	}
	return deps, partial
}

// A single force call cannot establish one constraint for a module
// when it supplies conflicting versions of the same coordinate.
func gradleConflictingForces(args []string) bool {
	if len(args) < 2 {
		return false
	}
	versions := make(map[string]string, len(args))
	for _, arg := range args {
		coordinate := arg[1 : len(arg)-1]
		split := strings.LastIndexByte(coordinate, ':')
		if split < 0 {
			return true
		}
		name, version := coordinate[:split], coordinate[split+1:]
		if prev, ok := versions[name]; ok && prev != version {
			return true
		}
		versions[name] = version
	}
	return false
}
