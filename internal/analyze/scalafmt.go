package analyze

import (
	"regexp"
	"strings"
)

type scalafmtParser struct{}

func newScalafmtParser(struct{}) (sourceAnalyzer, error) { return scalafmtParser{}, nil }

var scalafmtKey = regexp.MustCompile(`^(?:version|"version")\s*[:=]\s*`)
var scalafmtVersion = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)

func (scalafmtParser) Analyze(_ string, content []byte) (sourceAnalyzerResult, error) {
	var stack []byte
	var version string
	for line := range strings.SplitSeq(string(content), "\n") {
		top := len(stack) == 0
		// Track HOCON containers, ignoring comments and quoted delimiters.
		for i := 0; i < len(line); i++ {
			switch line[i] {
			case '#', '/':
				if line[i] == '#' || strings.HasPrefix(line[i:], "//") {
					line = line[:i]
				}
			case '"':
				if strings.HasPrefix(line[i:], `"""`) {
					return sourceAnalyzerResult{}, nil
				}
				i++
				for i < len(line) && line[i] != '"' {
					if line[i] == '\\' {
						i++
					}
					i++
				}
				if i >= len(line) {
					return sourceAnalyzerResult{}, nil
				}
			case '{':
				stack = append(stack, '}')
			case '[':
				stack = append(stack, ']')
			case '}', ']':
				if len(stack) == 0 || stack[len(stack)-1] != line[i] {
					return sourceAnalyzerResult{}, nil
				}
				stack = stack[:len(stack)-1]
			}
		}
		if !top {
			continue
		}
		line = strings.TrimSpace(line)
		key := scalafmtKey.FindString(line)
		if key == "" {
			continue
		}
		value := strings.TrimSpace(strings.TrimSuffix(line[len(key):], ","))
		if len(value) >= 2 && value[0] == '"' && value[len(value)-1] == '"' {
			value = value[1 : len(value)-1]
		}
		if version != "" || !scalafmtVersion.MatchString(value) {
			return sourceAnalyzerResult{}, nil
		}
		version = value
	}
	if version == "" || len(stack) != 0 {
		return sourceAnalyzerResult{}, nil
	}
	dep := DependencyReference{Name: "scalameta/scalafmt", PackageType: "github", Raw: version, VersionConstraint: version, SourceGroup: "version", Scope: ScopeBuild, Relationship: RelationshipDirect}
	return semanticAnalyzerResult([]DependencyReference{dep}, nil), nil
}
