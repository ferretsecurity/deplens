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
	var scalarVersions, mapVersions map[string]string
	var mapEnd int
	var identifiers map[string]int
	declared := map[string]bool{}
	cursor, lineStart := 0, 0
	for _, loc := range gradleExtraMap.FindAllStringSubmatchIndex(code, -1) {
		for ; cursor < loc[0]; cursor++ {
			switch code[cursor] {
			case '{':
				isExt := gradleExtBlock.MatchString(strings.TrimSpace(code[lineStart:cursor]))
				if len(blocks) == 0 && isExt {
					if identifiers == nil {
						identifiers = map[string]int{}
						for _, word := range gradleIdentifier.FindAllString(code, -1) {
							identifiers[word]++
						}
					}
					scalarVersions = gradleScalarVersions(cleaned[cursor+1:], code[cursor+1:], identifiers)
				}
				blocks = append(blocks, isExt)
			case '}':
				if len(blocks) > 0 {
					blocks = blocks[:len(blocks)-1]
					if len(blocks) == 0 {
						scalarVersions = nil
					}
				}
			case '\n', ';':
				lineStart = cursor + 1
			}
		}
		group := code[loc[4]:loc[5]]
		if group != "versions" && !gradleDependencyMapName(group) {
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
			if group != "versions" {
				incomplete = append(incomplete, "unsupported Gradle dependency map ext."+group)
			}
			continue
		}
		if group == "versions" {
			mapVersions = nil
			if !appendMap && inExt && len(blocks) == 1 && strings.TrimSpace(cleaned[start:end]) == ":" {
				declared[group] = true
			} else if appendMap && declared[group] && len(blocks) == 0 && !explicit && !gradleConditional.MatchString(strings.TrimSpace(cleaned[:loc[0]])) && len(gradleVersionsWrite.FindAllStringIndex(code, 3)) == 2 {
				mapVersions = gradleLiteralVersions(cleaned[start:end])
				mapEnd = end + 1
			}
			continue
		}
		var versions map[string]string
		if inExt && len(blocks) == 1 {
			versions = scalarVersions
		} else if appendMap && len(blocks) == 0 && mapVersions != nil && mapEnd <= loc[0] && strings.TrimSpace(cleaned[mapEnd:loc[0]]) == "" {
			versions = mapVersions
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
				parts := gradleInterpolatedVersion.FindStringSubmatch(coordinate)
				if parts == nil {
					partial = true
					continue
				}
				key := strings.Trim(strings.TrimPrefix(coordinate, parts[1]+":$"), "{}")
				d := DependencyReference{Raw: coordinate, Name: parts[1], SourceGroup: "ext." + group, Relationship: RelationshipInconclusive, Attributes: map[string]string{"alias": alias}}
				if version := versions[key]; version != "" {
					d.VersionConstraint = normalizeGradleMavenConstraint(version)
				} else {
					partial = true
				}
				deps = append(deps, d)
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

var gradleIdentifier = regexp.MustCompile(`[a-zA-Z_]\w*`)
var gradleScalar = regexp.MustCompile(`^([a-zA-Z_]\w*)\s*=\s*(?:'([\w.-]+)'|"([\w.-]+)"|[0-9]+)$`)
var gradleVersionEntry = regexp.MustCompile(`^([a-zA-Z_]\w*)\s*:\s*(?:'([0-9][\w.-]*)'|"([0-9][\w.-]*)"),?$`)
var gradlePropertyChoice = regexp.MustCompile(`^([a-zA-Z_]\w*)\s*:\s*project\.hasProperty\('\w+'\)\s*\?\s*\w+\s*:\s*"[\w.-]+",?$`)
var gradleConditional = regexp.MustCompile(`(?:\)|\belse|\bdo)$`)
var gradleVersionsWrite = regexp.MustCompile(`\bversions\s*\+?=[^=]`)

// Only leading, unambiguous declarations in this ext block can supply a
// scalar. Interpolations are masked in code, so a second use of the name
// outside a string may be a reassignment or shadowing declaration.
func gradleScalarVersions(cleaned, code string, identifiers map[string]int) map[string]string {
	result := map[string]string{}
	for line := range strings.SplitSeq(cleaned, "\n") {
		syntax := strings.TrimSpace(code[:len(line)])
		code = code[len(line):]
		code = strings.TrimPrefix(code, "\n")
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		m := gradleScalar.FindStringSubmatch(line)
		if m == nil || syntax == "" {
			break
		}
		if value := m[2] + m[3]; identifiers[m[1]] == 1 && len(value) > 0 && value[0] >= '0' && value[0] <= '9' {
			result[m[1]] = value
		}
	}
	return result
}

// Accept a flat, literal versions map immediately before the catalog.
// A conditional property value leaves only its own key unresolved.
// Reject duplicate keys, spread operators and unrecognized structures.
func gradleLiteralVersions(body string) map[string]string {
	result := map[string]string{}
	for line := range strings.SplitSeq(body, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		m := gradleVersionEntry.FindStringSubmatch(line)
		var key, value string
		if m != nil {
			key, value = m[1], m[2]+m[3]
		} else if choice := gradlePropertyChoice.FindStringSubmatch(line); choice != nil {
			key = choice[1]
		} else {
			return nil
		}
		if _, exists := result["versions."+key]; exists {
			return nil
		}
		result["versions."+key] = value
	}
	return result
}
