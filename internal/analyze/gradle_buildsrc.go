package analyze

import (
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// Collect uses during the ordinary Gradle parse. Resolve them after the walk,
// when settings files and nested builds are known regardless of scan order.
type gradleBuildSrcUses map[string][]string

var (
	buildSrcImport   = regexp.MustCompile(`(?m)^[ \t]*import[ \t]+([\w.]+)[ \t]*;?[ \t]*\r?$`)
	buildSrcCall     = regexp.MustCompile(`(?m)^[ \t]*(\w+)(?:[ \t]*\([ \t]*|[ \t]+)([A-Za-z_]\w*(?:\.\w+)+)[ \t]*\)?[ \t]*,?[ \t]*(?:\{|;|\r?$)`)
	kotlinObject     = regexp.MustCompile(`^(?:public\s+|internal\s+)?object\s+([A-Za-z_]\w*)\s*\{$`)
	buildSrcProperty = regexp.MustCompile(`^(?:(?:private|public|internal|const)\s+)*val\s+([A-Za-z_]\w*)\b`)
	kotlinConstant   = regexp.MustCompile(`^(?:(private|public|internal)\s+)?const\s+val\s+([A-Za-z_]\w*)\s*=\s*"([^"\\\s]+)"\s*;?$`)
	kotlinModule     = regexp.MustCompile(`^([\w.-]+:[\w.-]+):([\w.+-]+|\$\w+|\$\{[\w.]+\})(@\w+)?$`)
	kotlinVersion    = regexp.MustCompile(`^[\w.+-]+$`)
)

func (uses gradleBuildSrcUses) record(file, code string, segments []gradleDependencySegment) {
	if len(segments) == 0 {
		return
	}
	imports := map[string]string{}
	for _, m := range buildSrcImport.FindAllStringSubmatch(code, -1) {
		name := lastIdentifier(m[1])
		if prev, ok := imports[name]; ok && prev != m[1] {
			imports[name] = ""
		} else {
			imports[name] = m[1]
		}
	}
	for _, segment := range segments {
		for _, m := range buildSrcCall.FindAllStringSubmatch(segment.code, -1) {
			if !gradleVersionConfiguration.MatchString(m[1]) && m[1] != "androidTestUtil" && !strings.HasSuffix(m[1], "ForTest") {
				continue
			}
			ref := m[2]
			first, tail, _ := strings.Cut(ref, ".")
			if full, ok := imports[first]; ok {
				if full == "" {
					continue
				}
				ref = full + "." + tail
			}
			uses[file] = append(uses[file], ref)
		}
	}
}

func (uses gradleBuildSrcUses) byProject(files map[string]struct{}, catalogs []string) map[string]map[string]bool {
	projects := map[string]map[string]bool{}
	for _, catalog := range catalogs {
		projects[buildSrcOwner(catalog)] = map[string]bool{}
	}
	for file, refs := range uses {
		for dir := path.Dir(file); ; dir = path.Dir(dir) {
			_, groovy := files[path.Join(dir, "settings.gradle")]
			_, kotlin := files[path.Join(dir, "settings.gradle.kts")]
			if projects[dir] != nil {
				for _, ref := range refs {
					projects[dir][ref] = true
				}
				break
			}
			if groovy || kotlin || dir == "." || path.Base(dir) == "buildSrc" {
				break
			}
		}
	}
	return projects
}

type gradleBuildSrcParser struct{ projects map[string]map[string]bool }

func newGradleBuildSrcParser(gradleBuildMatcherConfig) (sourceAnalyzer, error) {
	return gradleBuildSrcParser{}, nil
}

// An individual file has no consumer context.
func (gradleBuildSrcParser) Analyze(_ string, _ []byte) (sourceAnalyzerResult, error) {
	return sourceAnalyzerResult{}, nil
}

func buildSrcOwner(rel string) string {
	owner, _, _ := strings.Cut("/"+rel, "/buildSrc/src/main/")
	return path.Clean(strings.TrimPrefix(owner, "/"))
}

func (p gradleBuildSrcParser) AnalyzeInRoot(root, file string, content []byte) (sourceAnalyzerResult, error) {
	rel, err := filepath.Rel(root, file)
	if err != nil {
		return sourceAnalyzerResult{}, err
	}
	_, sub, ok := strings.Cut("/"+filepath.ToSlash(rel), "/buildSrc/src/main/")
	if !ok || !(strings.HasPrefix(sub, "java/") || strings.HasPrefix(sub, "kotlin/")) {
		return sourceAnalyzerResult{}, nil
	}
	used := p.projects[buildSrcOwner(filepath.ToSlash(rel))]
	if len(used) == 0 {
		return sourceAnalyzerResult{}, nil
	}
	deps := gradleBuildSrcConstants(file, string(content), used)
	if len(deps) == 0 {
		return sourceAnalyzerResult{}, nil
	}
	return semanticAnalyzerResult(deps, nil), nil
}

func gradleBuildSrcConstants(file, text string, used map[string]bool) []DependencyReference {
	clean, code, err := jvmBuildLexicalContent(file, text, "Kotlin")
	if err != nil {
		return nil
	}
	lines := strings.Split(clean, "\n")
	var stack, keys []string
	values := map[string]string{}
	pkg := ""
	for i, line := range strings.Split(code, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "package ") {
			pkg = strings.TrimSuffix(strings.TrimSpace(trimmed[8:]), ";") + "."
		}
		if m := kotlinObject.FindStringSubmatch(trimmed); m != nil {
			stack = append(stack, m[1])
			continue
		}
		if len(stack) > 0 && stack[len(stack)-1] != "" && strings.Contains(trimmed, "val") {
			if m := kotlinConstant.FindStringSubmatch(strings.TrimSpace(lines[i])); m != nil {
				key := strings.Join(stack, ".") + "." + m[2]
				if _, dup := values[key]; dup {
					values[key] = ""
					continue
				}
				values[key] = m[3]
				if m[1] != "private" && used[pkg+key] {
					keys = append(keys, key)
				}
			} else if prop := buildSrcProperty.FindStringSubmatch(trimmed); prop != nil {
				// An unsupported local value still shadows an outer constant.
				values[strings.Join(stack, ".")+"."+prop[1]] = ""
			}
		}
		for _, c := range line {
			switch c {
			case '{':
				stack = append(stack, "")
			case '}':
				if len(stack) == 0 {
					return nil
				}
				stack = stack[:len(stack)-1]
			}
		}
	}
	if len(stack) != 0 {
		return nil
	}
	var deps []DependencyReference
	for _, key := range keys {
		raw := values[key]
		m := kotlinModule.FindStringSubmatch(raw)
		if m == nil {
			continue
		}
		version := m[2]
		if strings.HasPrefix(version, "$") {
			token := strings.Trim(version, "${}")
			version = values[token]
			if !strings.Contains(token, ".") {
				for scope := key; strings.Contains(scope, "."); {
					scope = scope[:strings.LastIndexByte(scope, '.')]
					if v, ok := values[scope+"."+token]; ok {
						version = v
						break
					}
				}
			}
			if !kotlinVersion.MatchString(version) {
				version = ""
			}
		}
		dep := DependencyReference{Name: m[1], Raw: raw, VersionConstraint: normalizeGradleMavenConstraint(version), SourceGroup: "buildSrc", Relationship: RelationshipInconclusive, Attributes: map[string]string{"gradle_constant": pkg + key}}
		if m[3] != "" {
			dep.Attributes["extension"] = m[3][1:]
		}
		deps = append(deps, dep)
	}
	return deps
}
