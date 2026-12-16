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
}

type gradlePropertyUses map[string][]gradlePropertyUse

var (
	gradleProjectDelegate = regexp.MustCompile(`(?m)^[ \t]*val[ \t]+(\w+)(?:[ \t]*:[ \t]*String)?[ \t]+by[ \t]+project[ \t]*;?[ \t]*\r?$`)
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
		for _, m := range gradleProjectDelegate.FindAllStringSubmatch(code, -1) {
			delegates[m[1]] = true
		}
	}
	for _, use := range candidates {
		switch use.key {
		case "version", "group", "name", "project", "description":
			continue
		}
		if (kotlin && delegates[use.key] && counts[use.key] == 1) || (!kotlin && counts[use.key] == 0) {
			uses[file] = append(uses[file], use)
		}
	}
}

// Only root properties from the nearest settings-defined build are eligible.
// An intervening property file or buildSrc boundary prevents inheritance.
func (uses gradlePropertyUses) byProject(files map[string]struct{}) map[string][]gradlePropertyUse {
	projects := map[string][]gradlePropertyUse{}
	for file, refs := range uses {
		for dir := path.Dir(file); ; dir = path.Dir(dir) {
			prop := path.Join(dir, "gradle.properties")
			_, present := files[prop]
			_, groovy := files[path.Join(dir, "settings.gradle")]
			_, kotlin := files[path.Join(dir, "settings.gradle.kts")]
			if present && groovy != kotlin {
				projects[prop] = append(projects[prop], refs...)
			}
			if present || groovy || kotlin || dir == "." || path.Base(dir) == "buildSrc" {
				break
			}
		}
	}
	return projects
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
