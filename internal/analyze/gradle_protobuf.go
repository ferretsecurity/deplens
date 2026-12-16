package analyze

import (
	"regexp"
	"strings"
)

var (
	gradleProtoPlugin     = regexp.MustCompile(`^(?:id|create)\s*\(\s*"([\w.-]+)"\s*\)$`)
	gradleProtoName       = regexp.MustCompile(`^[a-zA-Z_]\w*$`)
	gradleProtoCondition  = regexp.MustCompile(`^(?:else\s+)?if\s*\(.*\)$`)
	gradleProtoAssignment = regexp.MustCompile(`^artifact\s*=\s*("[^"]+"|'[^']+')$`)
	gradleProtoModule     = regexp.MustCompile(`^([\w.-]+:[\w.-]+):([\w.+-]+|\$[a-zA-Z_]\w*|\$\{[a-zA-Z_]\w*\})(?::([\w.-]+))?(?:@([\w.-]+))?$`)
)

// Only protoc and named code generators supply tool artifacts. A branch
// preserves the current receiver, but an unrelated closure ends its scope.
func gradleProtoBlock(parent, statement, raw string, kotlin bool) string {
	if statement == "else" || gradleProtoCondition.MatchString(statement) {
		return parent
	}
	switch parent {
	case "project":
		switch statement {
		case "subprojects", "allprojects":
			return parent
		case "protobuf":
			return "protobuf"
		}
	case "protobuf":
		if statement == "protoc" || statement == "plugins" {
			return parent + "." + statement
		}
	case "protobuf.plugins":
		if !kotlin && gradleProtoName.MatchString(statement) {
			return parent + "." + statement
		}
		if m := gradleProtoPlugin.FindStringSubmatch(raw); m != nil {
			return parent + "." + m[1]
		}
	}
	return ""
}

func gradleProtobufArtifacts(text, code string, kotlin bool) ([]DependencyReference, bool) {
	var deps []DependencyReference
	stack := []string{"project"}
	seen := map[string]struct{}{}
	partial := false
	start := 0
	for i := 0; i < len(code); i++ {
		switch code[i] {
		case '{', '}', ';', '\n':
		default:
			continue
		}
		group := stack[len(stack)-1]
		statement := strings.TrimSpace(code[start:i])
		raw := strings.TrimSpace(text[start:i])
		start = i + 1
		if code[i] == '{' {
			stack = append(stack, gradleProtoBlock(group, statement, raw, kotlin))
			continue
		}
		if code[i] == '}' && len(stack) > 1 {
			stack = stack[:len(stack)-1]
		}
		if group != "protobuf.protoc" && !strings.HasPrefix(group, "protobuf.plugins.") {
			continue
		}
		m := gradleProtoAssignment.FindStringSubmatch(raw)
		if m == nil || !strings.HasPrefix(statement, "artifact") || kotlin && m[1][0] != '"' {
			continue
		}
		coordinate := m[1][1 : len(m[1])-1]
		parts := gradleProtoModule.FindStringSubmatch(coordinate)
		if parts == nil || m[1][0] == '\'' && strings.Contains(coordinate, "$") {
			partial = true
			continue
		}
		d := DependencyReference{Raw: coordinate, Name: parts[1], SourceGroup: group, Scope: ScopeBuild, Relationship: RelationshipDirect}
		if strings.HasPrefix(parts[2], "$") {
			partial = true
		} else {
			d.VersionConstraint = normalizeGradleMavenConstraint(parts[2])
		}
		if parts[3] != "" || parts[4] != "" {
			d.Attributes = map[string]string{}
			if parts[3] != "" {
				d.Attributes["classifier"] = parts[3]
			}
			if parts[4] != "" {
				d.Attributes["extension"] = parts[4]
			}
		}
		deps = appendUniqueDependency(deps, seen, group+"\x00"+coordinate, d)
	}
	return deps, partial
}
