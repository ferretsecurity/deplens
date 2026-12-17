package analyze

import (
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

type gradlePropertyUse struct {
	key, name             string
	groupKey, artifactKey string
	canInherit            bool
	checkSettings         bool
}

type gradlePropertyUses map[string][]gradlePropertyUse

var (
	gradleProjectShadow   = regexp.MustCompile(`\bsetProperty\s*\(|\bproject\s*(?:=[^=]|->)|\b(?:def|var|final|String|Object|Map)\s+project\b`)
	gradleProjectDelegate = regexp.MustCompile(`(?m)^[ \t]*val[ \t]+(\w+)(?:[ \t]*:[ \t]*String)?[ \t]+by[ \t]+(project|properties)[ \t]*;?[ \t]*\r?$`)
	gradlePropertyLine    = regexp.MustCompile(`^([a-zA-Z_][\w.-]*)(?:(?:[ \t]*[=:][ \t]*|[ \t]+)(.*))?$`)
	gradlePropertyPart    = regexp.MustCompile(`^[a-zA-Z0-9_][\w.-]*$`)
	gradlePropertyVersion = regexp.MustCompile(`^[0-9][\w.+-]*$`)
)

// Interpolations are masked in code. Reject names also seen as identifiers
// outside strings, except for a single Kotlin project property delegate.
func (uses gradlePropertyUses) record(file, code string, candidates []gradlePropertyUse) {
	if len(candidates) == 0 {
		return
	}
	kotlin := path.Base(file) == "build.gradle.kts"
	if !kotlin && path.Base(file) != "build.gradle" {
		return
	}
	counts := map[string]int{}
	for _, word := range gradleIdentifier.FindAllString(code, -1) {
		counts[word]++
	}
	delegates := map[string]bool{}
	if kotlin {
		bindings := gradleProjectDelegate.FindAllStringSubmatch(code, -1)
		// Reject a local properties map or any other use that could mutate it.
		propertyReads := 0
		for _, m := range bindings {
			if m[2] == "properties" {
				propertyReads++
			}
		}
		for _, m := range bindings {
			delegates[m[1]] = m[2] == "project" || counts["properties"] == propertyReads
		}
	}
	canInherit := !gradleIndirectWrite.MatchString(code)
	for _, use := range candidates {
		switch use.key {
		case "version", "group", "name", "project", "description":
			continue
		}
		if (kotlin && delegates[use.key] && counts[use.key] == 1) || (!kotlin && counts[use.key] == 0) {
			use.canInherit = canInherit
			uses[file] = append(uses[file], use)
		}
	}
}

// A subproject can inherit a root property across other property files
// only when settings explicitly includes it and the key is unshadowed.
func (uses gradlePropertyUses) byProject(files map[string]struct{}, g *gradleInheritance) map[string][]gradlePropertyUse {
	projects := map[string][]gradlePropertyUse{}
	modules := map[string]map[string]bool{}
	for file, refs := range uses {
		var overrides []string
		for dir := path.Dir(file); ; dir = path.Dir(dir) {
			prop := path.Join(dir, "gradle.properties")
			_, present := files[prop]
			settings := path.Join(dir, "settings.gradle")
			_, groovy := files[settings]
			_, kotlin := files[settings+".kts"]
			if !groovy && !kotlin {
				if dir == "." || path.Base(dir) == "buildSrc" {
					break
				}
				if present {
					overrides = append(overrides, prop)
				}
				continue
			}
			if !present || groovy == kotlin {
				break
			}
			if kotlin {
				settings += ".kts"
			}
			if len(overrides) > 0 {
				included, ok := modules[settings]
				if !ok {
					included = gradleIncludedModules(g.script(settings))
					modules[settings] = included
				}
				rel, err := filepath.Rel(dir, path.Dir(file))
				if err != nil || !included[strings.ReplaceAll(filepath.ToSlash(rel), "/", ":")] {
					break
				}
				refs = g.unshadowedProperties(overrides, refs)
			}
			// A settings resolution rule may replace the default plugin marker.
			checked, remapped := false, false
			for _, ref := range refs {
				if ref.checkSettings {
					if !checked {
						_, code := g.script(settings)
						remapped = strings.Contains(code, "useModule") || strings.Contains(code, "useVersion")
						checked = true
					}
					if remapped {
						continue
					}
					ref.checkSettings = false
				}
				projects[prop] = append(projects[prop], ref)
			}
			break
		}
	}
	return projects
}

func (g *gradleInheritance) unshadowedProperties(overrides []string, refs []gradlePropertyUse) []gradlePropertyUse {
	keys := map[string]gradleExtra{}
	for _, ref := range refs {
		keys[ref.key] = gradleExtra{}
	}
	for _, prop := range overrides {
		g.excludeProperties(prop, keys)
	}
	var inherited []gradlePropertyUse
	for _, ref := range refs {
		if _, ok := keys[ref.key]; ok && ref.canInherit {
			inherited = append(inherited, ref)
		}
	}
	return inherited
}

type gradlePropertiesParser struct {
	projects map[string][]gradlePropertyUse
}

func newGradlePropertiesParser(gradleBuildMatcherConfig) (sourceAnalyzer, error) {
	return gradlePropertiesParser{}, nil
}

// Standalone files have no consumer evidence.
func (gradlePropertiesParser) Analyze(_ string, _ []byte) (sourceAnalyzerResult, error) {
	return sourceAnalyzerResult{}, nil
}

func (p gradlePropertiesParser) AnalyzeInRoot(root, file string, content []byte) (sourceAnalyzerResult, error) {
	rel, err := filepath.Rel(root, file)
	if err != nil {
		return sourceAnalyzerResult{}, err
	}
	uses := p.projects[filepath.ToSlash(rel)]
	if len(uses) == 0 {
		return sourceAnalyzerResult{}, nil
	}
	type property struct{ raw, value string }
	values := map[string]property{}
	continued := false
	for line := range strings.SplitSeq(string(content), "\n") {
		line = strings.TrimSuffix(line, "\r")
		line = strings.TrimLeft(line, " \t\f")
		if !continued && (strings.HasPrefix(line, "#") || strings.HasPrefix(line, "!")) {
			continue
		}
		skip := continued
		continued = (len(line)-len(strings.TrimRight(line, "\\")))%2 != 0
		if skip {
			continue
		}
		m := gradlePropertyLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		if _, dup := values[m[1]]; dup || continued {
			values[m[1]] = property{}
		} else {
			values[m[1]] = property{line, m[2]}
		}
	}
	seen := map[gradlePropertyUse]bool{}
	var deps []DependencyReference
	var messages []string
	for _, use := range uses {
		use.canInherit = false // Scope has been resolved. Deduplicate by coordinate and keys.
		if seen[use] {
			continue
		}
		seen[use] = true
		version := values[use.key]
		dep := DependencyReference{Name: use.name, Raw: version.raw, SourceGroup: use.key, Relationship: RelationshipInconclusive}
		if use.groupKey != "" {
			group, artifact := values[use.groupKey], values[use.artifactKey]
			if !gradlePropertyPart.MatchString(group.value) || !gradlePropertyPart.MatchString(artifact.value) {
				continue
			}
			dep.Name = group.value + ":" + artifact.value
			dep.Raw = group.raw + "\n" + artifact.raw
			if gradlePropertyVersion.MatchString(version.value) {
				dep.Raw += "\n" + version.raw
			}
		}
		if gradlePropertyVersion.MatchString(version.value) {
			dep.VersionConstraint = normalizeGradleMavenConstraint(version.value)
		} else if use.groupKey != "" {
			messages = append(messages, "unresolved Gradle platform version property "+use.key)
		} else {
			continue
		}
		deps = append(deps, dep)
	}
	if len(deps) == 0 {
		return sourceAnalyzerResult{}, nil
	}
	sortDependencyReferences(deps)
	return semanticAnalyzerResult(deps, messages), nil
}
