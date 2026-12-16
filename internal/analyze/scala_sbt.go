package analyze

import (
	"path/filepath"
	"regexp"
	"strings"
)

type scalaSBTBuildMatcherConfig struct{}

type scalaSBTBuildParser struct{}

const sbtCoordinate = `"([^"\r\n]+)"\s*(%%%|%%|%)\s*"([^"\r\n]+)"\s*%\s*`

var scalaSBTDependencyDeclaration = regexp.MustCompile(sbtCoordinate + `"([^"\r\n]+)"(?:\s*%\s*"([^"\r\n]+)")?`)
var sbtBoundCoordinate = regexp.MustCompile(sbtCoordinate + `([a-zA-Z_]\w*(?:\.[a-zA-Z_]\w*)*)(?:[ \t]*%[ \t]*("[^"\r\n]+"|[a-zA-Z_]\w*))?`)
var sbtCoordinateModifier = regexp.MustCompile(`^(?:classifier[ \t]+"|exclude(?:All)?[ \t]*\(|intransitive[ \t]*\()`)
var sbtVersionVal = regexp.MustCompile(`(?m)^[ \t]*(?:(?:private|lazy|final)[ \t]+)*val[ \t]+([a-zA-Z_]\w*)[ \t]*(?::[ \t]*String[ \t]*)?=[ \t]*"([a-zA-Z0-9._+,()\[\]-]+)"[ \t]*;?[ \t]*\r?$`)
var sbtIndentedScope = regexp.MustCompile(`(?m)^[ \t]*(?:(?:private|final|sealed|abstract)[ \t]+)*(?:object|class|trait|enum|package)\b[^\n]*:[ \t]*\r?$`)
var sbtBinding = regexp.MustCompile(`\b(?:val|var|def|object)[ \t]+([a-zA-Z_]\w*)\b|\b([a-zA-Z_]\w*)[ \t]*(?::[^=]|=>)`)

var sbtScalaVersion = regexp.MustCompile(`(?m)^[ \t]*(?:ThisBuild[ \t]*/[ \t]*)?(scalaVersion)[ \t]*:=[ \t]*"(2\.[0-9]+\.[0-9]+(?:[-+][\w.-]+)?)"[ \t]*[,;]?[ \t]*\r?$`)
var sbtLibraryOverride = regexp.MustCompile(`\b(?:autoScalaLibrary|scalaOrganization|scalaHome|manageScalaInstance)\s*:=`)

func newScalaSBTBuildParser(scalaSBTBuildMatcherConfig) (sourceAnalyzer, error) {
	return scalaSBTBuildParser{}, nil
}

