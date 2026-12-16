package analyze

import (
	"regexp"
	"strings"
)

var kotlinProperty = regexp.MustCompile(`^"([\w.-]+:[\w.-]+):\$\{(?:project\.ext\["([\w.-]+)"\]|property\("[\w.-]+"\))\}"$`)

// The inner quotes are part of the Kotlin expression. A property call can be
// user-defined, so only project.ext lookups supply a key for static resolution.
func kotlinPropertyCoordinate(argument string, platform bool) (gradleDeclaration, bool) {
	form := gradleDoubleQuotedDeclaration
	if platform {
		if !strings.HasSuffix(argument, ")") {
			return gradleDeclaration{}, false
		}
		argument = strings.TrimSpace(strings.TrimSuffix(argument, ")"))
		form = gradlePlatformDeclaration
	}
	match := kotlinProperty.FindStringSubmatch(argument)
	if match == nil {
		return gradleDeclaration{}, false
	}
	return gradleDeclaration{form: form, coordinate: argument[1 : len(argument)-1], staticName: match[1], versionKey: match[2]}, true
}

var kotlinExtraSet = regexp.MustCompile(`^set\(\s*"([\w.-]+)"\s*,\s*"([^"\\]*)"\s*\)$`)
var kotlinVersionLiteral = regexp.MustCompile(`^[\w.-]+$`)
var kotlinExtraMutation = regexp.MustCompile(`\b(?:set\s*\(|(?:ext|extra)\s*[.\[])`)
var kotlinProjectShadow = regexp.MustCompile(`\b(?:val|var)\s+project\b`)

// Only use a flat ext block immediately preceding dependencies. The masked
// code preserves brace offsets and excludes comments and quoted examples.
func kotlinExtraVersions(text, code string, open int) map[string]string {
	header, ok := strings.CutSuffix(strings.TrimRight(code[:open], " \t\r\n"), "dependencies")
	if !ok {
		return nil
	}
	before := strings.TrimRight(header, " \t\r\n")
	if !strings.HasSuffix(before, "}") {
		return nil
	}
	start := strings.LastIndexByte(before, '{')
	if start < 0 {
		return nil
	}
	line := strings.LastIndexAny(before[:start], "\n;{}") + 1
	if strings.TrimSpace(before[line:start]) != "ext" || gradleConditional.MatchString(strings.TrimSpace(text[:line])) {
		return nil
	}
	end, ok := executableDSLMatchingBrace(code, open+1)
	if !ok || kotlinExtraMutation.MatchString(code[open+1:end]) || kotlinProjectShadow.MatchString(code[:end]) {
		return nil
	}
	versions := map[string]string{}
	for entry := range strings.SplitSeq(text[start+1:len(before)-1], "\n") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		m := kotlinExtraSet.FindStringSubmatch(entry)
		if m == nil {
			return nil
		}
		if _, duplicate := versions[m[1]]; duplicate {
			return nil
		}
		versions[m[1]] = ""
		if kotlinVersionLiteral.MatchString(m[2]) {
			versions[m[1]] = m[2]
		}
	}
	return versions
}
