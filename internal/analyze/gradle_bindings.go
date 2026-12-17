package analyze

import (
	"regexp"
	"strings"
)

var (
	gradleComposeRead          = regexp.MustCompile(`(?m)^[ \t]*kotlinCompilerExtensionVersion[ \t]+(\w+)[ \t]*\r?$`)
	gradleRootSelector         = regexp.MustCompile(`\brootProject\.`)
	gradleRootRead             = regexp.MustCompile(`(?m)[+=][ \t]*rootProject\.(\w+)[ \t]*(?:\)[ \t]*\{?|;?)[ \t]*\r?$`)
	gradleLiteralBinding       = regexp.MustCompile(`^(def\s+|val\s+|ext\.)?([a-zA-Z_]\w*)\s*=\s*("[0-9][\w.-]*"|'[0-9][\w.-]*')\s*;?$`)
	gradleIndirectWrite        = regexp.MustCompile(`\bsetProperty\s*\(|(?:^|[^.\w])(?:set|put)\s*\(|\b(?:ext|extra)\s*(?:\[|\.\s*(?:set|put)\s*\()`)
	gradleNamedExtraWrite      = regexp.MustCompile(`^(?:project\.)?ext\.set\(\s*["'](\w+)["']\s*,`)
	gradleAssignedDependencies = regexp.MustCompile(`^val\s+\w+\s*=\s*dependencies$`)
	gradleControlStart         = regexp.MustCompile(`\b(?:if|for|while)\s*\(`)
	gradleControlLine          = regexp.MustCompile(`(?:\b(?:if|for|while)\s*\([^{}]*\)|\belse|\bdo)$`)
)