func (scalaSBTBuildParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	cleaned, code, err := jvmBuildLexicalContent(path, string(content), "sbt build")
	if err != nil {
		return sourceAnalyzerResult{}, err
	}

	dependencies := make([]DependencyReference, 0)
	seen := make(map[string]struct{})
	plugins := filepath.Base(path) == "plugins.sbt"
	versions := sbtVersionBindings(cleaned, code)
	declarations := sbtModuleStarts(cleaned, code)
	add := func(loc []int, bound bool) {
		// The percent operator must be executable code, not text in a quoted example.
		if code[loc[4]] != '%' || strings.HasPrefix(strings.TrimLeft(cleaned[loc[1]:], " \t"), "+") {
			return
		}
		group, artifact, version := cleaned[loc[2]:loc[3]], cleaned[loc[6]:loc[7]], cleaned[loc[8]:loc[9]]
		if bound {
			binding, ok := versions[version]
			if !sbtVersionTail(cleaned[loc[1]:]) {
				return
			}
			if ok && loc[0] >= binding.start && loc[0] < binding.end {
				version = binding.value
			} else if declarations[loc[0]] && !strings.HasPrefix(version, "VersionScheme.") {
				version = ""
			} else {
				return
			}
		}
		if strings.ContainsAny(group+artifact+version, "$\\{}") {
			return
		}
		config := ""
		if loc[10] >= 0 {
			config = strings.Trim(cleaned[loc[10]:loc[11]], `"`)
		}
		dependency := scalaSBTDependency(group, cleaned[loc[4]:loc[5]], artifact, version, config)
		if version == "" {
			dependency.Raw = cleaned[loc[0]:loc[1]]
		}
		if plugins || bound {
			start := strings.LastIndexByte(cleaned[:loc[0]], '\n') + 1
			prefix := strings.TrimSpace(cleaned[start:loc[0]])
			if strings.Contains(prefix, "libraryDependencySchemes") {
				return
			}
			if plugins {
				dependency.Scope = ScopeBuild
			}
			if plugins && strings.HasPrefix(prefix, "addSbtPlugin") {
				dependency.SourceGroup = "addSbtPlugin"
			}
		}
		key := dependency.Raw + "\x00" + string(dependency.Scope)
		dependencies = appendUniqueDependency(dependencies, seen, key, dependency)
	}
	for _, loc := range scalaSBTDependencyDeclaration.FindAllStringSubmatchIndex(cleaned, -1) {
		add(loc, false)
	}
	if len(versions) > 0 || len(declarations) > 0 {
		for _, loc := range sbtBoundCoordinate.FindAllStringSubmatchIndex(cleaned, -1) {
			add(loc, true)
		}
	}

	if plugins && strings.Contains(code, "sys.props") {
		dependencies = append(dependencies, sbtPropertyPlugins(cleaned, code)...)
	}
	// Scala 2 builds normally include scala-library. A custom distribution or
	// library setting makes that inference unsafe without evaluating the build.
	if filepath.Base(path) == "build.sbt" && !sbtLibraryOverride.MatchString(code) {
		for _, loc := range sbtScalaVersion.FindAllStringSubmatchIndex(cleaned, -1) {
			if code[loc[2]:loc[3]] != "scalaVersion" {
				continue
			}
			v := cleaned[loc[4]:loc[5]]
			dep := DependencyReference{
				Name: "org.scala-lang:scala-library", Raw: strings.TrimRight(strings.TrimSpace(cleaned[loc[0]:loc[1]]), ",;"),
				VersionConstraint: normalizeMavenManifestConstraint(v), SourceGroup: "scalaVersion",
				Scope: ScopeRuntime, OriginKind: OriginRegistry, Relationship: RelationshipInconclusive,
			}
			dependencies = appendUniqueDependency(dependencies, seen, "scalaVersion:"+v, dep)
		}
	}
	sortDependencyReferences(dependencies)
	return semanticAnalyzerResult(dependencies, nil), nil
}

var sbtModulePrefix = regexp.MustCompile(`^(?:libraryDependencies\s*\+=|(?:(?:private|lazy|final)\s+)*val\s+\w+\s*=)\s*`)
var sbtModuleList = regexp.MustCompile(`^(?:libraryDependencies\s*\+\+=|(?:(?:private|lazy|final)\s+)*val\s+\w+(?:Libs|Dependencies)\s*=)\s*(?:[\w.]+\s*\+\+\s*)*Seq\s*\(`)

// Without a resolved version, require a declaration or a direct element
// of a dependency sequence. Parentheses in strings and comments are masked.
func sbtModuleStarts(cleaned, code string) map[int]bool {
	starts := map[int]bool{}
	offset, depth, list := 0, 0, -1
	for line := range strings.SplitSeq(code, "\n") {
		source := cleaned[offset : offset+len(line)]
		trimmed := strings.TrimLeft(source, " \t")
		start := offset + len(source) - len(trimmed)
		if prefix := sbtModulePrefix.FindString(trimmed); prefix != "" {
			starts[start+len(prefix)] = true
		}
		if list >= 0 && depth == list && strings.HasPrefix(trimmed, "\"") {
			starts[start] = true
		}
		open := -1
		if prefix := sbtModuleList.FindString(trimmed); prefix != "" {
			open = start + len(prefix) - 1
		}
		for i, c := range line {
			switch c {
			case '(':
				depth++
				if offset+i == open {
					list = depth
				}
			case ')':
				if depth == list {
					list = -1
				}
				depth--
			}
			if list >= 0 && depth == list && (c == ',' || offset+i == open) {
				next := strings.TrimLeft(source[i+1:], " \t")
				if strings.HasPrefix(next, "\"") {
					starts[offset+len(source)-len(next)] = true
				}
			}
		}
		offset += len(line) + 1
	}
	return starts
}

