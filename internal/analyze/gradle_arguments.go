package analyze

import (
	"regexp"
	"strings"
)

var (
	gradleLocalCoordinate = regexp.MustCompile(`^(def|val)\s+([a-zA-Z_]\w*)\s*=\s*((?:platform\(\s*)?("[^"]+"|'[^']+')\s*\)?)\s*;?$`)
	gradleLocalUse        = regexp.MustCompile(`^(\w+)\s*(?:\(\s*(\w+)\s*\)|\s+(\w+))\s*;?$`)
	gradleAddArguments    = regexp.MustCompile(`^\s*("[\w.-]+"|'[\w.-]+'|\w+(?:\.name)?)\s*,\s*("[^"]+"|'[^']+')\s*$`)
	gradleExplicitAdd     = regexp.MustCompile(`^(?:project\.)?dependencies\.add\((.*)\)\s*;?$`)
)

// Resolve a literal only at a direct configuration call in the same or a
// nested scope. Any other use of the identifier could be a write or shadow.
func gradleLocalArguments(text, code string, kotlin bool) map[int]string {
	if !strings.Contains(code, "def ") && !strings.Contains(code, "val ") {
		return nil
	}
	active := map[string]string{}
	scopes := [][]string{nil}
	declared := map[string]bool{}
	uses := map[int]string{}
	counts := map[string]int{}
	for _, id := range gradleIdentifier.FindAllString(code, -1) {
		counts[id]++
	}
	resolved := map[int]string{}
	offset := 0
	for line := range strings.SplitSeq(code, "\n") {
		raw := text[offset : offset+len(line)]
		s := strings.TrimSpace(raw)
		if strings.TrimSpace(line) != "" && !gradleBindingContinues(text[offset+len(line):]) {
			if m := gradleLocalCoordinate.FindStringSubmatch(s); m != nil && (m[1] == "val") == kotlin && (!kotlin || m[4][0] == '"') &&
				strings.HasPrefix(m[3], "platform(") == strings.HasSuffix(strings.TrimSpace(m[3]), ")") && !strings.Contains(m[4], "$") && gradleModuleVersion.MatchString(m[4][1:len(m[4])-1]) {
				if !declared[m[2]] {
					active[m[2]] = m[3]
					scopes[len(scopes)-1] = append(scopes[len(scopes)-1], m[2])
					counts[m[2]]--
					declared[m[2]] = true
				}
			} else if m := gradleLocalUse.FindStringSubmatch(s); m != nil && (!kotlin || m[2] != "") {
				id := m[2] + m[3]
				if b, ok := active[id]; ok {
					pos := offset + strings.Index(raw, m[1])
					if gradleVersionConfiguration.MatchString(m[1]) {
						resolved[pos] = b
						uses[pos] = id
					}
					counts[id]--
				}
			}
		}
		for _, c := range line {
			switch c {
			case '{':
				scopes = append(scopes, nil)
			case '}':
				last := len(scopes) - 1
				if last > 0 {
					for _, id := range scopes[last] {
						delete(active, id)
					}
					scopes = scopes[:last]
				}
			}
		}
		offset += len(line) + 1
	}
	for pos, id := range uses {
		if counts[id] != 0 {
			delete(resolved, pos)
		}
	}
	return resolved
}

func gradleAddCoordinate(args string, kotlin bool) (string, string, bool) {
	m := gradleAddArguments.FindStringSubmatch(args)
	if m == nil || kotlin && (m[1][0] == '\'' || m[2][0] == '\'') || !gradleModuleVersion.MatchString(m[2][1:len(m[2])-1]) {
		return "", "", false
	}
	group := "add"
	if m[1][0] == '"' || m[1][0] == '\'' {
		group = m[1][1 : len(m[1])-1]
	}
	return group, m[2], true
}

// Only accept complete lists of quoted coordinates. A comma inside a string,
// a method call or a computed expression must not start another dependency.
func gradleCoordinateList(args string, kotlin bool) []string {
	var result []string
	for piece := range strings.SplitSeq(strings.TrimSuffix(strings.TrimSpace(args), ","), ",") {
		q := strings.TrimSpace(piece)
		if len(q) < 3 || q[0] != q[len(q)-1] || q[0] != '"' && (kotlin || q[0] != '\'') {
			return nil
		}
		coordinate := q[1 : len(q)-1]
		if !gradleModuleVersion.MatchString(coordinate) && !gradleCatalogModule.MatchString(coordinate) {
			return nil
		}
		result = append(result, q)
	}
	return result
}

func gradleNextQuoted(rest string) bool {
	rest = strings.TrimSpace(rest)
	return len(rest) > 0 && (rest[0] == '"' || rest[0] == '\'')
}
