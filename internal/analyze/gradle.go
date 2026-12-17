package analyze

import (
	"cmp"
	"encoding/json"
	"fmt"
	"iter"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/BurntSushi/toml"
)

type gradleBuildParser struct {
	requireDependencies bool
	uses                gradleBuildSrcUses
	properties          gradlePropertyUses
	inheritance         *gradleInheritance
}
type gradleLockParser struct{}
type gradleVersionCatalogParser struct{}

var (
	gradleModuleVersion = regexp.MustCompile(`^([\w.-]+:[\w.-]+):([\w.+-]+|\$[a-zA-Z_]\w*(?:\.\w+)*|\$\{[a-zA-Z_]\w*(?:\.\w+)*\}[\w.-]*)$`)
	// Limit partial extraction to dependency configurations. Other calls can
	// contain interpolated coordinates as messages or metadata.
	gradleVersionConfiguration = regexp.MustCompile(`^(?:classpath|provided|kapt|ksp|annotationProcessor|api|implementation|compile|compileOnly|compileOnlyApi|runtime|runtimeOnly|[a-zA-Z_]\w*(?:Api|Implementation|Compile|CompileOnly|Runtime|RuntimeOnly|AnnotationProcessor))$`)
	gradleRootCoordinate       = regexp.MustCompile(`^["']([\w.-]+:[\w.-]+):["']\s*\+\s*rootProject\.(\w+)$`)
	gradleInterpolatedVersion  = regexp.MustCompile(`^([\w.-]+:[\w.-]+):\$(?:[a-zA-Z_]\w*(?:\.\w+)*|\{[a-zA-Z_]\w*(?:\.\w+)*\})$`)

	validGradlePluginID    = regexp.MustCompile(`^[A-Za-z0-9_-]+(\.[A-Za-z0-9_-]+)*$`)
	gradleQuotedArgument   = regexp.MustCompile(`^("(?:\\.|[^"\\\n])*"|'(?:\\.|[^'\\\n])*')`)
	gradlePlatformArgument = regexp.MustCompile(`^(?:enforcedPlatform|platform)\s*\(\s*`)
	gradleAliasArgument    = regexp.MustCompile(`^(libs(?:\.[A-Za-z_][A-Za-z0-9_-]*)+)`)
	gradleMapToken         = regexp.MustCompile(`"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*'|\b(group|name|version)\s*[:=]\s*("(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*')?`)
	gradleRichVersionToken = regexp.MustCompile(`"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*'|\bversion\s*\{`)
	gradleDeclarationHead  = regexp.MustCompile(`(?m)(?:^|\n|;)[ \t]*([A-Za-z_][A-Za-z0-9_.]*)`)
	gradleLocalDependency  = regexp.MustCompile(`^(?:project|files|fileTree|testFixtures)\s*\(`)
	gradleContainerCall    = regexp.MustCompile(`^(?:if|else|for|while|when|switch|catch|synchronized|with|run|let|apply|also|use|listOf|setOf|sequenceOf|arrayOf)$`)
)

func newGradleBuildParser(gradleBuildMatcherConfig) (sourceAnalyzer, error) {
	return gradleBuildParser{}, nil
}

func newGradleScriptParser(gradleBuildMatcherConfig) (sourceAnalyzer, error) {
	return gradleBuildParser{requireDependencies: true}, nil
}

func newGradleLockParser(gradleLockMatcherConfig) (sourceAnalyzer, error) {
	return gradleLockParser{}, nil
}

func newGradleVersionCatalogParser(gradleVersionCatalogMatcherConfig) (sourceAnalyzer, error) {
	return gradleVersionCatalogParser{}, nil
}

func (p gradleBuildParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	return p.AnalyzeInRoot(filepath.Dir(path), path, content)
}

