package analyze

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

var (
	gradleProviderBinding    = regexp.MustCompile(`^def\s+(\w+)\s*=\s*providers\.gradleProperty\("([\w.-]+)"\)\.get\(\)\s*;?$`)
	gradleSettingsBinding    = regexp.MustCompile(`^val\s+(\w+)\s*:\s*String\s+by\s+settings\s*;?$`)
	gradleSettingsPlugin     = regexp.MustCompile(`^id` + gradleQuotedArg + `\s+version\s+(\w+)\s*;?$`)
	gradlePropertyLookup     = regexp.MustCompile(`^(\w+)\s*\("([\w.-]+:[\w.-]+):\$\{properties\["([\w.-]+)"\]\}"\)\s*;?$`)
	gradlePlatformProperties = regexp.MustCompile(`^(?:implementation|api)\s+(?:enforcedPlatform|platform)\("\$\{(\w+)\}:\$\{(\w+)\}:\$\{(\w+)\}"\)\s*;?$`)
	gradleScopedRemap        = regexp.MustCompile(`if\s*\(\s*requested\.id\.id\s*==\s*"([\w.-]+)"\s*\)\s*\{\s*useModule\s*\(`)
)

// Only literal property reads in known Gradle blocks link to a property file.
// The masked code keeps braces in strings and commented declarations out.
func (uses gradlePropertyUses) recordExplicit(file, text, code string) {
	base := path.Base(file)
	settings := base == "settings.gradle" || base == "settings.gradle.kts"
	kotlin := strings.HasSuffix(base, ".kts")
	if settings {
		if !strings.Contains(code, "pluginManagement") {
			return
		}
	} else if (base != "build.gradle" && base != "build.gradle.kts") || !strings.Contains(text, "${") {
		return
	}

	counts := map[string]int{}
	for _, word := range gradleIdentifier.FindAllString(code, -1) {
		counts[word]++
	}
	remapped := map[string]bool{}
	if settings {
		if counts["pluginManagement"] != 1 || counts["useVersion"] != 0 {
			return
		}
		for _, m := range gradleScopedRemap.FindAllStringSubmatchIndex(text, -1) {
			if !strings.HasPrefix(code[m[0]:], "if") || !strings.Contains(code[m[0]:m[1]], "useModule") {
				return
			}
			remapped[text[m[2]:m[3]]] = true
		}
		if len(remapped) != counts["useModule"] {
			return
		}
	}
	bindings := map[string]string{}
	var refs []gradlePropertyUse
	var stack []string
	if !settings && !kotlin {
		for _, reserved := range []string{"name", "group", "version", "project", "description"} {
			counts[reserved]++
		}
	}
	conditional := false
	offset := 0
	for line := range strings.SplitSeq(code, "\n") {
		source := strings.TrimSpace(text[offset : offset+len(line)])
		offset += len(line) + 1
		if strings.TrimSpace(line) == "" {
			continue
		}
		if conditional {
			if strings.ContainsAny(line, "{}") {
				return
			}
			conditional = false
			continue
		}
		conditional = gradleControlLine.MatchString(strings.TrimSpace(line))
		switch {
		case settings && slices.Equal(stack, []string{"pluginManagement"}):
			if kotlin {
				if m := gradleSettingsBinding.FindStringSubmatch(source); m != nil {
					if bindings[m[1]] != "" {
						return
					}
					bindings[m[1]] = m[1]
					counts[m[1]]--
				}
			} else if m := gradleProviderBinding.FindStringSubmatch(source); m != nil {
				if bindings[m[1]] != "" {
					return
				}
				bindings[m[1]] = m[2]
				counts[m[1]]--
			}
		case settings && slices.Equal(stack, []string{"pluginManagement", "plugins"}):
			if m := gradleSettingsPlugin.FindStringSubmatch(source); m != nil {
				if kotlin && !strings.HasPrefix(m[1], `"`) {
					continue
				}
				id := strings.Trim(m[1]+m[2], "\"'")
				if key := bindings[m[3]]; key != "" && validGradlePluginID.MatchString(id) && !remapped[id] {
					counts[m[3]]--
					refs = append(refs, gradlePropertyUse{key: key, name: id + ":" + id + ".gradle.plugin"})
				}
			}
		case !settings && kotlin && (slices.Equal(stack, []string{"buildscript", "dependencies"}) || slices.Equal(stack, []string{"dependencies"})):
			if m := gradlePropertyLookup.FindStringSubmatch(source); m != nil && gradleVersionConfiguration.MatchString(m[1]) && counts["properties"] == 0 {
				refs = append(refs, gradlePropertyUse{key: m[3], name: m[2]})
			}
		case !settings && !kotlin && (slices.Equal(stack, []string{"dependencies"}) || slices.Equal(stack, []string{"subprojects", "dependencies"}) || slices.Equal(stack, []string{"dependencies", "constraints"})):
			if m := gradlePlatformProperties.FindStringSubmatch(source); m != nil && counts[m[1]] == 0 && counts[m[2]] == 0 && counts[m[3]] == 0 {
				refs = append(refs, gradlePropertyUse{groupKey: m[1], artifactKey: m[2], key: m[3]})
			}
		}
		for i, ch := range line {
			switch ch {
			case '{':
				stack = append(stack, strings.TrimSpace(line[:i]))
			case '}':
				if len(stack) == 0 {
					return
				}
				stack = stack[:len(stack)-1]
			}
		}
	}
	if len(stack) != 0 {
		return
	}
	for name := range bindings {
		if counts[name] != 0 {
			return
		}
	}
	if len(refs) > 0 {
		uses[file] = append(uses[file], refs...)
	}
}
