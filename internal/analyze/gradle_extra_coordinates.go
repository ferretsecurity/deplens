package analyze

import (
	"regexp"
	"strings"
)

var (
	gradleShadow          = regexp.MustCompile(`^(?:def|String|final String)\s+(\w+)\s*=`)
	gradleEmptyMap        = regexp.MustCompile(`^def\s+(\w+)\s*=\s*\[:\]$`)
	gradlePropertyPair    = regexp.MustCompile(`^(\w+(?:\.\w+)?)\s*=\s*(.+)$`)
	gradleExtraCoordinate = regexp.MustCompile(`^([a-zA-Z_][\w.-]*):([\w.-]+):([0-9][\w.+-]*|\$\w+(?:\.\w+)?|\$\{\w+(?:\.\w+)?\})$`)
	gradleExtraVersion    = regexp.MustCompile(`^[0-9][\w.+-]*$`)
)

// Extra properties describe possible dependencies without establishing which
// project consumes them. Local maps qualify only after an explicit export.
func gradleExtraCoordinates(cleaned, code string) []DependencyReference {
	if !strings.Contains(code, "ext") || !strings.Contains(cleaned, ":") {
		return nil
	}
	type entry struct {
		owner, alias, raw, name, version, key string
		line                                  int
	}
	var entries []entry
	var blocks []string
	maps := map[string]int{}
	exportLine := 0
	linked := map[string]int{}
	versions := map[string]string{}
	writes := map[string]int{}
	prior := ""
	for i, line := range strings.Split(cleaned, "\n") {
		syntax := strings.TrimSpace(code[:len(line)])
		code = strings.TrimPrefix(code[len(line):], "\n")
		if syntax == "" {
			continue
		}
		top := len(blocks) == 0
		script := len(blocks) == 1 && blocks[0] == "buildscript"
		direct := (len(blocks) == 1 || len(blocks) == 2 && blocks[0] == "buildscript") && blocks[len(blocks)-1] == "ext"
		conditional := gradleConditional.MatchString(prior)
		prior = syntax
		if strings.ContainsAny(syntax, "{}") {
			for _, ch := range syntax {
				if ch == '{' {
					blocks = append(blocks, strings.TrimSpace(strings.TrimSuffix(syntax, "{")))
				}
				if ch == '}' && len(blocks) > 0 {
					blocks = blocks[:len(blocks)-1]
				}
			}
			continue
		}
		if !top && !direct && !script {
			continue
		}
		text := strings.TrimSpace(line)
		if top && strings.HasPrefix(syntax, "def ") {
			if m := gradleEmptyMap.FindStringSubmatch(text); m != nil && !conditional {
				maps[m[1]] = i + 1
				continue
			}
		}
		if m := gradleShadow.FindStringSubmatch(syntax); m != nil {
			writes[m[1]]++
			continue
		}
		m := gradlePropertyPair.FindStringSubmatch(text)
		if m == nil || !strings.HasPrefix(syntax, m[1]) {
			continue
		}
		lhs, rhs := m[1], m[2]
		owner, alias, dotted := strings.Cut(lhs, ".")
		if !dotted && !direct {
			delete(maps, lhs)
			writes[lhs]++
			continue
		}
		if direct && !dotted {
			owner, alias = "ext", lhs
		}
		if owner == "ext" {
			lhs = alias
		} else if !top || maps[owner] == 0 {
			continue
		}
		writes[lhs]++
		if conditional || gradleBindingContinues(code) {
			continue
		}
		if owner == "ext" && alias == "deps" {
			exportLine = 0
		}
		if top && maps[rhs] != 0 {
			if owner == "ext" && alias == "deps" && rhs == "deps" {
				exportLine = i + 1
			}
			if owner == "deps" && alias == rhs {
				linked[rhs] = i + 1
			}
			continue
		}
		if len(rhs) < 3 || (rhs[0] != '\'' && rhs[0] != '"') || rhs[len(rhs)-1] != rhs[0] {
			continue
		}
		raw := rhs[1 : len(rhs)-1]
		if gradleExtraVersion.MatchString(raw) {
			versions[lhs] = raw
			continue
		}
		coord := gradleExtraCoordinate.FindStringSubmatch(raw)
		if coord == nil || (!strings.Contains(coord[1], ".") && coord[1] != coord[2]) {
			continue
		}
		v := coord[3]
		key := ""
		if strings.HasPrefix(v, "$") {
			if rhs[0] != '"' {
				continue
			}
			key = strings.Trim(v[1:], "{}")
			v = versions[key]
			if v == "" {
				continue
			}
		}
		entries = append(entries, entry{owner, alias, raw, coord[1] + ":" + coord[2], v, key, i + 1})
	}
	var result []DependencyReference
	for _, e := range entries {
		if e.key != "" && writes[e.key] != 1 {
			continue
		}
		group, alias := "ext", e.alias
		if e.owner != "ext" {
			if maps["deps"] == 0 || exportLine <= e.line || maps[e.owner] == 0 || maps[e.owner] >= e.line || writes[e.owner+"."+e.alias] != 1 {
				continue
			}
			group = "ext.deps"
			if e.owner != "deps" {
				if linked[e.owner] <= e.line || linked[e.owner] >= exportLine || writes["deps."+e.owner] != 1 {
					continue
				}
				alias = e.owner + "." + alias
			}
		}
		result = append(result, DependencyReference{
			Raw: e.raw, Name: e.name, SourceGroup: group,
			VersionConstraint: normalizeGradleMavenConstraint(e.version),
			Attributes:        map[string]string{"alias": alias},
			Relationship:      RelationshipInconclusive,
		})
	}
	return result
}