func (p gradleBuildParser) AnalyzeInRoot(root, path string, content []byte) (sourceAnalyzerResult, error) {
	extraOnly := false
	var applied map[gradlePropertyUse]gradleExtra
	if p.inheritance != nil {
		if rel, err := filepath.Rel(root, path); err == nil {
			applied = p.inheritance.applied[rel]
		}
	}
	if p.requireDependencies {
		text := strings.TrimSpace(string(content))
		extraOnly = !strings.Contains(text, "dependencies") && !strings.Contains(text, "plugins")
		hasExtras := strings.HasSuffix(path, ".gradle") && strings.Contains(text, "ext") && (strings.Contains(text, "[") || strings.Count(text, ":") >= 2)
		if strings.HasPrefix(text, "--- ") || strings.HasPrefix(text, "diff --git ") ||
			(extraOnly && len(applied) == 0 && !hasExtras && !strings.Contains(text, "resolutionStrategy") && !strings.Contains(text, "protobuf") && !strings.Contains(text, "mavenBom") && !hasGradleToolSettings(text)) {
			return sourceAnalyzerResult{}, nil
		}
	}
	loadCatalog := sync.OnceValues(func() (gradleLibraryCatalog, error) {
		return loadGradleLibraryCatalog(root, path)
	})
	cleaned, code, err := jvmBuildLexicalContent(path, string(content), "Gradle build")
	if err != nil {
		return sourceAnalyzerResult{}, err
	}

	if p.inheritance != nil && !p.requireDependencies && (strings.Contains(code, "apply") || strings.Contains(cleaned, "$")) {
		if rel, err := filepath.Rel(root, path); err == nil && filepath.IsLocal(rel) {
			p.inheritance.recordScriptConsumer(rel, cleaned, code)
		}
	}
	segments, err := gradleDependencySegments(path, cleaned, code)
	if err != nil {
		return sourceAnalyzerResult{}, err
	}
	if p.uses != nil {
		if rel, err := filepath.Rel(root, path); err == nil && filepath.IsLocal(rel) {
			p.uses.record(filepath.ToSlash(rel), code, segments)
		}
	}
	var inherited map[string]gradleExtra
	var used map[int]gradleExtra
	if p.inheritance != nil && filepath.Base(path) == "build.gradle" && (strings.Contains(cleaned, "$") || strings.Contains(code, "rootProject") || hasGradleToolSettings(code)) {
		if rel, err := filepath.Rel(root, path); err == nil && filepath.IsLocal(rel) {
			inherited = p.inheritance.versions(rel)
			if len(inherited) > 0 {
				used = map[int]gradleExtra{}
			}
		}
	}
	literalVersions := gradleBoundVersions(cleaned, code, strings.HasSuffix(path, ".gradle.kts"), inherited, nil, used)
	kotlin := strings.HasSuffix(path, ".gradle.kts")
	locals := gradleLocalArguments(cleaned, code, kotlin)
	var propertyUses []gradlePropertyUse
	// A later closure parameter named project cannot shadow an earlier use.
	var projectShadow []int
	if !kotlin && p.properties != nil && strings.Contains(cleaned, "project.") {
		projectShadow = gradleProjectShadow.FindStringIndex(code)
	}
	dependencies := gradlePlugins(cleaned, code, filepath.Base(path))
	seen := make(map[string]struct{})
	incomplete := make([]string, 0)
	for _, plugin := range dependencies {
		if plugin.VersionConstraint == "" {
			incomplete = append(incomplete, "unresolved Gradle plugin version for "+plugin.Name)
		}
	}
	dynamicSeen := make(map[string]struct{})

	for _, segment := range segments {
		masked := []byte(segment.text)
		maskedCode := []byte(segment.code)
		for _, location := range gradleRichVersionToken.FindAllStringIndex(segment.code, -1) {
			if masked[location[0]] != 'v' {
				continue
			}
			end, ok := executableDSLMatchingBrace(segment.code, location[1])
			if !ok {
				return sourceAnalyzerResult{}, fmt.Errorf("parse Gradle build %q: unterminated rich version block", path)
			}
			for index := location[0]; index <= end; index++ {
				if masked[index] != '\n' {
					masked[index] = ' '
					maskedCode[index] = ' '
				}
			}
			incomplete = appendUniqueMessage(incomplete, dynamicSeen, "Gradle rich version declarations could not be extracted")
		}
		segment.text = string(masked)

		declarations, err := gradleDeclarationsInExtractionOrder(segment.text, string(maskedCode), kotlin, locals, segment.start)
		if err != nil {
			return sourceAnalyzerResult{}, fmt.Errorf("parse Gradle build %q: %w", path, err)
		}
		for _, declaration := range declarations {
			configuration := declaration.configuration

			var dependency DependencyReference
			var key string
			switch declaration.form {
			case gradleDoubleQuotedDeclaration, gradleSingleQuotedDeclaration, gradlePlatformDeclaration:
				coordinate := declaration.coordinate
				if declaration.staticName != "" && (gradleVersionConfiguration.MatchString(configuration) || configuration == "add" || declaration.rootKey != "" && configuration == "androidTestUtil") {
					coordinate = declaration.staticName
					if version := cmp.Or(segment.versions[declaration.versionKey], literalVersions[segment.start+declaration.offset]); version != "" {
						coordinate += ":" + version
						if extra := used[segment.start+declaration.offset]; extra.script != "" {
							file := extra.script
							if p.inheritance.applied[file] == nil {
								p.inheritance.applied[file] = map[gradlePropertyUse]gradleExtra{}
							}
							p.inheritance.applied[file][gradlePropertyUse{key: extra.key, name: declaration.staticName}] = extra
						}
					} else {
						if p.properties != nil && declaration.versionKey == "" {
							key := strings.Trim(strings.TrimPrefix(declaration.coordinate, declaration.staticName+":$"), "{}")
							if !kotlin && strings.HasPrefix(key, "project.") && (projectShadow == nil || segment.start+declaration.offset < projectShadow[0]) {
								key = strings.TrimPrefix(key, "project.")
							}
							if !strings.Contains(key, ".") && gradleInterpolatedVersion.MatchString(declaration.coordinate) {
								propertyUses = append(propertyUses, gradlePropertyUse{key: key, name: declaration.staticName})
							}
						}
						message := fmt.Sprintf("dynamic Gradle version in configuration %s could not be extracted", configuration)
						incomplete = appendUniqueMessage(incomplete, dynamicSeen, message)
					}
				} else if declaration.rootKey != "" {
					coordinate = declaration.staticName
				} else if strings.Contains(coordinate, "$") {
					message := fmt.Sprintf("dynamic Gradle dependency in configuration %s could not be extracted: %s", configuration, coordinate)
					incomplete = appendUniqueMessage(incomplete, dynamicSeen, message)
					continue
				}
				dependency, _ = gradleCoordinateDependency(coordinate, configuration, segment.context)
				dependency.Raw = declaration.coordinate
			case gradleMapDeclaration:
				values := declaration.mapValues
				if values["group"] == "" || values["name"] == "" {
					message := fmt.Sprintf("dynamic Gradle map dependency in configuration %s could not be fully extracted", configuration)
					incomplete = appendUniqueMessage(incomplete, dynamicSeen, message)
					continue
				}
				coordinate := values["group"] + ":" + values["name"]
				if values["version"] != "" {
					coordinate += ":" + values["version"]
				}
				dependency, _ = gradleCoordinateDependency(coordinate, configuration, segment.context)
				if _, declaresVersion := values["version"]; declaresVersion && values["version"] == "" {
					message := fmt.Sprintf("dynamic Gradle version in configuration %s could not be extracted", configuration)
					incomplete = appendUniqueMessage(incomplete, dynamicSeen, message)
				}
			case gradleAliasDeclaration:
				catalog, err := loadCatalog()
				message := fmt.Sprintf("version-catalog alias %s could not be resolved from this build file", declaration.alias)
				if err != nil {
					message += ": " + err.Error()
				} else if declaration.aliasComplete {
					dependency, message, err = catalog.resolve(declaration.alias)
					if err != nil {
						return sourceAnalyzerResult{}, err
					}
				}
				if message != "" {
					incomplete = appendUniqueMessage(incomplete, dynamicSeen, message)
				}
				setGradleConfiguration(&dependency, configuration, segment.context)
				key = dependency.SourceGroup + "\x00" + declaration.alias
			}
			if dependency.Name == "" {
				continue
			}
			if key == "" {
				key = dependency.SourceGroup + "\x00" + dependency.Name + "\x00" + dependency.VersionConstraint
			}
			dependencies = appendUniqueDependency(dependencies, seen, key, dependency)
		}
	}

	if strings.Contains(code, "dependencies.add") {
		for line := range strings.SplitSeq(cleaned, "\n") {
			m := gradleExplicitAdd.FindStringSubmatch(strings.TrimSpace(line))
			if m == nil {
				continue
			}
			group, q, ok := gradleAddCoordinate(m[1], kotlin)
			if !ok || strings.Contains(q, "$") {
				continue
			}
			dep, _ := gradleCoordinateDependency(q[1:len(q)-1], group, gradleDirectDependencies)
			dependencies = appendUniqueDependency(dependencies, seen, dep.SourceGroup+"\x00"+dep.Name+"\x00"+dep.VersionConstraint, dep)
		}
	}
	if hasGradleToolSettings(code) && !strings.HasPrefix(filepath.Base(path), "settings.gradle") {
		tools, partial := gradleToolDependencies(cleaned, code, strings.HasSuffix(path, ".kts"), inherited, loadCatalog)
		dependencies = append(dependencies, tools...)
		if partial {
			incomplete = append(incomplete, "unresolved Gradle tool version")
		}
	}
	if strings.Contains(code, "mavenBom") {
		imports, partial := gradleBOMImports(cleaned, code, strings.HasSuffix(path, ".kts"))
		dependencies = append(dependencies, imports...)
		if partial {
			incomplete = append(incomplete, "unsupported or dynamic Gradle mavenBom import")
		}
	}
	if strings.Contains(code, "protobuf") && strings.Contains(code, "artifact") {
		tools, partial := gradleProtobufArtifacts(cleaned, code, strings.HasSuffix(path, ".kts"))
		dependencies = append(dependencies, tools...)
		if partial {
			incomplete = append(incomplete, "unsupported or dynamic Gradle Protobuf artifact")
		}
	}
	if strings.Contains(code, "resolutionStrategy") {
		forced, partial := gradleForcedVersions(cleaned, code, strings.HasSuffix(path, ".kts"))
		dependencies = append(dependencies, forced...)
		if partial {
			incomplete = append(incomplete, "unsupported or dynamic Gradle resolutionStrategy.force constraint")
		}
	}
	if strings.HasSuffix(path, ".gradle") {
		entries, messages := gradleExtraCatalogs(cleaned, code)
		for _, entry := range entries {
			if entry.SourceGroup == "ext.deps" && entry.VersionConstraint == "" && gradleInterpolatedVersion.MatchString(entry.Raw) {
				key := strings.Trim(strings.TrimPrefix(entry.Raw, entry.Name+":$"), "{}")
				if !strings.Contains(key, ".") {
					propertyUses = append(propertyUses, gradlePropertyUse{key: key, name: entry.Name})
				}
			}
		}
		dependencies = append(dependencies, gradleExtraCoordinates(cleaned, code)...)
		dependencies = append(dependencies, entries...)
		incomplete = append(incomplete, messages...)
	}
	for use, extra := range applied {
		dependencies = append(dependencies, DependencyReference{
			Name: use.name, SourceGroup: use.key, Relationship: RelationshipInconclusive,
			Raw: extra.raw, VersionConstraint: normalizeGradleMavenConstraint(extra.value),
		})
	}
	if p.requireDependencies && len(dependencies) == 0 && (extraOnly || len(incomplete) == 0) {
		if hasGradleLocalDependency(segments, kotlin) {
			return sourceAnalyzerResult{Recognized: true, Analysis: presenceAnalysis(true)}, nil
		}
		return sourceAnalyzerResult{}, nil
	}
	if p.properties != nil {
		if rel, err := filepath.Rel(root, path); err == nil && filepath.IsLocal(rel) {
			file := filepath.ToSlash(rel)
			p.properties.record(file, code, propertyUses)
			p.properties.recordExplicit(file, cleaned, code)
		}
	}
	sortDependencyReferences(dependencies)
	return semanticAnalyzerResult(dependencies, incomplete), nil
}

