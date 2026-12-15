package analyze

import (
	"regexp"
	"strings"
	"time"
)

type bicepParser struct{}

func newBicepParser(struct{}) (sourceAnalyzer, error) { return bicepParser{}, nil }

var bicepResource = regexp.MustCompile(`^[ \t]*resource[ \t]+([a-zA-Z_]\w*)[ \t]+'((?i:Microsoft|Radius)\.[\w.]+(?:/[\w.-]+)+)@(v1\.0|\d{4}-\d{2}-\d{2}(?:-preview)?)'[ \t]*(?:existing[ \t]*)?=\s*(?:\{|\[|if[ \t]*\()`)

func (bicepParser) Analyze(_ string, content []byte) (sourceAnalyzerResult, error) {
	var deps []DependencyReference
	var incomplete []string
	var end string
	for rest := strings.TrimPrefix(string(content), "\uFEFF"); len(rest) > 0; {
		line, next, _ := strings.Cut(rest, "\n")
		text := strings.TrimSpace(line)
		if end == "" && (strings.HasPrefix(text, "resource ") || strings.HasPrefix(text, "resource\t")) {
			match := bicepResource.FindStringSubmatch(rest)
			if match != nil && validBicepAPIVersion(match[2], match[3]) {
				deps = append(deps, DependencyReference{
					Name: match[2], Raw: match[2] + "@" + match[3], VersionConstraint: match[3],
					PackageType: "generic", SourceGroup: "resource." + match[1], Relationship: RelationshipDirect,
				})
			} else if len(incomplete) == 0 {
				incomplete = append(incomplete, "Bicep resource type or API version could not be statically extracted")
			}
		}
		end = bicepBlockEnd(text, end)
		rest = next
	}
	if len(deps) == 0 && len(incomplete) == 0 {
		return sourceAnalyzerResult{}, nil
	}
	sortDependencyReferences(deps)
	return semanticAnalyzerResult(deps, incomplete), nil
}

func validBicepAPIVersion(resourceType, version string) bool {
	if version == "v1.0" {
		provider, _, _ := strings.Cut(resourceType, "/")
		return strings.EqualFold(provider, "Microsoft.Graph")
	}
	_, err := time.Parse(time.DateOnly, strings.TrimSuffix(version, "-preview"))
	return err == nil
}

// Only block comments and triple-quoted strings continue onto another line.
// Ignore delimiters inside escaped single-line strings and line comments.
func bicepBlockEnd(text, end string) string {
	quoted := false
	for len(text) > 0 {
		switch {
		case end != "":
			_, rest, ok := strings.Cut(text, end)
			if !ok {
				return end
			}
			text, end = rest, ""
		case quoted && text[0] == '\\' && len(text) > 1:
			text = text[2:]
		case !quoted && strings.HasPrefix(text, "//"):
			return ""
		case !quoted && strings.HasPrefix(text, "/*"):
			text, end = text[2:], "*/"
		case !quoted && strings.HasPrefix(text, "'''"):
			text, end = text[3:], "'''"
		case text[0] == '\'':
			quoted = !quoted
			text = text[1:]
		default:
			text = text[1:]
		}
	}
	return end
}
