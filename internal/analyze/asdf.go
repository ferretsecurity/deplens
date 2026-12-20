package analyze

import "strings"

type asdfParser struct{}

func newAsdfParser(struct{}) (sourceAnalyzer, error) { return asdfParser{}, nil }

func (asdfParser) Analyze(_ string, content []byte) (sourceAnalyzerResult, error) {
	var deps []DependencyReference
	var notes []string
	for line := range strings.SplitSeq(string(content), "\n") {
		text, _, _ := strings.Cut(line, "#")
		fields := strings.Fields(text)
		if len(fields) < 2 || !literalToolToken.MatchString(fields[0]) {
			continue
		}
		for _, selector := range fields[1:] {
			if selector == "system" {
				continue
			}
			if !literalToolToken.MatchString(selector) {
				if len(notes) == 0 {
					notes = append(notes, "Some asdf selectors are not literal tool versions")
				}
				continue
			}
			deps = append(deps, DependencyReference{Raw: fields[0] + " " + selector, Name: fields[0], VersionConstraint: selector, PackageType: "generic", SourceGroup: "tool-versions", Scope: ScopeBuild, Relationship: RelationshipDirect})
		}
	}
	return semanticAnalyzerResult(deps, notes), nil
}