const gradleQuotedArg = `(?:\s*\(\s*("[^"]+"|'[^']+')\s*\)|\s+("[^"]+"|'[^']+'))`

var (
	gradlePluginTemplate = regexp.MustCompile(`^\{\{[A-Za-z_]\w*\}\}$`)
	gradlePluginProperty = regexp.MustCompile(`^"\$(?:[A-Za-z_]\w*|\{[A-Za-z_]\w*\})"$`)
	gradlePluginRun      = regexp.MustCompile(`(?m)(?:^|;)[ \t]*run\s*\{$`)
	gradlePluginBinding  = regexp.MustCompile(`^(val|def)\s+([A-Za-z_]\w*)\s*=\s*("[0-9][\w.+-]*"|'[0-9][\w.+-]*')$`)
	gradlePluginVariable = regexp.MustCompile(`\bversion(?:\s*\(\s*([A-Za-z_]\w*)\s*\)|\s+([A-Za-z_]\w*))(?:\s+apply\s+(?:true|false)|\s*\.\s*apply\(\s*(?:true|false)\s*\))?$`)
	gradlePluginBlock    = regexp.MustCompile(`(?m)(?:^|;)[ \t]*(plugins|pluginManagement)\s*\{$`)
	kotlinPluginLine     = regexp.MustCompile(`^kotlin\s*\(\s*"([^"]+)"\s*\)(?:\s*\.\s*|\s+)version(?:\s*\(\s*"([^"]+)"\s*\)|\s+"([^"]+)")(?:\s+apply\s+(?:true|false)|\s*\.\s*apply\(\s*(?:true|false)\s*\))?$`)
	gradlePluginLine     = regexp.MustCompile(`^id` + gradleQuotedArg + `(?:\s*\.\s*|\s+)version` + gradleQuotedArg + `(?:\s+apply\s+(?:true|false))?$`)
)

// Walk masked code for block boundaries and read arguments from comment-free text.
func gradlePlugins(text, code, file string) []DependencyReference {
	kotlin := strings.HasSuffix(file, ".gradle.kts")
	var plugins []DependencyReference
	seen := make(map[string]struct{})
	stack := []string{"root"}
	start := 0
	for i, ch := range code {
		parent := stack[len(stack)-1]
		if (ch == '{' || ch == '}') && (parent == "plugins" || parent == "pluginRun") {
			settingsDefaults := file == "settings.gradle" && len(stack) == 3 && stack[1] == "pluginManagement"
			for _, dep := range gradlePluginSegment(text[start:i], code[start:i], kotlin, settingsDefaults) {
				plugins = appendUniqueDependency(plugins, seen, dep.Raw, dep)
			}
		}
		switch ch {
		case '{':
			block := ""
			if parent == "root" || parent == "pluginManagement" {
				if match := gradlePluginBlock.FindStringSubmatch(code[start : i+1]); match != nil {
					block = match[1]
				}
			}
			if kotlin && parent == "plugins" && gradlePluginRun.MatchString(code[start:i+1]) {
				block = "pluginRun"
			}
			stack = append(stack, block)
			start = i + 1
		case '}':
			if len(stack) == 1 {
				continue
			}
			stack = stack[:len(stack)-1]
			start = i + 1
		}
	}
	return plugins
}

