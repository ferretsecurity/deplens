package analyze

import (
	"regexp"
	"strings"
)

var (
	gradleOtherImport = regexp.MustCompile(`\bapply\s*(?:from\b|\()`)
	gradleCallerGuard = regexp.MustCompile(`^(?:project\.ext\.)?(\w+)(?:\s*==\s*'([0-9][\w.-]*)'|\.startsWith\('([0-9][\w.-]*)'\))$`)
	gradleConfigName  = regexp.MustCompile(`^[a-zA-Z_]\w*$`)
)

func gradleCallerBindings(text, code string) map[string]gradleExtra {
	if !strings.Contains(code, "ext") || gradleOtherImport.MatchString(code) || gradleIndirectWrite.MatchString(code) {
		return nil
	}
	bindings := map[string]gradleExtra{}
	gradleBoundVersions(text, code, false, nil, bindings, nil)
	return bindings
}

type gradleAppliedRead struct {
	gradlePropertyUse
	guard string
}

// Parse the shared script once. Only direct dependency declarations and
// simple version guards can consume an applying project's literal extras.
func gradleAppliedReads(text, code string) []gradleAppliedRead {
	var reads []gradleAppliedRead
	configs := map[string]bool{}
	writes := map[string]bool{}
	var stack []string
	conditional := false
	offset := 0
	for line := range strings.SplitSeq(code, "\n") {
		source := strings.TrimSpace(text[offset : offset+len(line)])
		offset += len(line) + 1
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if gradleIndirectWrite.MatchString(line) || gradleOtherImport.MatchString(line) {
			return reads
		}
		for _, m := range gradleScriptWrite.FindAllStringSubmatch(line, -1) {
			writes[m[1]] = true
			if m[1] == "ext" || m[1] == "extra" {
				return reads
			}
		}
		if !conditional && len(stack) == 1 && stack[0] == "configurations" && gradleConfigName.MatchString(line) {
			configs[line] = true
		}
		if !conditional && len(stack) > 0 && stack[0] == "dependencies" && len(stack) <= 2 {
			coord := strings.TrimSpace(strings.TrimSuffix(source, "{"))
			if m := gradleScriptCoordinate.FindStringSubmatch(coord); m != nil && (gradleVersionConfiguration.MatchString(m[1]) || configs[m[1]]) {
				key := m[3] + m[4]
				guard := ""
				if len(stack) == 2 {
					guard = stack[1]
				}
				if !gradleBindingContinues(text[offset-1:]) && !writes[key] && (len(stack) == 1 || validGradleGuard(guard, writes)) {
					reads = append(reads, gradleAppliedRead{gradlePropertyUse{key: key, name: m[2]}, guard})
				}
			}
		}
		skipBlock := conditional
		conditional = gradleControlLine.MatchString(line)
		for i, ch := range line {
			switch ch {
			case '{':
				header := strings.TrimSpace(line[:i])
				if strings.HasPrefix(header, "if (") && strings.HasSuffix(source, "{") {
					header = strings.TrimSpace(strings.TrimSuffix(source, "{"))
				}
				if skipBlock {
					header = ""
				}
				stack = append(stack, header)
			case '}':
				if len(stack) == 0 {
					return nil
				}
				stack = stack[:len(stack)-1]
			}
		}
	}
	if len(stack) != 0 {
		return nil
	}
	return reads
}

func validGradleGuard(guard string, writes map[string]bool) bool {
	if !strings.HasPrefix(guard, "if (") || !strings.HasSuffix(guard, ")") {
		return false
	}
	for term := range strings.SplitSeq(guard[4:len(guard)-1], "||") {
		m := gradleCallerGuard.FindStringSubmatch(strings.TrimSpace(term))
		if m == nil || writes[m[1]] {
			return false
		}
	}
	return true
}

func (c gradleScriptConsumer) matchesGuard(guard string) bool {
	if guard == "" {
		return true
	}
	for term := range strings.SplitSeq(guard[4:len(guard)-1], "||") {
		m := gradleCallerGuard.FindStringSubmatch(strings.TrimSpace(term))
		value := c.bindings[m[1]].value
		if value != "" && (value == m[2] || m[3] != "" && strings.HasPrefix(value, m[3])) {
			return true
		}
	}
	return false
}

// The property belongs to the caller. Different callers can apply the
// same script with distinct versions, so never merge them on the script.
func (c gradleScriptConsumer) resolveAppliedReads(source *DependencySourceResult, reads []gradleAppliedRead) {
	seen := map[gradlePropertyUse]bool{}
	start := len(source.Dependencies)
	for _, read := range reads {
		extra := c.bindings[read.key]
		if extra.value == "" || seen[read.gradlePropertyUse] || !c.matchesGuard(read.guard) {
			continue
		}
		seen[read.gradlePropertyUse] = true
		source.Dependencies = append(source.Dependencies, DependencyReference{
			Name: read.name, PackageType: "maven", SourceGroup: read.key, Raw: extra.raw,
			Relationship: RelationshipInconclusive, VersionConstraint: normalizeGradleMavenConstraint(extra.value),
		})
	}
	if len(source.Dependencies) > start {
		source.Analysis.Presence = PresencePresent
		applyDependencyVERS(source.Dependencies[start:])
		sortDependencyReferences(source.Dependencies)
	}
}
