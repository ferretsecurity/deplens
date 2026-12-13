package analyze

import (
	"regexp"
	"strings"

	"github.com/git-pkgs/vers"
)

var (
	poetryConstraintClause = regexp.MustCompile(`^(?:(<>|!=|>=|<=|==|~=|[><=~^])[ \t]*)?([^\s,|]+)(?: *, *| +|$)`)
	poetryAnyVersion       = regexp.MustCompile(`(?i)^v?[x*](?:\.[x*])*$`)
	poetryVersionPrefix    = regexp.MustCompile(`^v?[0-9]+(?:\.[0-9]+){0,2}(?:\.\*)+$`)
)

// Poetry accepts a larger grammar than PEP 440 specifiers. Validate each
// clause before exposing it as a constraint, then pass only the common
// comparison syntax to the PyPI VERS converter.
func parsePoetryConstraint(raw string) (pypiConstraint string, valid bool) {
	convertible := !strings.Contains(raw, "|")
	var clauses []string
	for group := range strings.SplitSeq(strings.ReplaceAll(raw, "||", "|"), "|") {
		group = strings.TrimSpace(strings.TrimRight(strings.TrimSpace(group), ","))
		if group == "" {
			return "", false
		}
		for group != "" {
			clause := poetryConstraintClause.FindStringSubmatch(group)
			if clause == nil {
				return "", false
			}
			operator, version := clause[1], clause[2]
			if !validPoetryConstraintClause(operator, version) {
				return "", false
			}
			if strings.ContainsAny(operator, "^~") || operator == "<>" || !vers.ValidWithScheme(version, "pypi") {
				convertible = false
			}
			clauses = append(clauses, operator+version)
			group = group[len(clause[0]):]
		}
	}
	if !convertible {
		return "", true
	}
	return strings.Join(clauses, ","), true
}

func validPoetryConstraintClause(operator, version string) bool {
	if operator == "" && poetryAnyVersion.MatchString(version) {
		return true
	}
	if strings.HasSuffix(version, ".*") {
		if strings.ContainsAny(operator, "^~") {
			return false
		}
		return vers.ValidWithScheme(strings.TrimSuffix(version, ".*"), "pypi") ||
			((operator == "" || operator == "==" || operator == "!=") && poetryVersionPrefix.MatchString(version))
	}
	return vers.ValidWithScheme(version, "pypi") || (version == "dev" && !strings.ContainsAny(operator, "^~"))
}

func poetryDependencyVERS(constraint string) string {
	if strings.TrimSpace(constraint) == "*" {
		return "vers:pypi/*"
	}
	pypiConstraint, _ := parsePoetryConstraint(constraint)
	return dependencyVERS("pypi", pypiConstraint)
}