// Bind only literal declarations preceding a request in the same straight-line
// portion of a plugins block. An unknown statement may reassign a Groovy def.
func gradlePluginSegment(text, code string, kotlin, settingsDefaults bool) []DependencyReference {
	var deps []DependencyReference
	versions := make(map[string]string)
	for _, loc := range gradleDeclarationHead.FindAllStringSubmatchIndex(code, -1) {
		at := loc[2]
		end := len(code)
		if offset := strings.IndexAny(code[at:], ";\n"); offset >= 0 {
			end = at + offset
		}
		line := strings.TrimSpace(text[at:end])
		if m := gradlePluginBinding.FindStringSubmatch(line); m != nil && (m[1] == "val") == kotlin && (!kotlin || m[3][0] == '"') {
			if _, exists := versions[m[2]]; exists {
				versions[m[2]] = ""
			} else {
				versions[m[2]] = m[3]
			}
			continue
		}
		if len(versions) > 0 {
			if m := gradlePluginVariable.FindStringSubmatchIndex(line); m != nil {
				start, end := m[2], m[3]
				if start < 0 {
					start, end = m[4], m[5]
				}
				if value := versions[line[start:end]]; value != "" {
					line = line[:start] + value + line[end:]
				}
			}
		}
		if dep, ok := gradlePlugin(line, kotlin, settingsDefaults); ok {
			deps = append(deps, dep)
		} else if !kotlin {
			clear(versions)
		}
	}
	return deps
}

func gradlePlugin(line string, kotlin, settingsDefaults bool) (DependencyReference, bool) {
	var id, version string
	var unresolved bool
	if match := gradlePluginLine.FindStringSubmatch(line); match != nil {
		unquote := func(s string) string { return s[1 : len(s)-1] }
		id = unquote(cmp.Or(match[1], match[2]))
		arg := cmp.Or(match[3], match[4])
		version = unquote(arg)
		unresolved = settingsDefaults && gradlePluginProperty.MatchString(arg)
	} else if kotlin {
		if match := kotlinPluginLine.FindStringSubmatch(line); match != nil {
			id = "org.jetbrains.kotlin." + match[1]
			version = cmp.Or(match[2], match[3])
			unresolved = gradlePluginTemplate.MatchString(version)
		}
	}
	if !validGradlePluginID.MatchString(id) || !unresolved && strings.ContainsAny(version, "{}$\\ \t\r\n") {
		return DependencyReference{}, false
	}
	raw := id + ":" + version
	if unresolved {
		version = ""
	}
	return DependencyReference{
		PackageType: "generic", Name: id, Raw: raw, VersionConstraint: version,
		SourceGroup: "plugins", Scope: ScopeBuild, Relationship: RelationshipInconclusive,
	}, true
}

var gradleLocalProject = regexp.MustCompile(`^project\s*\(\s*(":[\w.:-]+"|':[\w.:-]+')\s*\)$`)
var gradleLocalArchive = regexp.MustCompile(`^files\s*\(\s*("[\w./-]+\.(?:jar|aar)"|'[\w./-]+\.(?:jar|aar)')\s*\)$`)

// A local project or archive establishes dependency presence without
// identifying a Maven package. Only consider direct configuration calls.
func hasGradleLocalDependency(segments []gradleDependencySegment, kotlin bool) bool {
	for _, segment := range segments {
		if segment.context != gradleDirectDependencies {
			continue
		}
		start, depth := 0, 0
		for i, ch := range segment.code + ";" {
			switch ch {
			case '(', '{', '[':
				depth++
			case ')', '}', ']':
				depth--
			case '\n', ';':
				if depth != 0 {
					continue
				}
				line := strings.TrimSpace(segment.text[start:i])
				code := strings.TrimSpace(segment.code[start:i])
				start = i + 1
				if code != "" && gradleLocalCall(line, kotlin) {
					return true
				}
			}
		}
	}
	return false
}

func gradleLocalCall(line string, kotlin bool) bool {
	end := strings.IndexAny(line, " \t(")
	if end < 1 || !gradleVersionConfiguration.MatchString(line[:end]) {
		return false
	}
	arg := strings.TrimSpace(line[end:])
	if strings.HasPrefix(arg, "(") && strings.HasSuffix(arg, ")") {
		arg = strings.TrimSpace(arg[1 : len(arg)-1])
	} else if kotlin {
		return false
	}
	if kotlin && strings.Contains(arg, "'") {
		return false
	}
	return gradleLocalProject.MatchString(arg) || gradleLocalArchive.MatchString(arg)
}

type gradleDeclarationForm uint8

const (
	gradleUnknownDeclaration gradleDeclarationForm = iota
	gradleDoubleQuotedDeclaration
	gradleSingleQuotedDeclaration
	gradlePlatformDeclaration
	gradleMapDeclaration
	gradleAliasDeclaration
	gradleLocalDeclaration
)

type gradleDeclaration struct {
	offset        int
	configuration string
	form          gradleDeclarationForm
	coordinate    string
	staticName    string
	versionKey    string
	rootKey       string
	mapValues     map[string]string
	alias         string
	aliasComplete bool
}

func gradleDeclarationsInExtractionOrder(content, code string, kotlin bool, locals map[int]string, offset int) ([]gradleDeclaration, error) {
	var declarations []gradleDeclaration
	cursor := 0
	for _, location := range gradleDeclarationHead.FindAllStringSubmatchIndex(code, -1) {
		if location[2] < cursor {
			continue
		}
		configuration := lastIdentifier(content[location[2]:location[3]])
		if gradleContainerCall.MatchString(configuration) {
			continue
		}
		argument, end, closure := gradleDeclarationArgument(content, code, location[3])
		if configuration == "add" {
			if content[location[2]:location[3]] != "add" {
				continue
			}
			var ok bool
			configuration, argument, ok = gradleAddCoordinate(argument, kotlin)
			if !ok {
				continue
			}
		} else if literal := locals[offset+location[2]]; literal != "" {
			argument = literal
		} else if gradleVersionConfiguration.MatchString(configuration) && strings.Contains(argument, ",") {
			if args := gradleCoordinateList(argument, kotlin); len(args) > 1 {
				for _, q := range args[:len(args)-1] {
					d := classifyGradleDeclaration(q, kotlin)
					d.configuration = configuration
					d.offset = location[2]
					declarations = append(declarations, d)
				}
				argument = args[len(args)-1]
			}
		}
		declaration := classifyGradleDeclaration(argument, kotlin)
		if declaration.form == gradleUnknownDeclaration {
			continue
		}
		cursor = end
		if closure >= 0 {
			end, ok := executableDSLMatchingBrace(code, closure+1)
			if !ok {
				return nil, fmt.Errorf("unterminated dependency configuration block")
			}
			cursor = end + 1
		}
		if declaration.form != gradleLocalDeclaration {
			declaration.offset = location[2]
			declaration.configuration = configuration
			declarations = append(declarations, declaration)
		}
	}
	slices.SortStableFunc(declarations, func(a, b gradleDeclaration) int {
		return cmp.Compare(a.form, b.form)
	})
	return declarations, nil
}

