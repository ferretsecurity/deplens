package analyze

import (
	"regexp"
	"strings"
)

// These are the Maven coordinates used to track the tool release. A plugin
// may install several artifacts from that release (for example JaCoCo).
var gradleTools = map[string]struct{ field, name string }{
	"composeOptions":   {"kotlinCompilerExtensionVersion", "androidx.compose.compiler:compiler"},
	"checkstyle":       {"toolVersion", "com.puppycrawl.tools:checkstyle"},
	"jacoco":           {"toolVersion", "org.jacoco:jacoco"},
	"jmh":              {"jmhVersion", "org.openjdk.jmh:jmh-core"},
	"spotbugs":         {"toolVersion", "com.github.spotbugs:spotbugs"},
	"pmd":              {"toolVersion", "net.sourceforge.pmd:pmd-java"},
	"googleJavaFormat": {"toolVersion", "com.google.googlejavaformat:google-java-format"},
	"lombok":           {"version", "org.projectlombok:lombok"},
}

func hasGradleToolSettings(text string) bool {
	return strings.Contains(text, "toolVersion") || strings.Contains(text, "kotlinCompilerExtensionVersion") || strings.Contains(text, "jmhVersion") || strings.Contains(text, "lombok")
}

func gradleToolBlock(parent, statement, raw string, kotlin bool) string {
	switch parent {
	case "project", "projects":
		switch statement {
		case "subprojects", "allprojects", "afterEvaluate":
			return "projects"
		case "android":
			return "android"
		case "ext":
			if parent == "project" && !kotlin {
				return "ext"
			}
		}
		if gradleToolCallback.MatchString(raw) || gradleProtoCondition.MatchString(statement) || statement == "else" {
			return "projects"
		}
		if _, ok := gradleTools[statement]; ok && statement != "composeOptions" {
			return statement
		}
	case "android":
		if statement == "composeOptions" {
			return statement
		}
	}
	return ""
}

var (
	gradleToolCallback   = regexp.MustCompile(`^pluginManager\.withPlugin\(\s*"[-\w.]+"\s*\)$`)
	gradleToolAssignment = regexp.MustCompile(`^(\w+)(\s*=\s*|\s+|\.set\(\s*)([^\s()]+(?:\.get\(\))?)\s*(\)?)$`)
	gradleToolVersion    = regexp.MustCompile(`^[0-9][\w.-]*\+?$`)
)

func gradleToolDependencies(text, code string, kotlin bool, inherited map[string]gradleExtra, load func() (gradleLibraryCatalog, error)) ([]DependencyReference, bool) {
	var deps []DependencyReference
	partial := false
	bindings := map[string]string{}
	var counts map[string]int
	indirect := gradleIndirectWrite.MatchString(code)
	for group, raw := range gradleScopedStatements(text, code, kotlin, gradleToolBlock) {
		if group == "project" || group == "ext" {
			if key, value, ok := gradleToolBinding(raw, group, kotlin); ok {
				bindings[key] = value
			}
			continue
		}
		tool, ok := gradleTools[group]
		if !ok {
			continue
		}
		m := gradleToolAssignment.FindStringSubmatch(raw)
		if m == nil || m[1] != tool.field || (m[4] == ")") != strings.HasPrefix(m[2], ".set(") || kotlin && strings.TrimSpace(m[2]) == "" {
			continue
		}
		arg := m[3]
		var value string
		switch {
		case len(arg) >= 2 && (arg[0] == '"' || !kotlin && arg[0] == '\'') && arg[0] == arg[len(arg)-1]:
			value = arg[1 : len(arg)-1]
		case strings.HasPrefix(arg, "libs.versions."):
			catalog, err := load()
			if err == nil {
				key := strings.TrimSuffix(strings.TrimPrefix(arg, "libs.versions."), ".get()")
				value, _ = catalog.file.Versions[key].(string)
			}
		case gradleProtoName.MatchString(arg):
			// Do not guess which value wins when an identifier is reused.
			if indirect {
				partial = true
				continue
			}
			if counts == nil {
				counts = map[string]int{}
				for _, id := range gradleIdentifier.FindAllString(code, -1) {
					counts[id]++
				}
			}
			if counts[arg] == 2 {
				value = bindings[arg]
			}
			if counts[arg] == 1 {
				value = inherited[arg].value
			}
		default:
			continue
		}
		if !gradleToolVersion.MatchString(value) {
			partial = true
			continue
		}
		deps = append(deps, DependencyReference{Raw: raw, Name: tool.name, VersionConstraint: normalizeGradleMavenConstraint(value), Scope: ScopeBuild, Relationship: RelationshipDirect, SourceGroup: group + "." + tool.field})
	}
	return deps, partial
}

func gradleToolBinding(raw, group string, kotlin bool) (string, string, bool) {
	m := gradleLiteralBinding.FindStringSubmatch(raw)
	if m == nil || kotlin && m[3][0] != '"' {
		return "", "", false
	}
	switch strings.TrimSpace(m[1]) {
	case "val":
		if !kotlin || group != "project" {
			return "", "", false
		}
	case "ext.", "def":
		if kotlin || group != "project" {
			return "", "", false
		}
	case "":
		if group != "ext" {
			return "", "", false
		}
	}
	return m[2], m[3][1 : len(m[3])-1], true
}
