package analyze

import (
	"regexp"
	"strings"
)

var gradleBOMCall = regexp.MustCompile(`^mavenBom` + gradleQuotedArg + `$`)

func gradleBOMBlock(parent, statement, _ string, _ bool) string {
	switch parent {
	case "project":
		switch statement {
		case "subprojects", "allprojects":
			return parent
		case "dependencyManagement":
			return statement
		}
	case "dependencyManagement":
		if statement == "imports" {
			return "dependencyManagement.imports"
		}
	}
	return ""
}

func gradleBOMImports(text, code string, kotlin bool) ([]DependencyReference, bool) {
	var deps []DependencyReference
	seen := map[string]struct{}{}
	partial := false
	for group, raw := range gradleScopedStatements(text, code, kotlin, gradleBOMBlock) {
		if group != "dependencyManagement.imports" {
			continue
		}
		m := gradleBOMCall.FindStringSubmatch(raw)
		if m == nil || kotlin && (m[1] == "" || m[1][0] != '"') {
			continue
		}
		arg := m[1] + m[2]
		coordinate := arg[1 : len(arg)-1]
		parts := gradleModuleVersion.FindStringSubmatch(coordinate)
		if parts == nil || arg[0] == '\'' && strings.Contains(coordinate, "$") {
			partial = true
			continue
		}
		dep := DependencyReference{Raw: coordinate, Name: parts[1], SourceGroup: group + ".mavenBom", Relationship: RelationshipDirect, Scope: ScopeBuild}
		if strings.HasPrefix(parts[2], "$") {
			partial = true
		} else {
			dep.VersionConstraint = normalizeGradleMavenConstraint(parts[2])
		}
		deps = appendUniqueDependency(deps, seen, coordinate, dep)
	}
	return deps, partial
}