func classifyGradleDeclaration(argument string, kotlin bool) gradleDeclaration {
	argument = strings.TrimSpace(argument)
	if gradleLocalDependency.MatchString(argument) {
		return gradleDeclaration{form: gradleLocalDeclaration}
	}
	platform := gradlePlatformArgument.FindStringIndex(argument)
	if platform != nil {
		argument = argument[platform[1]:]
	}
	if kotlin {
		if decl, ok := kotlinPropertyCoordinate(argument, platform != nil); ok {
			return decl
		}
	}
	if !kotlin && platform == nil {
		if m := gradleRootCoordinate.FindStringSubmatch(argument); m != nil {
			return gradleDeclaration{form: gradleDoubleQuotedDeclaration, coordinate: argument, staticName: m[1], rootKey: m[2]}
		}
	}
	if match := gradleQuotedArgument.FindStringSubmatch(argument); match != nil {
		coordinate := strings.TrimSpace(match[1][1 : len(match[1])-1])
		if strings.Contains(coordinate, ":") {
			form := gradleDoubleQuotedDeclaration
			switch {
			case platform != nil:
				form = gradlePlatformDeclaration
			case match[1][0] == '\'':
				form = gradleSingleQuotedDeclaration
			}
			decl := gradleDeclaration{form: form, coordinate: coordinate}
			tail := strings.TrimSpace(argument[len(match[1]):])
			if strings.Contains(coordinate, "$") && match[1][0] == '"' && (tail == "" || tail == "," || platform != nil && tail == ")") {
				if parts := gradleInterpolatedVersion.FindStringSubmatch(coordinate); parts != nil {
					decl.staticName = parts[1]
				}
			}
			return decl
		}
		return gradleDeclaration{}
	}
	if match := gradleAliasArgument.FindStringSubmatchIndex(argument); match != nil {
		tail := strings.TrimLeft(argument[match[1]:], " \t\r")
		return gradleDeclaration{
			form:          gradleAliasDeclaration,
			alias:         argument[match[2]:match[3]],
			aliasComplete: tail == "" || strings.ContainsRune(")\n;{", rune(tail[0])),
		}
	}
	var values map[string]string
	for _, token := range gradleMapToken.FindAllStringSubmatch(argument, -1) {
		if token[1] == "" {
			continue
		}
		if values == nil {
			values = make(map[string]string)
		}
		value := token[2]
		if value != "" {
			value = value[1 : len(value)-1]
		}
		values[token[1]] = value
	}
	if values != nil {
		return gradleDeclaration{form: gradleMapDeclaration, mapValues: values}
	}
	return gradleDeclaration{}
}

func gradleDeclarationArgument(content, code string, start int) (argument string, end, closure int) {
	start += len(content[start:]) - len(strings.TrimLeft(content[start:], " \t\r\n"))
	argumentStart := start
	parenthesized := start < len(content) && content[start] == '('
	if parenthesized {
		argumentStart++
	}
	closure = -1
	depth := 0
	for index := start; index < len(content); index++ {
		current := code[index]
		switch current {
		case '(':
			depth++
		case ')':
			depth--
			if parenthesized && depth == 0 {
				end = index + 1
				tail := strings.TrimLeft(content[end:], " \t\r\n")
				if strings.HasPrefix(tail, "{") {
					closure = len(content) - len(tail)
				}
				return content[argumentStart:index], end, closure
			}
		case '{', ';', '}', '\n':
			if depth != 0 {
				continue
			}
			if current == '{' {
				closure = index
			} else if current == '\n' {
				if !parenthesized && strings.HasSuffix(strings.TrimSpace(content[argumentStart:index]), ",") && gradleNextQuoted(content[index:]) {
					continue
				}
				tail := strings.TrimLeft(content[index:], " \t\r\n")
				if strings.HasPrefix(tail, "{") {
					closure = len(content) - len(tail)
				}
			}
			return content[argumentStart:index], index, closure
		}
	}
	return content[argumentStart:], len(content), closure
}

func executableDSLMatchingBrace(content string, start int) (int, bool) {
	depth := 1
	var quote byte
	escaped := false
	for index := start; index < len(content); index++ {
		current := content[index]
		if quote != 0 {
			if escaped {
				escaped = false
			} else if current == '\\' {
				escaped = true
			} else if current == quote {
				quote = 0
			}
			continue
		}
		if current == '"' || current == '\'' {
			quote = current
			continue
		}
		switch current {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return index, true
			}
		}
	}
	return 0, false
}

var gradleSlashAssignment = regexp.MustCompile(`^[ \t]*(?:def|Pattern)\s+\w+\s*=\s*$`)

func gradleSlashPattern(prefix string) bool {
	prefix = strings.TrimRight(prefix, " \t")
	return strings.HasSuffix(prefix, "~") || strings.HasSuffix(prefix, "=") && gradleSlashAssignment.MatchString(prefix[strings.LastIndexByte(prefix, '\n')+1:])
}

