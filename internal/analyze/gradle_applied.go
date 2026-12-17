package analyze

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

func gradleAuxiliaryScript(name string) bool {
	name = strings.TrimSuffix(name, ".kts")
	return strings.HasSuffix(name, ".gradle") && name != "build.gradle" && name != "settings.gradle"
}

type gradleScriptConsumer struct {
	imports  []string
	bindings map[string]gradleExtra
	reads    []gradlePropertyUse
	shadow   map[string]bool
}

const gradleScriptVariable = `(?:\$\{(\w+(?:\.\w+)?)\}|\$(\w+(?:\.\w+)?))`

var (
	gradleScriptImport      = regexp.MustCompile(`^apply\s+from:\s*(?:"([\w./-]+)"|'([\w./-]+)'|file\("([\w./-]+)"\)|file\('([\w./-]+)'\))\s*;?$`)
	gradleKotlinImport      = regexp.MustCompile(`^apply\(from\s*=\s*"([\w./-]+)"\)\s*;?$`)
	gradleScriptCoordinate  = regexp.MustCompile(`^(\w+)(?:\s+|\s*\(\s*)"([\w.-]+:[\w.-]+):` + gradleScriptVariable + `"\s*\)?\s*;?$`)
	gradleScriptPlugin      = regexp.MustCompile(`^id\s+["']([\w.-]+)["']\s+version\s+(?:"` + gradleScriptVariable + `"|(\w+\.\w+))(?:\s+apply false)?$`)
	gradleScriptWrite       = regexp.MustCompile(`\b(\w+)\s*(?:\[.*\]\s*|(?:\.\w+\s*)?)[+]?=(?:$|[^=])`)
	gradleExtraAlias        = regexp.MustCompile(`^def (\w+)\s*=\s*rootProject\.ext\.(\w+)\s*;?$`)
	gradleMemberWrite       = regexp.MustCompile(`^(\w+\.\w+)\s*=([^=]|$)`)
	gradleRootExtraDelegate = regexp.MustCompile(`^val (\w+): String by rootProject\.extra$`)
)

