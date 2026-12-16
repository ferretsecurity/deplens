package analyze

import (
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Cache only within a single directory scan.
type gradleInheritance struct {
	root     *os.Root
	projects map[string]gradleProjectExtras
}

type gradleProjectExtras struct {
	modules  map[string]bool
	versions map[string]string
}

var (
	gradleInclude    = regexp.MustCompile(`^include\b\s*\(?\s*((?:["']:?[\w.:-]+["']\s*,\s*)*["']:?[\w.:-]+["'])\s*\)?\s*;?$`)
	gradleApplyFile  = regexp.MustCompile(`^apply\s+from:\s*["']([\w.-]+\.gradle)["']\s*;?$`)
	gradleRemapWrite = regexp.MustCompile(`\bprojectDir\s*=`)
	gradleRemap      = regexp.MustCompile(`project\s*\(\s*["']:?([\w.:-]+)["']\s*\)\s*\.projectDir\s*=`)
)

func (g *gradleInheritance) exists(file string) bool {
	_, err := g.root.Lstat(file)
	return !os.IsNotExist(err)
}

func (g *gradleInheritance) script(file string) (string, string) {
	info, err := g.root.Lstat(file)
	if err != nil || !info.Mode().IsRegular() {
		return "", ""
	}
	data, err := g.root.ReadFile(file)
	if err != nil {
		return "", ""
	}
	text, code, err := jvmBuildLexicalContent(file, string(data), "Gradle build")
	if err != nil {
		return "", ""
	}
	return text, code
}

// Only the nearest settings file can include this consumer. An intervening
// build or property file could supply its own value.
func (g *gradleInheritance) versions(file string) map[string]string {
	dir := filepath.Dir(file)
	owner, err := gradleBuildOwner(g.root, dir)
	if err != nil || owner == dir {
		return nil
	}
	info, err := g.root.Lstat(file)
	if err != nil || !info.Mode().IsRegular() {
		return nil
	}
	var propertyFiles []string
	for d := dir; d != owner; d = filepath.Dir(d) {
		if g.exists(filepath.Join(d, "build.gradle.kts")) || (d != dir && g.exists(filepath.Join(d, "build.gradle"))) {
			return nil
		}
		if prop := filepath.Join(d, "gradle.properties"); g.exists(prop) {
			propertyFiles = append(propertyFiles, prop)
		}
	}
	project, ok := g.projects[owner]
	if !ok {
		project = g.load(owner)
		g.projects[owner] = project
	}
	rel, err := filepath.Rel(owner, dir)
	if err != nil || !project.modules[strings.ReplaceAll(filepath.ToSlash(rel), "/", ":")] {
		return nil
	}
	if len(propertyFiles) == 0 {
		return project.versions
	}
	versions := maps.Clone(project.versions)
	for _, file := range propertyFiles {
		g.excludeProperties(file, versions)
	}
	return versions
}

// Restrict include and apply to unconditional, single-line statements.
// The masked code preserves offsets but hides comments and quoted braces.
func gradleRootStatements(text, code string, pattern *regexp.Regexp) []string {
	var result []string
	depth, offset := 0, 0
	conditional, buildscript := false, false
	for line := range strings.SplitSeq(code, "\n") {
		trimmed := strings.TrimSpace(line)
		if depth == 0 && trimmed != "" {
			buildscript = pattern == gradleApplyFile && trimmed == "buildscript {" && !conditional
		}
		if (depth == 0 || depth == 1 && buildscript) && !conditional && trimmed != "" {
			if m := pattern.FindStringSubmatch(strings.TrimSpace(text[offset : offset+len(line)])); m != nil {
				result = append(result, m[1])
			}
		}
		depth += strings.Count(line, "{") - strings.Count(line, "}")
		if depth < 0 {
			return nil
		}
		if trimmed != "" {
			conditional = gradleControlLine.MatchString(trimmed)
		}
		offset += len(line) + 1
	}
	if depth != 0 {
		return nil
	}
	return result
}

func (g *gradleInheritance) load(dir string) gradleProjectExtras {
	settings := filepath.Join(dir, "settings.gradle")
	if g.exists(settings) == g.exists(settings+".kts") || g.exists(filepath.Join(dir, "build.gradle.kts")) {
		return gradleProjectExtras{}
	}
	if !g.exists(settings) {
		settings += ".kts"
	}
	text, code := g.script(settings)
	modules := map[string]bool{}
	for _, args := range gradleRootStatements(text, code, gradleInclude) {
		for arg := range strings.SplitSeq(args, ",") {
			modules[strings.TrimPrefix(strings.Trim(arg, " \t\"'"), ":")] = true
		}
	}
	if strings.Contains(code, "projectDir") {
		remaps := gradleRemap.FindAllStringSubmatch(text, -1)
		if len(remaps) != len(gradleRemapWrite.FindAllStringIndex(code, -1)) {
			return gradleProjectExtras{}
		}
		for _, m := range remaps {
			delete(modules, m[1])
		}
	}
	if len(modules) == 0 {
		return gradleProjectExtras{}
	}
	text, code = g.script(filepath.Join(dir, "build.gradle"))
	if code == "" {
		return gradleProjectExtras{}
	}
	versions := map[string]string{}
	counts := map[string]int{}
	// A second definition or other use as an identifier may change the value.
	collect := func(text, code string) {
		for _, id := range gradleIdentifier.FindAllString(code, -1) {
			counts[id]++
		}
		gradleBoundVersions(text, code, false, nil, versions)
	}
	if gradleIndirectWrite.MatchString(code) {
		return gradleProjectExtras{}
	}
	collect(text, code)
	for _, file := range gradleRootStatements(text, code, gradleApplyFile) {
		script, masked := g.script(filepath.Join(dir, file))
		if masked == "" || gradleIndirectWrite.MatchString(masked) {
			return gradleProjectExtras{}
		}
		collect(script, masked)
	}
	if file := filepath.Join(dir, "gradle.properties"); g.exists(file) {
		g.excludeProperties(file, versions)
	}
	for key := range versions {
		if counts[key] != 1 {
			delete(versions, key)
		}
	}
	return gradleProjectExtras{modules, versions}
}

// A property can shadow a root extra. Avoid interpreting Java property escapes.
func (g *gradleInheritance) excludeProperties(file string, versions map[string]string) {
	info, err := g.root.Lstat(file)
	if err != nil || !info.Mode().IsRegular() {
		clear(versions)
		return
	}
	data, err := g.root.ReadFile(file)
	if err != nil {
		clear(versions)
		return
	}
	for line := range strings.SplitSeq(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "!") {
			continue
		}
		key := line
		if end := strings.IndexAny(line, " \t:="); end >= 0 {
			key = line[:end]
		}
		if strings.Contains(key, "\\") || strings.HasSuffix(line, "\\") {
			clear(versions)
			return
		}
		delete(versions, key)
	}
}