// jvmBuildLexicalContent keeps byte offsets aligned between comment-free source and
// executable code. Discovery uses code; declaration classification uses source.
func jvmBuildLexicalContent(path, content, format string) (string, string, error) {
	source, code := []byte(content), []byte(content)
	mask := func(target []byte, start, end int) {
		for i := start; i < end; i++ {
			if target[i] != '\n' && target[i] != '\r' {
				target[i] = ' '
			}
		}
	}
	script := strings.HasSuffix(path, ".main.kts")
	for index := 0; index < len(content); {
		start := index
		switch {
		case script && (index == 0 || content[index-1] == '\n') && (strings.HasPrefix(content[index:], "import ") || strings.HasPrefix(content[index:], "package ")):
			// Kotlin file annotations must precede package and import declarations.
			return string(source[:index]), string(code[:index]), nil
		case strings.HasPrefix(content[index:], "/*"):
			index += 2
			// Scala and Kotlin block comments can nest. Groovy comments end at the first closing marker.
			nested := strings.HasSuffix(path, ".sbt") || strings.HasSuffix(path, ".scala") || strings.HasSuffix(path, ".kts") || strings.HasSuffix(path, ".kt")
			for depth := 1; depth > 0; {
				switch {
				case index >= len(content):
					return "", "", fmt.Errorf("parse %s %q: unterminated block comment", format, path)
				case strings.HasPrefix(content[index:], "*/"):
					depth--
					index += 2
				case nested && strings.HasPrefix(content[index:], "/*"):
					depth++
					index += 2
				default:
					index++
				}
			}
			mask(source, start, index)
			mask(code, start, index)
		case strings.HasPrefix(content[index:], "//") || content[index] == '#':
			for index < len(content) && content[index] != '\n' {
				index++
			}
			mask(source, start, index)
			mask(code, start, index)
		case content[index] == '/' && strings.HasSuffix(path, ".gradle") && gradleSlashPattern(content[:index]):
			// Groovy assignments and match operators can take slash-delimited patterns that may contain quotes.
			index++
			for index < len(content) && content[index] != '/' {
				if content[index] == '\\' {
					index++
				}
				index++
			}
			if index >= len(content) {
				return "", "", fmt.Errorf("parse %s %q: unterminated pattern", format, path)
			}
			index++
			mask(source, start, index)
			mask(code, start, index)
		case content[index] == '\'' || content[index] == '"':
			delimiter := content[index : index+1]
			triple := strings.HasPrefix(content[index:], strings.Repeat(delimiter, 3))
			if triple {
				delimiter = strings.Repeat(delimiter, 3)
			}
			index += len(delimiter)
			raw := triple && strings.HasSuffix(path, ".kts")
			closed := false
			for index < len(content) {
				if !raw && content[index] == '\\' {
					index += 2
					continue
				}
				if strings.HasPrefix(content[index:], delimiter) {
					index += len(delimiter)
					mask(code, start, index)
					closed = true
					break
				}
				index++
			}
			if !closed {
				return "", "", fmt.Errorf("parse %s %q: unterminated quoted string", format, path)
			}
		default:
			index++
		}
	}
	return string(source), string(code), nil
}

type gradleDependencyContext uint8

const (
	gradleOutsideDependencies gradleDependencyContext = iota
	gradleDirectDependencies
	gradleConstraintDependencies
)

type gradleDependencySegment struct {
	start    int
	text     string
	code     string
	context  gradleDependencyContext
	versions map[string]string
}

var gradleContextBlock = regexp.MustCompile(`\b(dependencies|constraints)\s*$`)

func gradleDependencySegments(path, content, code string) ([]gradleDependencySegment, error) {
	segments := make([]gradleDependencySegment, 0)
	stack := []gradleDependencyContext{gradleOutsideDependencies}
	var versions map[string]string
	start := 0
	for index := 0; index < len(code); index++ {
		current := code[index]
		if current != '{' && current != '}' {
			continue
		}
		context := stack[len(stack)-1]
		nextContext := context
		if current == '{' {
			if match := gradleContextBlock.FindStringSubmatch(code[start:index]); match != nil {
				switch match[1] {
				case "dependencies":
					if context == gradleOutsideDependencies {
						nextContext = gradleDirectDependencies
						if strings.HasSuffix(path, ".gradle.kts") {
							versions = kotlinExtraVersions(content, code, index)
						}
					}
				case "constraints":
					if context != gradleOutsideDependencies {
						nextContext = gradleConstraintDependencies
					}
				}
			}
			stack = append(stack, nextContext)
		} else if len(stack) > 1 {
			stack = stack[:len(stack)-1]
			nextContext = stack[len(stack)-1]
		}
		if context != nextContext {
			if context != gradleOutsideDependencies {
				segments = append(segments, gradleDependencySegment{start: start, text: content[start:index], code: code[start:index], context: context, versions: versions})
			}
			start = index + 1
		}
	}
	for _, context := range stack {
		if context != gradleOutsideDependencies {
			return nil, fmt.Errorf("parse Gradle build %q: unterminated dependencies block", path)
		}
	}
	return segments, nil
}

func gradleCoordinateDependency(coordinate, configuration string, context gradleDependencyContext) (DependencyReference, bool) {
	parts := strings.Split(coordinate, ":")
	if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
		return DependencyReference{}, false
	}
	dependency := DependencyReference{
		Raw:  coordinate,
		Name: parts[0] + ":" + parts[1],
	}
	setGradleConfiguration(&dependency, configuration, context)
	if len(parts) >= 3 && parts[2] != "" {
		version := parts[2]
		if before, extension, ok := strings.Cut(version, "@"); ok {
			version = before
			if extension != "" {
				dependency.Attributes = map[string]string{"extension": extension}
			}
		}
		dependency.VersionConstraint = normalizeGradleMavenConstraint(version)
	}
	if len(parts) >= 4 && parts[3] != "" {
		if dependency.Attributes == nil {
			dependency.Attributes = make(map[string]string)
		}
		dependency.Attributes["classifier"] = strings.Join(parts[3:], ":")
	}
	return dependency, true
}

func setGradleConfiguration(dep *DependencyReference, configuration string, context gradleDependencyContext) {
	dep.SourceGroup = configuration
	dep.Relationship = RelationshipDirect
	dep.Scope = gradleConfigurationScope(configuration)
	if context == gradleConstraintDependencies {
		dep.SourceGroup = "constraints." + configuration
		dep.Relationship = RelationshipInconclusive
	}
}

func normalizeGradleMavenConstraint(value string) string {
	value = strings.TrimSpace(value)
	if value == "" || strings.HasPrefix(value, "[") || strings.HasPrefix(value, "(") ||
		strings.ContainsAny(value, "+*") {
		return value
	}
	return "[" + value + "]"
}

func gradleConfigurationScope(configuration string) DependencyScope {
	lower := strings.ToLower(configuration)
	switch {
	case strings.Contains(lower, "test"):
		return ScopeTest
	case strings.Contains(lower, "classpath"), strings.Contains(lower, "annotationprocessor"),
		strings.Contains(lower, "kapt"), strings.Contains(lower, "compileonly"):
		return ScopeBuild
	case strings.Contains(lower, "runtime"), strings.Contains(lower, "implementation"), lower == "api":
		return ScopeRuntime
	default:
		return ""
	}
}

func lastIdentifier(value string) string {
	if index := strings.LastIndex(value, "."); index >= 0 {
		return value[index+1:]
	}
	return value
}

