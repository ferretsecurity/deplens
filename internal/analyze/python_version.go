package analyze

import (
	"regexp"
	"strings"
)

type pythonVersionParser struct{}

func newPythonVersionParser(struct{}) (sourceAnalyzer, error) { return pythonVersionParser{}, nil }

var pythonVersionSelector = regexp.MustCompile(`^(?:[23]\.\d+(?:\.\d+)?|3\.(?:1[3-9]|[2-9]\d)(?:\.\d+)?t)$`)

func (pythonVersionParser) Analyze(_ string, content []byte) (sourceAnalyzerResult, error) {
	var deps []DependencyReference
	var incomplete []string
	for line := range strings.SplitSeq(string(content), "\n") {
		selector := strings.TrimSpace(line)
		if selector == "" || strings.HasPrefix(selector, "#") {
			continue
		}
		if !pythonVersionSelector.MatchString(selector) {
			if len(incomplete) == 0 {
				incomplete = append(incomplete, "unsupported Python interpreter selector")
			}
			continue
		}
		deps = append(deps, DependencyReference{
			Name: "python", Raw: selector, PackageType: "generic", VersionConstraint: selector,
			SourceGroup: ".python-version", Scope: ScopeBuild, Relationship: RelationshipDirect,
		})
	}
	if len(deps) == 0 {
		return sourceAnalyzerResult{}, nil
	}
	return semanticAnalyzerResult(deps, incomplete), nil
}
