package analyze

import (
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Collect uses during the ordinary Gradle parse. Resolve them after the walk,
// when settings files and nested builds are known regardless of scan order.
type buildSrcUse struct{ key, module string }
type gradleBuildSrcUses map[string][]buildSrcUse

var (
	buildSrcInterpolation = regexp.MustCompile(`(?m)^[ \t]*(\w+)(?:[ \t]*\([ \t]*|[ \t]+)(?:platform\()?"([\w.-]+:[\w.-]+):\$\{(\w+(?:\.\w+)+)\}"[ \t]*\){0,2}[ \t]*;?[ \t]*\r?$`)
	buildSrcShadow        = regexp.MustCompile(`(?m)^[ \t]*(?:val|var|def|object|class)\s+(\w+)\b`)
	kotlinAlias           = regexp.MustCompile(`^(?:public\s+|internal\s+)?const\s+val\s+(\w+)\s*=\s*(\w+(?:\.\w+)+)\s*;?$`)
	buildSrcImport        = regexp.MustCompile(`(?m)^[ \t]*import[ \t]+([\w.]+)[ \t]*;?[ \t]*\r?$`)
	buildSrcCall          = regexp.MustCompile(`(?m)^[ \t]*(\w+)(?:[ \t]*\([ \t]*|[ \t]+)([A-Za-z_]\w*(?:\.\w+)+)[ \t]*\)?[ \t]*,?[ \t]*(?:\{|;|\r?$)`)
	kotlinObject          = regexp.MustCompile(`^(?:public\s+|internal\s+)?object\s+([A-Za-z_]\w*)\s*\{$`)
	buildSrcProperty      = regexp.MustCompile(`^(?:(?:private|public|internal|const)\s+)*val\s+([A-Za-z_]\w*)\b`)
	kotlinConstant        = regexp.MustCompile(`^(?:(private|public|internal)\s+)?const\s+val\s+([A-Za-z_]\w*)\s*=\s*"([^"\\\s]+)"\s*;?$`)
	kotlinModule          = regexp.MustCompile(`^([\w.-]+:[\w.-]+):([\w.+-]+|\$\w+|\$\{[\w.]+\})(@\w+)?$`)
	kotlinVersion         = regexp.MustCompile(`^[\w.+-]+$`)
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
	for _, m := range buildSrcShadow.FindAllStringSubmatch(code, -1) {
		imports[m[1]] = ""
	}
	record := func(config, ref, module string) {
		if !gradleVersionConfiguration.MatchString(config) && config != "androidTestUtil" && !strings.HasSuffix(config, "ForTest") {
			return
		}
		first, tail, _ := strings.Cut(ref, ".")
		if full, ok := imports[first]; ok {
			if full == "" {
				return
			}
			ref = full + "." + tail
		}
		uses[file] = append(uses[file], buildSrcUse{ref, module})
	}
	for _, segment := range segments {
		for _, m := range buildSrcCall.FindAllStringSubmatch(segment.code, -1) {
			record(m[1], m[2], "")
		}
		if strings.Contains(segment.text, "${") {
			for _, loc := range buildSrcInterpolation.FindAllStringSubmatchIndex(segment.text, -1) {
				if segment.code[loc[2]:loc[3]] != segment.text[loc[2]:loc[3]] {
					continue
				}
				record(segment.text[loc[2]:loc[3]], segment.text[loc[6]:loc[7]], segment.text[loc[4]:loc[5]])
			}
		}
	}
}

func (uses gradleBuildSrcUses) byProject(files map[string]struct{}, catalogs []string) map[string]map[buildSrcUse]bool {
	projects := map[string]map[buildSrcUse]bool{}
	for _, catalog := range catalogs {
		projects[buildSrcOwner(catalog)] = map[buildSrcUse]bool{}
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

type gradleBuildSrcParser struct {
	deps map[string][]DependencyReference
}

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
	deps := p.deps[filepath.ToSlash(rel)]
	if len(deps) == 0 {
		return sourceAnalyzerResult{}, nil
	}
	return semanticAnalyzerResult(deps, nil), nil
}

type kotlinValue struct {
	file, value, alias string
	private            bool
}
type kotlinCatalog map[string]kotlinValue

func (uses gradleBuildSrcUses) resolve(root *os.Root, files map[string]struct{}, catalogs []string) gradleBuildSrcParser {
	projects := uses.byProject(files, catalogs)
	indexes := map[string]kotlinCatalog{}
	for _, rel := range catalogs {
		owner := buildSrcOwner(rel)
		if len(projects[owner]) == 0 {
			continue
		}
		_, sub, _ := strings.Cut("/"+rel, "/buildSrc/src/main/")
		if !strings.HasPrefix(sub, "java/") && !strings.HasPrefix(sub, "kotlin/") {
			continue
		}
		text, err := readRegularFile(root, filepath.FromSlash(rel))
		if err != nil {
			continue
		}
		if indexes[owner] == nil {
			indexes[owner] = kotlinCatalog{}
		}
		for key, v := range parseKotlinCatalog(rel, string(text)) {
			if _, dup := indexes[owner][key]; dup {
				v = kotlinValue{}
			}
			indexes[owner][key] = v
		}
	}
	parser := gradleBuildSrcParser{deps: map[string][]DependencyReference{}}
	for owner, index := range indexes {
		index.resolve(projects[owner], parser.deps)
	}
	return parser
}

func parseKotlinCatalog(file, text string) kotlinCatalog {
	clean, code, err := jvmBuildLexicalContent(file, text, "Kotlin")
	if err != nil {
		return nil
	}
	lines := strings.Split(clean, "\n")
	var stack []string
	values := kotlinCatalog{}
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
			if prop := buildSrcProperty.FindStringSubmatch(trimmed); prop != nil {
				key := pkg + strings.Join(stack, ".") + "." + prop[1]
				v := kotlinValue{file: file}
				if m := kotlinConstant.FindStringSubmatch(strings.TrimSpace(lines[i])); m != nil {
					v.value = m[3]
					v.private = m[1] == "private"
				} else if m := kotlinAlias.FindStringSubmatch(trimmed); m != nil {
					v.alias = pkg + m[2]
				}
				if _, dup := values[key]; dup {
					v = kotlinValue{}
				}
				values[key] = v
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
	return values
}

// Follow only qualified constant aliases. Missing, cyclic and ambiguous
// declarations supply no version evidence.
func (values kotlinCatalog) version(key, from string) (string, kotlinValue) {
	for depth := 0; depth < 16; depth++ {
		v := values[key]
		if v.file == "" || v.private && v.file != from {
			break
		}
		if v.alias == "" {
			if kotlinVersion.MatchString(v.value) {
				return key, v
			}
			break
		}
		key, from = v.alias, v.file
	}
	return "", kotlinValue{}
}

func (values kotlinCatalog) resolve(used map[buildSrcUse]bool, deps map[string][]DependencyReference) {
	var refs []buildSrcUse
	for u := range used {
		refs = append(refs, u)
	}
	slices.SortFunc(refs, func(a, b buildSrcUse) int {
		if a.key != b.key {
			return strings.Compare(a.key, b.key)
		}
		return strings.Compare(a.module, b.module)
	})
	seen := map[buildSrcUse]bool{}
	for _, u := range refs {
		key, raw, name, ext := u.key, "", u.module, ""
		file, version := "", ""
		if name != "" {
			owner, val := values.version(key, "")
			if owner != "" {
				addBuildSrcVersion(deps, seen, owner, name, val)
			}
			continue
		}
		v := values[key]
		if v.private {
			continue
		}
		raw, file = v.value, v.file
		m := kotlinModule.FindStringSubmatch(raw)
		if m == nil {
			continue
		}
		name, version, ext = m[1], m[2], m[3]
		if strings.HasPrefix(version, "$") {
			token := strings.Trim(version, "${}")
			for scope := key; strings.Contains(scope, "."); {
				scope = scope[:strings.LastIndexByte(scope, '.')]
				if _, ok := values[scope+"."+token]; ok {
					token = scope + "." + token
					break
				}
			}
			owner, val := values.version(token, file)
			version = val.value
			if owner != "" && val.file != file {
				addBuildSrcVersion(deps, seen, owner, name, val)
			}
		}
		dep := buildSrcDependency(key, name, raw, version)
		if ext != "" {
			dep.Attributes["extension"] = ext[1:]
		}
		deps[file] = append(deps[file], dep)
	}
}

func addBuildSrcVersion(deps map[string][]DependencyReference, seen map[buildSrcUse]bool, key, name string, v kotlinValue) {
	u := buildSrcUse{key, name}
	if seen[u] {
		return
	}
	seen[u] = true
	deps[v.file] = append(deps[v.file], buildSrcDependency(key, name, v.value, v.value))
}

func buildSrcDependency(key, name, raw, version string) DependencyReference {
	return DependencyReference{Name: name, Raw: raw, VersionConstraint: normalizeGradleMavenConstraint(version), SourceGroup: "buildSrc", Relationship: RelationshipInconclusive, Attributes: map[string]string{"gradle_constant": key}}
}
