package analyze

import (
	"regexp"
	"strings"
)

var gradleExtraMap = regexp.MustCompile(`(?m)^[ \t]*(?:project\.)?ext\.([A-Za-z_]\w*)\s*=\s*\[`)
var gradleExtraEntry = regexp.MustCompile(`^([\w.-]+|'[\w.-]+'|"[\w.-]+")\s*:\s*('[\w.-]+:[\w.-]+(?::[\w.+-]+)?'|"[\w.-]+:[\w.-]+(?::[\w.+-]+)?")\s*,?$`)

// Extra properties can hold arbitrary data. Only treat dependency maps as
// catalogs, and never infer which subprojects consume their entries.
func gradleExtraCatalogs(cleaned, code string) ([]DependencyReference, []string) {
	var deps []DependencyReference
	var incomplete []string
	for _, loc := range gradleExtraMap.FindAllStringSubmatchIndex(code, -1) {
		group := code[loc[2]:loc[3]]
		switch strings.ToLower(group) {
		case "dependencies", "externaldependency", "externaldependencies", "dependencystrings", "deps", "libraries":
		default:
			continue
		}
		start := loc[1]
		end := strings.IndexByte(code[start:], ']')
		if end < 0 || strings.Contains(code[start:start+end], "[") {
			incomplete = append(incomplete, "unsupported Gradle dependency map ext."+group)
			continue
		}
		partial := false
		for line := range strings.SplitSeq(cleaned[start:start+end], "\n") {
			line = strings.TrimSpace(line)
			if line == "" || line == ":" {
				continue
			}
			m := gradleExtraEntry.FindStringSubmatch(line)
			if m == nil {
				partial = true
				continue
			}
			alias := strings.Trim(m[1], `"'`)
			coordinate := strings.Trim(m[2], `"'`)
			dep, msg, err := (gradleVersionCatalogFile{}).reference("libraries", alias, coordinate)
			if err != nil || msg != "" {
				partial = true
				continue
			}
			dep.SourceGroup = "ext." + group
			deps = append(deps, dep)
		}
		if partial {
			incomplete = append(incomplete, "non-literal or unsupported entries in Gradle dependency map ext."+group)
		}
	}
	return deps, incomplete
}