// Keep only reads in recognized dependency and plugin blocks. Resolve them
// after walking the tree so a child can precede its root build file.
func (g *gradleInheritance) recordScriptConsumer(file, text, code string) {
	base := filepath.Base(file)
	kotlin := strings.HasSuffix(base, ".kts")
	settings := strings.TrimSuffix(base, ".kts") == "settings.gradle"
	c := gradleScriptConsumer{shadow: map[string]bool{}}
	delegates := map[string]bool{}
	var stack []string
	conditional := false
	offset := 0
	for line := range strings.SplitSeq(code, "\n") {
		before := offset
		source := strings.TrimSpace(text[offset : offset+len(line)])
		offset += len(line) + 1
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if strings.Contains(line, "=") {
			alias := gradleExtraAlias.FindStringSubmatch(line)
			if kotlin || len(stack) != 0 || alias == nil || alias[1] != alias[2] {
				for _, m := range gradleScriptWrite.FindAllStringSubmatch(line, -1) {
					c.shadow[m[1]] = true
					if m[1] == "ext" || m[1] == "extra" {
						if key := gradleMemberWrite.FindStringSubmatch(line); key != nil {
							c.shadow[strings.TrimPrefix(key[1], m[1]+".")] = true
						}
					}
				}
			}
		}
		if !conditional {
			switch {
			case len(stack) == 0 || slices.Equal(stack, []string{"buildscript"}) || settings && slices.Equal(stack, []string{"pluginManagement"}):
				pattern := gradleScriptImport
				if kotlin {
					pattern = gradleKotlinImport
				}
				if m := pattern.FindStringSubmatch(source); m != nil {
					name := strings.Join(m[1:], "")
					target := filepath.Join(filepath.Dir(file), filepath.FromSlash(name))
					if !strings.HasPrefix(name, "/") && filepath.IsLocal(target) && gradleAuxiliaryScript(filepath.Base(target)) {
						c.imports = append(c.imports, target)
						if base == "build.gradle" && len(stack) == 0 && len(c.imports) == 1 && strings.HasSuffix(target, ".gradle") {
							c.bindings = gradleCallerBindings(text[:before], code[:before])
						}
					}
				}
				if kotlin && len(stack) == 0 {
					if m := gradleRootExtraDelegate.FindStringSubmatch(source); m != nil {
						delegates[m[1]] = true
					}
				}
			case !settings && kotlinDependencyBlock(stack):
				if m := gradleScriptCoordinate.FindStringSubmatch(source); m != nil && (gradleVersionConfiguration.MatchString(m[1]) || m[1] == "androidTestUtil") {
					key := m[3] + m[4]
					if !kotlin || delegates[key] {
						c.reads = append(c.reads, gradlePropertyUse{key: key, name: m[2]})
					}
				}
			case !kotlin && (slices.Equal(stack, []string{"plugins"}) || slices.Equal(stack, []string{"pluginManagement", "plugins"})):
				if m := gradleScriptPlugin.FindStringSubmatch(source); m != nil && validGradlePluginID.MatchString(m[1]) && !strings.Contains(code, "useModule") {
					c.reads = append(c.reads, gradlePropertyUse{key: m[2] + m[3] + m[4], name: m[1] + ":" + m[1] + ".gradle.plugin"})
				}
			}
		}
		conditional = gradleControlLine.MatchString(line)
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
	if len(stack) > 0 || len(c.imports)+len(c.reads) == 0 || strings.Contains(code, "setProperty(") {
		return
	}
	if g.scripts == nil {
		g.scripts = map[string]gradleScriptConsumer{}
	}
	g.scripts[file] = c
}

// Restrict imports to regular files selected by the scan. Resolve inherited
// versions only for modules included by the nearest settings file.
func (g *gradleInheritance) resolveScripts(files []string, sources []DependencySourceResult) {
	if len(files) == 0 || len(g.scripts) == 0 {
		return
	}
	selected := map[string]bool{}
	for _, f := range files {
		selected[filepath.FromSlash(f)] = true
	}
	reads := map[string][]gradleAppliedRead{}
	exports := map[string]map[string]gradleExtra{}
	for _, c := range g.scripts {
		for _, f := range c.imports {
			if _, known := exports[f]; known || !selected[f] {
				continue
			}
			text, code := g.script(f)
			if strings.HasSuffix(f, ".gradle") && strings.Contains(text, "$") {
				reads[f] = gradleAppliedReads(text, code)
			}
			vars, local := gradleScriptExports(f, text, code)
			exports[f] = vars
			for _, use := range local {
				g.linkScript(use, vars[use.key])
			}
		}
	}
	for i := range sources {
		source := &sources[i]
		file := filepath.FromSlash(source.Path)
		c := g.scripts[file]
		if len(c.bindings) == 0 || len(c.imports) != 1 || len(reads[c.imports[0]]) == 0 {
			continue
		}
		if info, err := g.root.Lstat(file); err == nil && info.Mode().IsRegular() {
			c.resolveAppliedReads(source, reads[c.imports[0]])
		}
	}
	modules := map[string]map[string]bool{}
	for file, c := range g.scripts {
		if len(c.reads) == 0 {
			continue
		}
		dir := filepath.Dir(file)
		imports := c.imports
		owner, err := gradleBuildOwner(g.root, dir)
		if err != nil {
			continue
		}
		if owner != dir && strings.HasPrefix(filepath.Base(file), "build.gradle") {
			if _, ok := modules[owner]; !ok {
				s := filepath.Join(owner, "settings.gradle")
				if g.exists(s) == g.exists(s+".kts") {
					continue
				}
				if !g.exists(s) {
					s += ".kts"
				}
				modules[owner] = gradleIncludedModules(g.script(s))
			}
			rel, err := filepath.Rel(owner, dir)
			if err == nil && modules[owner][strings.ReplaceAll(filepath.ToSlash(rel), "/", ":")] {
				build := filepath.Join(owner, "build.gradle")
				if g.exists(build) == g.exists(build+".kts") {
					continue
				}
				if !g.exists(build) {
					build += ".kts"
				}
				parent := g.scripts[build]
				imports = slices.Concat(imports, parent.imports)
				for k := range parent.shadow {
					c.shadow[k] = true
				}
			}
		}
		if len(imports) == 0 {
			continue
		}
		vars := map[string]gradleExtra{}
		for _, f := range imports {
			for key, v := range exports[f] {
				base, _, _ := strings.Cut(key, ".")
				if prior, ok := vars[key]; (ok && prior.script != f) || c.shadow[base] {
					v = gradleExtra{}
				}
				vars[key] = v
			}
		}
		for d := dir; ; d = filepath.Dir(d) {
			prop := filepath.Join(d, "gradle.properties")
			if g.exists(prop) {
				g.excludeProperties(prop, vars)
			}
			if d == owner || d == "." {
				break
			}
		}
		for _, use := range c.reads {
			g.linkScript(use, vars[use.key])
		}
	}
}

func (g *gradleInheritance) linkScript(use gradlePropertyUse, v gradleExtra) {
	if v.value == "" {
		return
	}
	if g.applied[v.script] == nil {
		g.applied[v.script] = map[gradlePropertyUse]gradleExtra{}
	}
	g.applied[v.script][use] = v
}

var (
	gradleScriptMap          = regexp.MustCompile(`^(ext\.)?(\w+(?:\.\w+)*)\s*=\s*\[(:\])?$`)
	gradleScriptMember       = regexp.MustCompile(`^(\w+\.\w+)\s*=\s*(?:"([0-9][\w.-]*)"|'([0-9][\w.-]*)')$`)
	gradleScriptExtra        = regexp.MustCompile(`^val (\w+) by extra\("([0-9][\w.-]*)"\)$`)
	gradleScriptCatalogEntry = regexp.MustCompile(`^(?:['"][\w.-]+['"]\s*:\s*)?"([\w.-]+:[\w.-]+):` + gradleScriptVariable + `(?::[\w.-]+)?",?$`)
)

// Read literal extras and flat maps. A duplicate assignment invalidates a
// key even when the second value is not a literal.
func gradleScriptExports(file, text, code string) (map[string]gradleExtra, []gradlePropertyUse) {
	vars := map[string]gradleExtra{}
	var local []gradlePropertyUse
	groups := map[string]bool{}
	blocked := map[string]bool{}
	add := func(key, val, raw string) {
		if _, ok := vars[key]; ok {
			blocked[key] = true
		}
		vars[key] = gradleExtra{key: key, value: val, raw: raw, script: file}
	}
	kotlin := strings.HasSuffix(file, ".kts")
	depth, offset := 0, 0
	ext, conditional := false, false
	group := ""
	for line := range strings.SplitSeq(code, "\n") {
		source := strings.TrimSpace(text[offset : offset+len(line)])
		offset += len(line) + 1
		line = strings.TrimSpace(line)
		if source == "" {
			continue
		}
		if group != "" {
			if strings.ContainsAny(line, "{}") || strings.HasPrefix(source, "*:") {
				return nil, nil
			}
			if line == "]" {
				group = ""
				continue
			}
			if m := gradleVersionEntry.FindStringSubmatch(source); m != nil && line != "" {
				add(group+"."+m[1], m[2]+m[3], source)
			} else if m := gradleScriptCatalogEntry.FindStringSubmatch(source); m != nil {
				root, _, _ := strings.Cut(group, ".")
				if gradleDependencyMapName(root) || filepath.Base(file) == "dependencies.gradle" {
					key := m[2] + m[3]
					if vars[key].value != "" {
						local = append(local, gradlePropertyUse{key: key, name: m[1]})
					}
				}
			} else if key, _, ok := strings.Cut(source, ":"); ok {
				blocked[group+"."+strings.TrimSpace(key)] = true
			}
			continue
		}
		if line == "" {
			continue
		}
		direct := depth == 0 || depth == 1 && ext
		switch {
		case kotlin && depth == 0 && !conditional && gradleScriptExtra.MatchString(source):
			m := gradleScriptExtra.FindStringSubmatch(source)
			add(m[1], m[2], source)
		case kotlin:
			for _, m := range gradleScriptWrite.FindAllStringSubmatch(line, -1) {
				blocked[m[1]] = true
			}
		case direct && !conditional && gradleScriptMap.MatchString(source):
			m := gradleScriptMap.FindStringSubmatch(source)
			prefix, _, member := strings.Cut(m[2], ".")
			if depth == 1 || m[1] != "" || member && groups[prefix] {
				if groups[m[2]] {
					blocked[m[2]] = true
				}
				groups[m[2]] = true
				if m[3] == "" {
					group = m[2]
				}
			}
		case depth == 1 && ext && !conditional && gradleScalar.MatchString(source):
			m := gradleScalar.FindStringSubmatch(source)
			if val := m[2] + m[3]; gradlePropertyVersion.MatchString(val) {
				add(m[1], val, source)
			} else {
				blocked[m[1]] = true
			}
		case depth == 0 && !conditional && gradleScriptMember.MatchString(source):
			m := gradleScriptMember.FindStringSubmatch(source)
			prefix, _, _ := strings.Cut(m[1], ".")
			if groups[prefix] {
				add(m[1], m[2]+m[3], source)
			}
		case gradleMemberWrite.MatchString(line):
			key := gradleMemberWrite.FindStringSubmatch(line)[1]
			blocked[strings.TrimPrefix(key, "ext.")] = true
		default:
			for _, m := range gradleScriptWrite.FindAllStringSubmatch(line, -1) {
				blocked[m[1]] = true
			}
		}
		if depth == 0 {
			ext = !conditional && (line == "ext {" || line == "project.ext {")
		}
		conditional = gradleControlLine.MatchString(line)
		depth += strings.Count(line, "{") - strings.Count(line, "}")
		if depth < 0 {
			return nil, nil
		}
	}
	if depth != 0 || group != "" {
		return nil, nil
	}
	for key := range vars {
		base, _, _ := strings.Cut(key, ".")
		if blocked[key] || blocked[base] {
			delete(vars, key)
		}
	}
	return vars, local
}
