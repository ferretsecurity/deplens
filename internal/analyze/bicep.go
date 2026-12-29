package analyze

import (
	"regexp"
	"slices"
	"strings"
	"time"
)

type bicepConfig struct {
	ResourceAPIs bool `yaml:"resource-apis"`
}

type bicepParser struct{ resourceAPIs bool }

func newBicepParser(config bicepConfig) (sourceAnalyzer, error) {
	return bicepParser{resourceAPIs: config.ResourceAPIs}, nil
}

// A nested resource can use a relative type. Only a qualified provider
// and type identify an API without resolving the parent resource.
var bicepResource = regexp.MustCompile(`^[ \t]*resource[ \t]+([a-zA-Z_]\w*)[ \t]+'` +
	`([a-zA-Z]\w*(?:\.[a-zA-Z]\w*)+(?:/[a-zA-Z][\w.-]*)+)@` +
	`(\d{4}-\d{2}-\d{2}(?:-preview)?|v\d+\.\d+)'(?:[ \t]+existing)?[ \t]*=\s*(?:\{|\[|if[ \t]*\()`)

func (p bicepParser) Analyze(_ string, content []byte) (sourceAnalyzerResult, error) {
	var deps []DependencyReference

	var end string
	for rest := strings.TrimPrefix(string(content), "\uFEFF"); len(rest) > 0; {
		line, next, _ := strings.Cut(rest, "\n")
		text := strings.TrimSpace(line)
		if end == "" && (strings.HasPrefix(text, "resource ") || strings.HasPrefix(text, "resource\t")) {
			match := bicepResource.FindStringSubmatch(rest)
			if match != nil {
				symbol, kind, version := match[1], match[2], match[3]
				dated := validBicepAPIDate(version)
				if p.resourceAPIs && (dated || strings.HasPrefix(version, "v")) {
					deps = append(deps, DependencyReference{
						PackageType: "generic", Raw: kind + "@" + version,
						Name: kind, VersionConstraint: version,
						SourceGroup:  "resource." + symbol,
						Relationship: RelationshipDirect, Scope: ScopeBuild,
					})
				}
				if dated {
					deps = append(deps, bicepImages(rest, symbol, kind)...)
				}
			}
		}
		end = bicepBlockEnd(text, end)
		rest = next
	}
	if len(deps) == 0 {
		return sourceAnalyzerResult{}, nil
	}
	sortDependencyReferences(deps)
	return semanticAnalyzerResult(deps, nil), nil
}

func validBicepAPIDate(version string) bool {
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

var (
	bicepImageField     = regexp.MustCompile(`^image\s*:\s*'([^'\\$]+)'\s*(?://.*)?$`)
	bicepContainerField = regexp.MustCompile(`^(?:(\w+)\s*:\s*)?([\[{])\s*(?://.*)?$`)
)

// Follow multiline object and array literals only. Stop at an unbalanced
// delimiter rather than attaching a later resource's images to this one.
func bicepImages(rest, name, kind string) []DependencyReference {
	var paths []string
	switch strings.ToLower(kind) {
	case "microsoft.app/containerapps", "microsoft.web/containerapps":
		paths = []string{"properties.template.containers.*", "properties.template.initContainers.*"}
	case "microsoft.containerinstance/containergroups":
		paths = []string{"properties.containers.*.properties", "properties.initContainers.*.properties"}
	default:
		return nil
	}
	header, body, _ := strings.Cut(rest, "\n")
	if !strings.HasSuffix(strings.TrimSpace(header), "{") {
		return nil
	}
	stack := []string{""}
	closes := []string{"}"}
	var out []DependencyReference
	for line := range strings.SplitSeq(body, "\n") {
		text := strings.TrimSpace(line)
		if text == "" || strings.HasPrefix(text, "//") {
			continue
		}
		if strings.Contains(text, "/*") || strings.Contains(text, "'''") || strings.HasPrefix(text, "resource ") {
			return nil
		}
		if text == "}" || text == "]" {
			if text != closes[len(closes)-1] {
				return nil
			}
			closes = closes[:len(closes)-1]
			stack = stack[:len(stack)-1]
			if len(stack) == 0 {
				return out
			}
			continue
		}
		if field := bicepContainerField.FindStringSubmatch(text); field != nil {
			key := field[1]
			if key == "" {
				key = "*"
			}
			if (key == "*") != (closes[len(closes)-1] == "]") {
				return nil
			}
			close := "}"
			if field[2] == "[" {
				close = "]"
			}
			closes = append(closes, close)
			stack = append(stack, key)
			continue
		}
		if field := bicepImageField.FindStringSubmatch(text); field != nil {
			path := strings.Join(stack[1:], ".")
			if slices.Contains(paths, path) {
				if dep, ok := literalContainerImage(field[1], "resource."+name+"."+path+".image"); ok {
					out = append(out, dep)
				}
			}
			continue
		}
		if strings.Count(text, "{") != strings.Count(text, "}") || strings.Count(text, "[") != strings.Count(text, "]") {
			return nil
		}
	}
	return nil
}