func stripExecutableDSLComments(path, content string) (string, error) {
	var output strings.Builder
	output.Grow(len(content))
	var quote rune
	escaped := false
	blockComment := false
	runes := []rune(content)
	for index := 0; index < len(runes); index++ {
		current := runes[index]
		var next rune
		if index+1 < len(runes) {
			next = runes[index+1]
		}
		if blockComment {
			if current == '*' && next == '/' {
				blockComment = false
				output.WriteString("  ")
				index++
			} else if current == '\n' {
				output.WriteRune('\n')
			} else {
				output.WriteRune(' ')
			}
			continue
		}
		if quote != 0 {
			output.WriteRune(current)
			if escaped {
				escaped = false
			} else if current == '\\' {
				escaped = true
			} else if current == quote {
				quote = 0
			}
			continue
		}
		if current == '"' || current == '\'' {
			quote = current
			output.WriteRune(current)
			continue
		}
		if current == '/' && next == '*' {
			blockComment = true
			output.WriteString("  ")
			index++
			continue
		}
		if current == '/' && next == '/' || current == '#' {
			for index < len(runes) && runes[index] != '\n' {
				output.WriteRune(' ')
				index++
			}
			if index < len(runes) {
				output.WriteRune('\n')
			}
			continue
		}
		output.WriteRune(current)
	}
	if quote != 0 {
		return "", fmt.Errorf("parse executable dependency file %q: unterminated quoted string", path)
	}
	if blockComment {
		return "", fmt.Errorf("parse executable dependency file %q: unterminated block comment", path)
	}
	return output.String(), nil
}

func (gradleLockParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	dependencies := make([]DependencyReference, 0)
	seen := make(map[string]struct{})
	for lineNumber, rawLine := range strings.Split(string(content), "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		coordinate, configurations, ok := strings.Cut(line, "=")
		if !ok {
			return sourceAnalyzerResult{}, fmt.Errorf("parse Gradle lockfile %q line %d: expected coordinate=configurations", path, lineNumber+1)
		}
		if coordinate == "empty" {
			continue
		}
		parts := strings.Split(strings.TrimSpace(coordinate), ":")
		if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
			return sourceAnalyzerResult{}, fmt.Errorf("parse Gradle lockfile %q line %d: invalid module coordinate %q", path, lineNumber+1, coordinate)
		}
		name := parts[0] + ":" + parts[1]
		version := parts[2]
		dependency := DependencyReference{
			Raw:          name + "@" + version,
			Name:         name,
			Version:      version,
			Relationship: RelationshipInconclusive,
		}
		configurations = strings.TrimSpace(configurations)
		if configurations != "" {
			dependency.Attributes = map[string]string{"configurations": configurations}
			if !strings.Contains(configurations, ",") {
				dependency.Scope = gradleConfigurationScope(configurations)
			}
		}
		dependencies = appendUniqueDependency(dependencies, seen, dependency.Raw, dependency)
	}
	sortDependencyReferences(dependencies)
	return semanticAnalyzerResult(dependencies, nil), nil
}

type gradleVersionCatalogFile struct {
	Versions  map[string]any `toml:"versions"`
	Libraries map[string]any `toml:"libraries"`
	Plugins   map[string]any `toml:"plugins"`
}

type gradleLibraryCatalog struct {
	file    gradleVersionCatalogFile
	aliases map[string]string
}

func (catalog gradleLibraryCatalog) resolve(accessor string) (DependencyReference, string, error) {
	alias, found := catalog.aliases[accessor]
	if !found {
		return DependencyReference{}, fmt.Sprintf("version-catalog alias %s could not be resolved from this build file", accessor), nil
	}
	if alias == "" {
		return DependencyReference{}, fmt.Sprintf("version-catalog alias %s is ambiguous", accessor), nil
	}
	return catalog.file.reference("libraries", alias, catalog.file.Libraries[alias])
}

func loadGradleLibraryCatalog(scanRoot, buildFile string) (gradleLibraryCatalog, error) {
	var catalog gradleLibraryCatalog
	root, err := os.OpenRoot(scanRoot)
	if err != nil {
		return catalog, err
	}
	defer root.Close()
	dir, err := filepath.Rel(scanRoot, filepath.Dir(buildFile))
	if err != nil || !filepath.IsLocal(dir) {
		return catalog, fmt.Errorf("build file outside scan root")
	}
	owner, err := gradleBuildOwner(root, dir)
	if err != nil {
		return catalog, err
	}
	path := filepath.Join(owner, "gradle", "libs.versions.toml")
	content, err := readRegularFile(root, path)
	if os.IsNotExist(err) {
		return catalog, nil
	}
	if err != nil {
		return catalog, err
	}
	if err := toml.Unmarshal(content, &catalog.file); err != nil {
		return catalog, fmt.Errorf("parse %s: %w", path, err)
	}
	catalog.aliases = make(map[string]string, len(catalog.file.Libraries))
	separators := strings.NewReplacer("-", ".", "_", ".")
	for alias := range catalog.file.Libraries {
		accessor := separators.Replace(alias)
		first, _, _ := strings.Cut(accessor, ".")
		switch first {
		case "plugins", "bundles", "versions":
			continue
		}
		key := "libs." + accessor
		if _, exists := catalog.aliases[key]; exists {
			catalog.aliases[key] = ""
		} else {
			catalog.aliases[key] = alias
		}
	}
	return catalog, nil
}

func gradleBuildOwner(root *os.Root, buildDir string) (string, error) {
	for dir := buildDir; ; dir = filepath.Dir(dir) {
		for _, name := range []string{"settings.gradle", "settings.gradle.kts"} {
			info, err := root.Stat(filepath.Join(dir, name))
			if err == nil && info.Mode().IsRegular() {
				return dir, nil
			}
			if err != nil && !os.IsNotExist(err) {
				return "", err
			}
		}
		if filepath.Base(dir) == "buildSrc" {
			return dir, nil
		}
		if dir == "." {
			// A standalone build can omit its settings file.
			return buildDir, nil
		}
	}
}

var gradleCatalogModule = regexp.MustCompile(`^[\w.-]+:[\w.-]+$`)

