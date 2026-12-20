package analyze

import (
	"regexp"
	"strings"
)

type puppetConfig struct{}
type puppetParser struct{}

func newPuppetParser(puppetConfig) (sourceAnalyzer, error) { return puppetParser{}, nil }

var puppetMod = regexp.MustCompile(`^mod\s+(?:'([\w-]+/[\w-]+)'|"([\w-]+/[\w-]+)")(?:\s*,\s*(?:'([0-9A-Za-z._+-]+)'|"([0-9A-Za-z._+-]+)"))?\s*(?:#.*)?$`)

func (puppetParser) Analyze(_ string, content []byte) (sourceAnalyzerResult, error) {
	var deps []DependencyReference
	var incomplete []string
	comment := false
	for line := range strings.SplitSeq(string(content), "\n") {
		if strings.HasPrefix(line, "=begin") {
			comment = true
		}
		if strings.HasPrefix(line, "=end") {
			comment = false
			continue
		}
		line = strings.TrimSpace(line)
		if comment || line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "forge ") {
			continue
		}
		m := puppetMod.FindStringSubmatch(line)
		if m == nil {
			if strings.HasPrefix(line, "mod ") || strings.HasPrefix(line, "mod(") || strings.HasPrefix(line, "mod\t") {
				incomplete = append(incomplete, "unsupported Puppet module declaration")
			}
			continue
		}
		name, version := m[1]+m[2], m[3]+m[4]
		raw := name
		if version != "" {
			raw += "@" + version
		}
		deps = append(deps, DependencyReference{Raw: raw, Name: name, VersionConstraint: version, SourceGroup: "mod", OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeRuntime})
	}
	return semanticAnalyzerResult(deps, incomplete), nil
}