// Index literal versions by the position of the consuming configuration.
// A script may use the same interpolation before its declaration or in a
// sibling block. Masked code keeps comments and strings out of scope tracking.
func gradleBoundVersions(text, code string, kotlin bool, inherited, exports map[string]gradleExtra, used map[int]gradleExtra) map[int]string {
	if exports == nil && ((!strings.Contains(text, "$") && !strings.Contains(code, "rootProject")) || (len(inherited) == 0 && !strings.Contains(code, "="))) {
		return nil
	}
	counts := map[string]int{}
	for _, id := range gradleIdentifier.FindAllString(code, -1) {
		counts[id]++
	}
	// A Compose compiler option reads its argument without rebinding it.
	if inherited != nil {
		for _, m := range gradleComposeRead.FindAllStringSubmatch(code, -1) {
			counts[m[1]]--
		}
	}
	rootReads := inherited != nil && counts["rootProject"] == len(gradleRootSelector.FindAllStringIndex(code, -1))
	if inherited != nil && counts["rootProject"] > 0 {
		for _, m := range gradleRootRead.FindAllStringSubmatch(code, -1) {
			counts[m[1]]--
			counts["rootProject"]--
		}
	}
	type scope struct {
		name   string
		values map[string]string
		extras map[string]string
	}
	stack := []scope{{name: "root", values: map[string]string{}}}
	versions := map[int]string{}
	indirect := false
	conditional := false
	parens := 0
	control := false
	offset := 0
	for line := range strings.SplitSeq(code, "\n") {
		source := strings.TrimSpace(text[offset : offset+len(line)])
		trimmed := strings.TrimSpace(line)
		if !kotlin && gradleIndirectWrite.MatchString(line) {
			indirect = true
			// A write to a different named extra does not shadow a root version.
			if inherited != nil {
				if m := gradleBracketWrite.FindStringSubmatch(source); m != nil {
					gradleCountBracketWrite(counts, m[1], line)
				} else if m := gradleNamedExtraWrite.FindStringSubmatch(source); m != nil && len(gradleIndirectWrite.FindAllStringIndex(line, 2)) == 1 {
					counts[m[1]]++
				} else {
					inherited = nil
				}
			}
		}

		current := &stack[len(stack)-1]
		if trimmed != "" && current.name != "" && !conditional {
			if m := gradleLiteralBinding.FindStringSubmatch(source); m != nil && counts[m[2]] == 1 && !gradleBindingContinues(text[offset+len(line):]) {
				kind, key, literal := strings.TrimSpace(m[1]), m[2], m[3]
				value := literal[1 : len(literal)-1]
				switch {
				case current.name == "ext" && kind == "" && !indirect:
					stack[len(stack)-2].values[key] = value
					if exports != nil {
						exports[key] = gradleExtra{key: key, value: value, raw: source}
					}
				case current.name != "ext" && ((!kotlin && kind == "def") || (kotlin && kind == "val" && literal[0] == '"')):
					current.values[key] = value
				case !kotlin && !indirect && kind == "ext." && current.name == "dependencies":
					if current.extras == nil {
						current.extras = make(map[string]string)
					}
					current.extras[key] = value
				case !kotlin && !indirect && kind == "ext." && (current.name == "root" || current.name == "buildscript"):
					current.values[key] = value
					// Groovy ext writes a project property even inside buildscript.
					// A local def above stays in its declaring block.
					if current.name == "buildscript" {
						stack[0].values[key] = value
					}
					if exports != nil {
						exports[key] = gradleExtra{key: key, value: value, raw: source}
					}
				}
			}
			if (current.name == "dependencies" || current.name == "constraints") && (strings.Contains(source, "$") || strings.Contains(line, "rootProject")) {
				if loc := gradleDeclarationHead.FindStringSubmatchIndex(line); loc != nil {
					arg, _, _ := gradleDeclarationArgument(text[offset:offset+len(line)], line, loc[3])
					decl := classifyGradleDeclaration(arg, kotlin)
					if decl.staticName != "" && decl.versionKey == "" {
						key := decl.rootKey
						var value string
						if key == "" {
							key = strings.Trim(strings.TrimPrefix(decl.coordinate, decl.staticName+":$"), "{}")
							value = current.values[key]
							if value == "" && !indirect {
								value = current.extras[key]
							}
							if value == "" && (!indirect || kotlin) {
								value = stack[len(stack)-2].values[key]
							}
						}
						allowRoot := decl.rootKey == "" || counts["rootProject"] == 0 && !gradleBindingContinues(text[offset+len(line):])
						if rootReads && strings.HasPrefix(key, "rootProject.") && !gradleBindingContinues(text[offset+len(line):]) {
							key = strings.TrimPrefix(strings.TrimPrefix(key, "rootProject."), "ext.")
						}
						if allowRoot && value == "" && len(stack) == 2 && counts[key] == 0 {
							value = inherited[key].value
							if value != "" && used != nil {
								used[offset+loc[2]] = inherited[key]
							}
						}
						if value != "" {
							versions[offset+loc[2]] = value
						}
					}
				}
			}
		}
		for i, ch := range line {
			switch ch {
			case '(':
				parens++
			case ')':
				parens--
			case '{':
				parent := stack[len(stack)-1].name
				child := scope{}
				header := strings.TrimSpace(line[:i])
				if header == "project.ext" {
					header = "ext"
				}
				if kotlin && gradleAssignedDependencies.MatchString(header) {
					header = "dependencies"
				}
				if !conditional {
					switch {
					case exports != nil && parent == "root" && header == "allprojects":
						child = scope{name: "projects", values: map[string]string{}}
					case parent == "projects" && header == "ext":
						child = scope{name: "ext", values: map[string]string{}}
					case parent == "dependencies" && header == "constraints":
						child = scope{name: header, values: map[string]string{}}
					case parent == "root" && header == "buildscript",
						(parent == "root" || parent == "buildscript") && (header == "dependencies" || (!kotlin && header == "ext")):
						child = scope{name: header, values: map[string]string{}}
					}
				}
				stack = append(stack, child)
			case '}':
				if len(stack) == 1 {
					clear(exports)
					return nil
				}
				stack = stack[:len(stack)-1]
			}
		}
		if trimmed != "" {
			conditional = gradleControlLine.MatchString(trimmed) || parens > 0 || (control && strings.HasSuffix(trimmed, ")"))
			control = parens > 0 && (control || gradleControlStart.MatchString(trimmed))
		}
		offset += len(line) + 1
	}
	if indirect || len(stack) != 1 || parens != 0 {
		clear(exports)
	}
	if len(stack) != 1 {
		return nil
	}
	return versions
}

// A following method chain or operator can change an apparent literal.
func gradleBindingContinues(rest string) bool {
	rest = strings.TrimSpace(rest)
	return rest != "" && strings.ContainsRune(".+*/?:-%", rune(rest[0]))
}