func (gradleVersionCatalogParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	conventional := filepath.Base(filepath.Dir(path)) == "gradle"
	var catalog gradleVersionCatalogFile
	if err := toml.Unmarshal(content, &catalog); err != nil {
		if !conventional {
			return sourceAnalyzerResult{}, nil
		}
		return sourceAnalyzerResult{}, fmt.Errorf("parse Gradle version catalog %q: %w", path, err)
	}

	if filepath.Base(path) != "libs.versions.toml" && catalog.Libraries == nil && catalog.Plugins == nil {
		return sourceAnalyzerResult{}, nil
	}
	hasLibrary := false
	dependencies := make([]DependencyReference, 0, len(catalog.Libraries)+len(catalog.Plugins))
	var incomplete []string
	for _, section := range []struct {
		group   string
		entries map[string]any
	}{{"libraries", catalog.Libraries}, {"plugins", catalog.Plugins}} {
		for _, alias := range slices.Sorted(maps.Keys(section.entries)) {
			entry := section.entries[alias]
			if !conventional && section.group == "libraries" {
				name, _, ok := gradleCatalogCoordinates(section.group, entry)
				if !ok || !gradleCatalogModule.MatchString(name) {
					incomplete = append(incomplete, fmt.Sprintf("Gradle version-catalog libraries alias %s has an invalid module", alias))
					continue
				}
				hasLibrary = true
			}
			dep, message, err := catalog.reference(section.group, alias, entry)
			if err != nil {
				return sourceAnalyzerResult{}, fmt.Errorf("assemble Gradle version-catalog alias %s in %q: %w", alias, path, err)
			}
			if message != "" {
				incomplete = append(incomplete, message)
			}
			if dep.Name != "" {
				dependencies = append(dependencies, dep)
			}
		}
	}
	// Outside gradle/, a filename and section names alone are weak evidence.
	if !conventional && len(dependencies) == 0 && !hasLibrary {
		return sourceAnalyzerResult{}, nil
	}
	return semanticAnalyzerResult(dependencies, incomplete), nil
}

func (catalog gradleVersionCatalogFile) reference(group, alias string, raw any) (DependencyReference, string, error) {
	name, version, ok := gradleCatalogCoordinates(group, raw)
	if !ok {
		return DependencyReference{}, fmt.Sprintf("Gradle version-catalog %s alias %s could not be statically extracted", group, alias), nil
	}
	dep := DependencyReference{
		Raw:          name,
		Name:         name,
		SourceGroup:  group,
		Relationship: RelationshipInconclusive,
		Attributes:   map[string]string{"alias": alias},
	}
	if group == "plugins" {
		dep.PackageType = "generic"
		dep.Scope = ScopeBuild
	}
	var versionRef string
	if table, ok := version.(map[string]any); ok {
		if ref, ok := table["ref"].(string); ok {
			versionRef = ref
			dep.Attributes["version_ref"] = ref
			resolved := catalog.Versions[ref]
			literal, _ := resolved.(string)
			_, rich := resolved.(map[string]any)
			if literal == "" && !rich {
				if group == "libraries" {
					dep = DependencyReference{}
				}
				return dep, fmt.Sprintf("Gradle version-catalog %s alias %s has invalid version reference %q", group, alias, ref), nil
			}
			if len(table) == 1 {
				version = resolved
			}
		}
	}
	switch value := version.(type) {
	case nil:
	case string:
		if value != "" {
			dep.Raw += ":" + value
			dep.VersionConstraint = value
			if group == "libraries" {
				dep.VersionConstraint = normalizeGradleMavenConstraint(value)
			}
		}
	case map[string]any:
		declaration := map[string]any{group: map[string]any{alias: raw}}
		if versionRef != "" {
			declaration["versions"] = map[string]any{versionRef: catalog.Versions[versionRef]}
		}
		assembled, err := toml.Marshal(declaration)
		if err != nil {
			return DependencyReference{}, "", err
		}
		dep.Raw = strings.TrimSpace(string(assembled))
		gradleCatalogRichVersionAttributes(dep.Attributes, value)
		return dep, fmt.Sprintf("Gradle version-catalog alias %s has rich version semantics that cannot be represented as a shared version constraint", alias), nil
	default:
		if group == "libraries" {
			dep = DependencyReference{}
		}
		return dep, fmt.Sprintf("Gradle version-catalog %s alias %s has an invalid version", group, alias), nil
	}
	return dep, "", nil
}

func gradleCatalogCoordinates(group string, raw any) (name string, version any, ok bool) {
	if group == "plugins" {
		switch value := raw.(type) {
		case string:
			id, version, found := strings.Cut(value, ":")
			id, version = strings.TrimSpace(id), strings.TrimSpace(version)
			return id, version, found && validGradlePluginID.MatchString(id) && version != "" && !strings.Contains(version, ":")
		case map[string]any:
			id, _ := value["id"].(string)
			return id, value["version"], validGradlePluginID.MatchString(id)
		}
		return "", nil, false
	}
	switch value := raw.(type) {
	case string:
		parts := strings.SplitN(value, ":", 3)
		if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
			return "", nil, false
		}
		if len(parts) == 3 {
			version = parts[2]
		}
		return parts[0] + ":" + parts[1], version, true
	case map[string]any:
		module, ok := value["module"].(string)
		if !ok {
			group, _ := value["group"].(string)
			name, _ := value["name"].(string)
			module = group + ":" + name
		}
		namespace, artifact, found := strings.Cut(module, ":")
		return module, value["version"], found && namespace != "" && artifact != "" && !strings.Contains(artifact, ":")
	}
	return "", nil, false
}

func gradleCatalogRichVersionAttributes(attributes map[string]string, version map[string]any) {
	for _, key := range []string{"require", "strictly", "prefer"} {
		if value, ok := version[key].(string); ok {
			attributes["version_"+key] = value
		}
	}
	if value, ok := version["rejectAll"].(bool); ok {
		attributes["version_reject_all"] = strconv.FormatBool(value)
	}
	if values, ok := version["reject"].([]any); ok {
		for _, value := range values {
			if _, ok := value.(string); !ok {
				return
			}
		}
		encoded, err := json.Marshal(values)
		if err == nil {
			attributes["version_reject"] = string(encoded)
		}
	}
}

// Use the masked code to track braces, then read the original argument text.
func gradleScopedStatements(text, code string, kotlin bool, block func(parent, statement, raw string, kotlin bool) string) iter.Seq2[string, string] {
	return func(yield func(string, string) bool) {
		stack := []string{"project"}
		start := 0
		for i := 0; i < len(code); i++ {
			switch code[i] {
			case '{', '}', ';', '\n':
			default:
				continue
			}
			group := stack[len(stack)-1]
			statement := strings.TrimSpace(code[start:i])
			raw := strings.TrimSpace(text[start:i])
			start = i + 1
			if code[i] == '{' {
				stack = append(stack, block(group, statement, raw, kotlin))
				continue
			}
			if code[i] == '}' && len(stack) > 1 {
				stack = stack[:len(stack)-1]
			}
			if statement != "" && !yield(group, raw) {
				return
			}
		}
	}
}
