package analyze

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

type pyRequirementsPinListConfig struct{}

type pyRequirementsPinListAnalyzer struct{}

// Restrict each physical line to one plain equality. The pip requirements
// parser validates the package name and PEP 440 version.
var pyRequirementsPlainPin = regexp.MustCompile(`^[A-Za-z0-9._-]+[ \t]*==[ \t]*[A-Za-z0-9.!+_-]+(?:[ \t]+#.*)?$`)

func newPyRequirementsPinListAnalyzer(pyRequirementsPinListConfig) (sourceAnalyzer, error) {
	return pyRequirementsPinListAnalyzer{}, nil
}

func (pyRequirementsPinListAnalyzer) Analyze(_ string, content []byte) (sourceAnalyzerResult, error) {
	decoded, err := decodePyRequirementsContent(content)
	if err != nil || !utf8.Valid(decoded) {
		return sourceAnalyzerResult{}, nil
	}

	var deps []DependencyReference
	for line := range strings.SplitSeq(strings.TrimPrefix(string(decoded), "\uFEFF"), "\n") {
		line = strings.TrimSuffix(line, "\r")
		// Reject NULs and extra line breaks, including inside comments.
		if strings.ContainsAny(line, "\x00\r\v\f\x1c\x1d\x1e\u0085\u2028\u2029") {
			return sourceAnalyzerResult{}, nil
		}
		line = strings.TrimRight(line, " \t")
		if line == "" || strings.HasPrefix(strings.TrimLeft(line, " \t"), "#") {
			continue
		}
		if strings.HasSuffix(line, `\`) || !pyRequirementsPlainPin.MatchString(line) {
			return sourceAnalyzerResult{}, nil
		}
		dep := parsePyRequirementsDependency(strings.Clone(line))
		if dep.OriginKind != OriginRegistry {
			return sourceAnalyzerResult{}, nil
		}
		deps = append(deps, dep)
	}
	if len(deps) == 0 {
		return sourceAnalyzerResult{}, nil
	}
	return sourceAnalyzerResult{
		Recognized:   true,
		Analysis:     completeAnalysis(deps),
		Dependencies: deps,
	}, nil
}