type sbtVersionBinding struct {
	value      string
	start, end int
}

// Restrict each literal to its enclosing block. Repeated names and
// parameter shadowing are ambiguous without evaluating the build.
func sbtVersionBindings(cleaned, code string) map[string]sbtVersionBinding {
	matches := sbtVersionVal.FindAllStringSubmatchIndex(cleaned, -1)
	if len(matches) == 0 || sbtIndentedScope.MatchString(code) {
		return nil
	}
	counts := map[string]int{}
	for _, loc := range sbtBinding.FindAllStringSubmatchIndex(code, -1) {
		i := 2
		if loc[i] < 0 {
			i = 4
		}
		counts[code[loc[i]:loc[i+1]]]++
	}
	bindings := map[string]sbtVersionBinding{}
	// Walk backwards so the next closing brace of every enclosing block is known.
	ends := []int{len(code)}
	pos := len(code)
	for i := len(matches) - 1; i >= 0; i-- {
		loc := matches[i]
		for pos > loc[0] {
			pos--
			switch code[pos] {
			case '}':
				ends = append(ends, pos)
			case '{':
				if len(ends) == 1 {
					return nil
				}
				ends = ends[:len(ends)-1]
			}
		}
		name := cleaned[loc[2]:loc[3]]
		if code[loc[2]:loc[3]] != name || counts[name] != 1 {
			continue
		}
		next := strings.TrimSpace(cleaned[loc[1]:])
		if strings.HasPrefix(next, "+") || strings.HasPrefix(next, ".") {
			continue
		}
		bindings[name] = sbtVersionBinding{cleaned[loc[4]:loc[5]], loc[1], ends[len(ends)-1]}
	}
	return bindings
}

func sbtVersionTail(rest string) bool {
	tail := strings.TrimLeft(rest, " \t")
	if tail == "" || sbtCoordinateModifier.MatchString(tail) {
		return true
	}
	if tail[0] == '\n' || tail[0] == '\r' {
		next := strings.TrimSpace(tail)
		return !strings.HasPrefix(next, "+") && !strings.HasPrefix(next, ".")
	}
	return strings.ContainsRune(",;)}", rune(tail[0]))
}

func scalaSBTDependency(group, crossVersion, artifact, version, configuration string) DependencyReference {
	scope := ScopeRuntime
	if strings.Contains(strings.ToLower(configuration), "test") {
		scope = ScopeTest
	}

	return DependencyReference{
		Raw:               group + crossVersion + artifact + "@" + version,
		Name:              group + ":" + artifact,
		VersionConstraint: normalizeMavenManifestConstraint(version),
		SourceGroup:       "libraryDependencies",
		OriginKind:        OriginRegistry,
		Relationship:      RelationshipDirect,
		Scope:             scope,
	}
}

type scalaSBTPropertiesConfig struct{}
type scalaSBTPropertiesParser struct{}

func newScalaSBTPropertiesParser(scalaSBTPropertiesConfig) (sourceAnalyzer, error) {
	return scalaSBTPropertiesParser{}, nil
}

var sbtVersionProperty = regexp.MustCompile(`^sbt\.version(?:[ \t]*[=:][ \t]*|[ \t]+)(.*)$`)
var sbtLiteralVersion = regexp.MustCompile(`^[0-9]+(?:\.[0-9]+)+(?:[-+][A-Za-z0-9._-]+)?$`)

func (scalaSBTPropertiesParser) Analyze(_ string, content []byte) (sourceAnalyzerResult, error) {
	v := javaProperty(content, sbtVersionProperty)
	if v == "" {
		return sourceAnalyzerResult{Recognized: true, Analysis: identifiedAnalysis()}, nil
	}
	if !sbtLiteralVersion.MatchString(v) {
		return semanticAnalyzerResult(nil, []string{"sbt.version is not a literal version"}), nil
	}
	dep := DependencyReference{PackageType: "generic", Name: "sbt", Version: v, Raw: "sbt.version=" + v, SourceGroup: "sbt.version", Scope: ScopeBuild, Relationship: RelationshipDirect}
	return semanticAnalyzerResult([]DependencyReference{dep}, nil), nil
}
