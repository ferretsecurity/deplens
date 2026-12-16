package analyze

import (
	"regexp"
	"strings"
)

var gradleExtraMap = regexp.MustCompile(`(?m)^[ \t]*((?:project\.)?ext\.)?([A-Za-z_]\w*)\s*(\+?=)\s*\[`)
var gradleExtraEntry = regexp.MustCompile(`^([\w.-]+|'[\w.-]+'|"[\w.-]+")\s*:\s*('[\w.-]+:[\w.-]+(?::[\w.+-]+)?'|"[\w.-]+:[\w.-]+(?::[\w.+-]+|:\$[\w.{}]+)?")\s*,?$`)
var gradleExtBlock = regexp.MustCompile(`^(?:project\.)?ext\s*$`)

func gradleDependencyMapName(group string) bool {
	switch strings.ToLower(group) {
	case "dependencies", "externaldependency", "externaldependencies", "dependencystrings", "deps", "libraries", "libs", "library":
		return true
	}
	return strings.HasSuffix(group, "Dependencies") || strings.HasSuffix(group, "Library")
}

// Extra properties can hold arbitrary data. Only treat dependency maps as
// catalogs, and never infer which subprojects consume their entries.
func gradleExtraCatalogs(cleaned, code string) ([]DependencyReference, []string) {
	var deps []DependencyReference
	var incomplete []string
	// code masks comments and strings while preserving offsets into cleaned.
	var blocks []bool
	declared := map[string]bool{}
	cursor, lineStart := 0, 0
	for _, loc := range gradleExtraMap.FindAllStringSubmatchIndex(code, -1) {
		for ; cursor < loc[0]; cursor++ {
			switch code[cursor] {
			case '{':
				blocks = append(blocks, gradleExtBlock.MatchString(strings.TrimSpace(code[lineStart:cursor])))
			case '}':
				if len(blocks) > 0 {
					blocks = blocks[:len(blocks)-1]
				}
			case '\n', ';':
				lineStart = cursor + 1
			}
		}
		group := code[loc[4]:loc[5]]
		if !gradleDependencyMapName(group) {
			continue
		}
		explicit := loc[2] >= 0
		inExt := len(blocks) > 0 && blocks[len(blocks)-1]
		appendMap := code[loc[6]:loc[7]] == "+="
		// A later top-level += can populate a map initialized in a top-level ext block.
		if !explicit && !inExt && !(len(blocks) == 0 && appendMap && declared[group]) {
			continue
		}
		start := loc[1]
		end := gradleMapEnd(code, start)
		if end < 0 {
			incomplete = append(incomplete, "unsupported Gradle dependency map ext."+group)
			continue
		}
		if !appendMap && ((explicit && len(blocks) == 0) || (inExt && len(blocks) == 1)) {
			declared[group] = true
		}
		partial := false
		depth, offset := 0, start
		for line := range strings.SplitSeq(cleaned[start:end], "\n") {
			syntax := code[offset : offset+len(line)]
			offset += len(line) + 1
			nested := depth > 0 || strings.Contains(syntax, "[")
			depth += strings.Count(syntax, "[") - strings.Count(syntax, "]")
			if nested {
				partial = true
				continue
			}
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
			if strings.Contains(coordinate, "$") {
				partial = true
				if parts := gradleInterpolatedVersion.FindStringSubmatch(coordinate); parts != nil {
					deps = append(deps, DependencyReference{Raw: coordinate, Name: parts[1], SourceGroup: "ext." + group, Relationship: RelationshipInconclusive, Attributes: map[string]string{"alias": alias}})
				}
				continue
			}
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

// The lexical pass already masked brackets inside strings and comments.
func gradleMapEnd(code string, start int) int {
	depth := 1
	for i := start; i < len(code); i++ {
		switch code[i] {
		case '[':
			depth++
		case ']':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}
