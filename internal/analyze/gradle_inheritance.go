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
	scripts  map[string]gradleScriptConsumer
	root     *os.Root
	projects map[string]gradleProjectExtras
	applied  map[string]map[gradlePropertyUse]gradleExtra
}

type gradleExtra struct {
	key, value, raw, script string
}

type gradleProjectExtras struct {
	modules  map[string]bool
	versions map[string]gradleExtra
}

var (
	gradleInclude             = regexp.MustCompile(`^include\b\s*\(?\s*((?:["']:?[\w.:-]+["']\s*,\s*)*["']:?[\w.:-]+["'])\s*\)?\s*;?$`)
	gradleApplyFile           = regexp.MustCompile(`^apply\s+from:\s*["']([\w.-]+\.gradle)["']\s*;?$`)
	gradleRootApply           = regexp.MustCompile(`^apply\s+from:\s*"\$(?:rootDir|\{rootDir\})/([\w.-]+\.gradle)"\s*;?$`)
	gradleBracketWrite        = regexp.MustCompile(`^ext\[["']([\w.-]+)["']\]\s*=\s*(?:\w+|"[\w.-]+"|'[\w.-]+')\s*;?$`)
	gradleRemapWrite          = regexp.MustCompile(`\bprojectDir\s*=`)
	gradleRemap               = regexp.MustCompile(`project\s*\(\s*["']:?([\w.:-]+)["']\s*\)\s*\.projectDir\s*=`)
	gradleDirectoryAssignment = regexp.MustCompile(`^(project\s*\(.*\.projectDir\s*=.*)$`)
	gradleModuleDir           = regexp.MustCompile(`^(?:file\(\s*|new\s+File\(\s*rootDir\s*,\s*)["']([\w.-]+(?:/[\w.-]+)*)["']\s*\)\s*;?$`)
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
func (g *gradleInheritance) versions(file string) map[string]gradleExtra {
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

// Restrict include and apply to unconditional statements. Allow an include
// list to continue after a comma.
// The masked code preserves offsets but hides comments and quoted braces.
func gradleRootStatements(text, code string, pattern *regexp.Regexp) []string {
	var result []string
	depth, offset, includeStart := 0, 0, -1
	conditional, buildscript := false, false
	for line := range strings.SplitSeq(code, "\n") {
		trimmed := strings.TrimSpace(line)
		if depth == 0 && trimmed != "" {
			buildscript = pattern == gradleApplyFile && trimmed == "buildscript {" && !conditional
		}
		if (depth == 0 || depth == 1 && buildscript) && !conditional && (trimmed != "" || includeStart >= 0) {
			start := offset
			if includeStart >= 0 {
				start = includeStart
				includeStart = -1
			}
			if pattern == gradleInclude && strings.HasSuffix(strings.TrimSpace(text[offset:offset+len(line)]), ",") && (start < offset || strings.HasPrefix(trimmed, "include")) {
				includeStart = start
			} else if m := pattern.FindStringSubmatch(strings.TrimSpace(text[start : offset+len(line)])); m != nil {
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
	modules := gradleIncludedModules(text, code)
	if len(modules) == 0 {
		return gradleProjectExtras{}
	}
	text, code = g.script(filepath.Join(dir, "build.gradle"))
	if code == "" {
		return gradleProjectExtras{}
	}
	versions := map[string]gradleExtra{}
	counts := map[string]int{}
	// A second definition or other use as an identifier may change the value.
	collect := func(file, text, code string) {
		local := map[string]gradleExtra{}
		gradleBoundVersions(text, code, false, nil, local, nil)
		for key, extra := range local {
			extra.script = filepath.Join(dir, file)
			versions[key] = extra
		}
		for _, id := range gradleIdentifier.FindAllString(code, -1) {
			counts[id]++
		}
	}
	if gradleIndirectWrite.MatchString(code) {
		return gradleProjectExtras{}
	}
	collect("build.gradle", text, code)
	files := gradleRootStatements(text, code, gradleApplyFile)
	for _, file := range append(files, gradleRootStatements(text, code, gradleRootApply)...) {
		script, masked := g.script(filepath.Join(dir, file))
		if masked == "" {
			return gradleProjectExtras{}
		}
		// A static bracket assignment can only override its named key.
		if gradleIndirectWrite.MatchString(masked) {
			offset := 0
			for line := range strings.SplitSeq(masked, "\n") {
				if gradleIndirectWrite.MatchString(line) {
					m := gradleBracketWrite.FindStringSubmatch(strings.TrimSpace(script[offset : offset+len(line)]))
					if m == nil {
						return gradleProjectExtras{}
					}
					gradleCountBracketWrite(counts, m[1], line)
				}
				offset += len(line) + 1
			}
		}
		collect(file, script, masked)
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
func (g *gradleInheritance) excludeProperties(file string, versions map[string]gradleExtra) {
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

// The masked assignment hides the quoted key but leaves the right-hand
// identifier visible. Count only the write when checking for overrides.
func gradleCountBracketWrite(counts map[string]int, key, line string) {
	if _, rhs, ok := strings.Cut(line, "="); ok {
		if id := gradleIdentifier.FindString(rhs); id != "" {
			counts[id]--
		}
	}
	counts[key]++
}

func gradleIncludedModules(text, code string) map[string]bool {
	modules := map[string]bool{}
	for _, args := range gradleRootStatements(text, code, gradleInclude) {
		for arg := range strings.SplitSeq(args, ",") {
			modules[strings.TrimPrefix(strings.Trim(arg, " \t\r\n\"'"), ":")] = true
		}
	}
	if !gradleRemapWrite.MatchString(code) {
		return modules
	}
	// Always remove the default directory on reassignment. Only trust a
	// single unconditional literal mapping for an explicitly included module.
	remaps := gradleRemap.FindAllStringSubmatch(text, -1)
	if len(remaps) != len(gradleRemapWrite.FindAllStringIndex(code, -1)) {
		return nil
	}
	writes := map[string]int{}
	for _, m := range remaps {
		writes[m[1]]++
	}
	destinations := map[string]string{}
	for _, line := range gradleRootStatements(text, code, gradleDirectoryAssignment) {
		name := gradleRemap.FindStringSubmatch(line)
		if name == nil || !modules[name[1]] || !strings.HasPrefix(line, name[0]) {
			continue
		}
		path := gradleModuleDir.FindStringSubmatch(strings.TrimSpace(line[len(name[0]):]))
		if path != nil && filepath.IsLocal(path[1]) && path[1] != "." &&
			filepath.ToSlash(filepath.Clean(path[1])) == path[1] {
			destinations[name[1]] = strings.ReplaceAll(path[1], "/", ":")
		}
	}
	for name := range writes {
		delete(modules, name)
	}
	for name, dir := range destinations {
		_, collision := modules[dir]
		modules[dir] = writes[name] == 1 && !collision
	}
	return modules
}
