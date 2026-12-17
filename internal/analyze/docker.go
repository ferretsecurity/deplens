package analyze

import (
	"bytes"
	"fmt"
	goparser "go/parser"
	"go/token"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/distribution/reference"
	"github.com/moby/buildkit/frontend/dockerfile/instructions"
	"github.com/moby/buildkit/frontend/dockerfile/linter"
	"github.com/moby/buildkit/frontend/dockerfile/parser"
	"go.yaml.in/yaml/v4"
)

type dockerfileParser struct{}
type dockerComposeParser struct{ requireServiceImage bool }

// Attached suffixes also match names like DockerfileBuilderTests.cs.
// Require a parsed build stage for these names and for *.Containerfile.
var dockerfileVariant = regexp.MustCompile(`^(?:Dockerfile|Containerfile)[A-Z0-9]|(?i:\.containerfile)$`)

var standardDockerfileName = regexp.MustCompile(`(?i)^((Dockerfile|Containerfile)([._-].+)?|.+\.Dockerfile)$`)

var dockerTemplateValue = regexp.MustCompile(`\{\{[ \t]*([.$][a-zA-Z_]\w*(?:\.\w+)*)[ \t]*\}\}`)
var dockerTemplateStage = regexp.MustCompile(`(?i)^FROM\s+\{\{\s*\.[a-z_]\w*(?:\.\w+)*\s*\}\}(?:\s+AS\s+([a-z0-9][a-z0-9_.-]*))?$`)

var dockerVariable = regexp.MustCompile(`\$(?:\{([A-Za-z_][A-Za-z0-9_]*)\}|([A-Za-z_][A-Za-z0-9_]*))`)

func newDockerfileParser(dockerfileMatcherConfig) (sourceAnalyzer, error) {
	return dockerfileParser{}, nil
}

func newDockerComposeParser(config dockerComposeMatcherConfig) (sourceAnalyzer, error) {
	return dockerComposeParser{requireServiceImage: config.RequireServiceImage}, nil
}

func (dockerfileParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	// Files such as dockerfile_parser_test.go can contain embedded Dockerfile examples.
	if filepath.Ext(path) == ".go" {
		if _, err := goparser.ParseFile(token.NewFileSet(), path, content, goparser.PackageClauseOnly); err == nil {
			return sourceAnalyzerResult{}, nil
		}
	}
	base := filepath.Base(path)
	template := filepath.Ext(base) == ".tmpl" || filepath.Ext(base) == ".tpl"
	requireStage := dockerfileVariant.MatchString(base) && !standardDockerfileName.MatchString(base)
	tree, err := parser.Parse(bytes.NewReader(content))
	if err != nil && template {
		// Keep simple template values such as ENV DIR={{ $home }} in one
		// token for BuildKit without evaluating them or inventing a value.
		compact := dockerTemplateValue.ReplaceAll(content, []byte("{{$1}}"))
		tree, err = parser.Parse(bytes.NewReader(compact))
	}
	recovered := false
	if err != nil && (bytes.Contains(content, []byte("{{")) || bytes.Contains(content, []byte("{%"))) {
		if clean := dockerTemplateEnvironment(content); !bytes.Equal(clean, content) {
			tree, err = parser.Parse(bytes.NewReader(clean))
			recovered = true
		}
	}
	if err != nil {
		if requireStage {
			return sourceAnalyzerResult{}, nil
		}
		if err.Error() == "file with no instructions" && len(lastDockerfileLine(content)) == 0 {
			return semanticAnalyzerResult(nil, nil), nil
		}
		return dockerfileParseFailure(content, fmt.Errorf("parse Dockerfile %q: %w", path, err))
	}
	if dockerfileHasTrailingContinuation(tree, content) {
		if requireStage {
			return sourceAnalyzerResult{}, nil
		}
		return dockerfileParseFailure(content, fmt.Errorf("parse Dockerfile %q: unterminated line continuation", path))
	}

	// A Jinja fragment can inherit stages from a different template.
	// Treat bare names as ambiguous when recovering from a parse failure.
	fragment := recovered && bytes.Contains(content, []byte("{%"))
	args := make(map[string]string)
	globalArgs := make(map[string]string)
	beforeStage := true
	stages := make(map[string]struct{})
	images := make([]DependencyReference, 0)
	copyImages := make([]DependencyReference, 0)
	var runPackages []DependencyReference
	var packageStages dockerPackageStages
	if bytes.Contains(content, []byte("-${TARGETARCH}")) {
		packageStages.stages = make(map[string]map[string]bool)
	}
	seenPackages := make(map[string]struct{})
	var currentStage string
	customShell := false
	stageShells := make(map[string]bool)
	incomplete := make([]string, 0)
	if recovered {
		incomplete = append(incomplete, "Dockerfile ENV contains template fields")
	}
	finalImageIndex := -1
	// BuildKit merges per-instruction check directives into this configuration.
	lint := linter.New(&linter.Config{})

	for _, node := range tree.AST.Children {
		var imageFlag string
		command := strings.ToUpper(node.Value)
		if requireStage && command != "ARG" && command != "FROM" {
			return sourceAnalyzerResult{}, nil
		}
		switch command {
		case "FROM":
			// A simple template field identifies a stage boundary without
			// identifying the image. Keep the alias for later COPY instructions.
			var stageMatch []string
			if template {
				stageMatch = dockerTemplateStage.FindStringSubmatch(node.Original)
			}
			if stageMatch == nil && strings.Contains(node.Original, "{{") {
				stageMatch = dockerJinjaStage.FindStringSubmatch(node.Original)
			}
			if stageMatch != nil {
				requireStage = false
				currentStage = strings.ToLower(stageMatch[1])
				if currentStage != "" {
					stages[currentStage] = struct{}{}
				}
				customShell = false
				stageShells[currentStage] = false
				packageStages = dockerPackageStages{}
				finalImageIndex = -1
				incomplete = append(incomplete, fmt.Sprintf("Dockerfile FROM line %d contains a template field", node.StartLine))
				continue
			}
			imageFlag = "--platform="
		case "COPY":
			if strings.Contains(node.Original, "{{") && slices.ContainsFunc(node.Flags, func(f string) bool { return strings.HasPrefix(f, "--from=") && strings.Contains(f, "{{") }) {
				incomplete = append(incomplete, "Dockerfile COPY contains a template field")
				// BuildKit splits a spaced template tag at the first blank.
				if m := dockerJinjaCopy.FindStringSubmatch(node.Original); m != nil && dockerValidRepository(m[2]) != "" {
					dep, _ := dockerImageDependency(m[2])
					dep.Raw = m[1]
					dep.SourceGroup = "COPY --from"
					dep.Relationship = RelationshipDirect
					dep.Scope = ScopeBuild
					copyImages = append(copyImages, dep)
				}
				continue
			}
			imageFlag = "--from="
		case "ENV":
			packageStages.env(node.Original)
			continue
		case "SHELL":
			packageStages = dockerPackageStages{}
			customShell = !dockerShellAcceptsScript(node)
			stageShells[currentStage] = customShell
			continue
		case "RUN":
			if (template || recovered) && strings.Contains(node.Original, "{{") {
				incomplete = append(incomplete, fmt.Sprintf("Dockerfile RUN line %d contains a template action", node.StartLine))
				if !recovered || node.Next == nil || node.Attributes["json"] || len(node.Heredocs) > 0 {
					continue
				}
				prefix := dockerRunPrefix(node.Next.Value)
				if prefix == "" {
					continue
				}
				node.Next.Value = prefix
			}
			if customShell && !node.Attributes["json"] {
				if npmCommandWarningHint.MatchString(node.Original) {
					incomplete = append(incomplete, "Dockerfile RUN npm command uses an unsupported shell")
				}
				continue
			}
			runNode := *node
			runNode.Flags = nil
			instruction, err := instructions.ParseInstructionWithLinter(&runNode, lint)
			if err != nil {
				incomplete = append(incomplete, fmt.Sprintf("Dockerfile RUN line %d: %v", node.StartLine, err))
				continue
			}
			run := instruction.(*instructions.RunCommand)
			var dependencies []DependencyReference
			var warnings []string
			if (filepath.Ext(base) == ".template" || filepath.Ext(base) == ".erb") && strings.Contains(node.Original, "<%") {
				incomplete = append(incomplete, fmt.Sprintf("Dockerfile RUN line %d contains an ERB template action", node.StartLine))
				dependencies, warnings = dockerERBRunDependencies(run, packageStages.inherited())
			} else {
				dependencies, warnings = dockerRunDependencies(run, packageStages.inherited())
			}
			for _, dep := range dependencies {
				runPackages = appendUniqueDependency(runPackages, seenPackages, string(dep.PackageType)+"\x00"+dep.Raw, dep)
			}
			incomplete = append(incomplete, warnings...)
			continue
		case "ARG":
		default:
			continue
		}
		// Frontends can add flags, such as FROM --reset in dockerfile:1-labs.
		// Only pass flags used for image extraction to the typed parser.
		imageNode := *node
		imageNode.Flags = nil
		for _, flag := range node.Flags {
			if imageFlag != "" && strings.HasPrefix(flag, imageFlag) {
				imageNode.Flags = append(imageNode.Flags, flag)
			}
		}
		instruction, err := instructions.ParseInstructionWithLinter(&imageNode, lint)
		if err != nil {
			if requireStage {
				return sourceAnalyzerResult{}, nil
			}
			return dockerfileParseFailure(content, fmt.Errorf("parse Dockerfile %q line %d: %w", path, node.StartLine, err))
		}
		switch cmd := instruction.(type) {
		case *instructions.ArgCommand:
			for _, arg := range cmd.Args {
				delete(packageStages.versions, arg.Key)
				delete(packageStages.packages, arg.Key)
				if arg.Value != nil {
					args[arg.Key] = *arg.Value
					if beforeStage {
						if value, ok := dockerGlobalWord(*arg.Value, globalArgs); ok {
							globalArgs[arg.Key] = value
						} else {
							delete(globalArgs, arg.Key)
						}
					}
				}
			}
		case *instructions.Stage:
			requireStage = false
			rawImage, platform, stage := cmd.BaseName, cmd.Platform, ""
			if cmd.Name != "" {
				stage = node.Next.Next.Next.Value
			}
			beforeStage = false
			image, resolved := dockerGlobalWord(rawImage, globalArgs)
			unresolved := !resolved
			if unresolved {
				image = rawImage
			}
			currentStage = strings.ToLower(stage)
			if _, overridden := args["TARGETARCH"]; overridden {
				packageStages = dockerPackageStages{}
			}
			packageStages.from(rawImage, currentStage)
			customShell = stageShells[strings.ToLower(image)]
			stageShells[currentStage] = customShell
			// A stage remains local even when its base image is unresolved.
			_, isPriorStage := stages[strings.ToLower(image)]
			if stage != "" {
				stages[currentStage] = struct{}{}
			}
			if unresolved || recovered && strings.Contains(rawImage, "{{") {
				unresolved = true
				incomplete = append(incomplete, fmt.Sprintf("Dockerfile FROM image contains unresolved interpolation: %s", rawImage))
				image = dockerLiteralRepository(rawImage)
				if image == "" {
					finalImageIndex = -1
					continue
				}
			}
			if strings.EqualFold(image, "scratch") || fragment && !unresolved && !strings.ContainsAny(image, "/:@") {
				finalImageIndex = -1
				continue
			}
			if !unresolved && isPriorStage {
				finalImageIndex = -1
				continue
			}
			dependency, ok := dockerImageDependency(image)
			if !ok || (image != rawImage && strings.HasSuffix(dependency.Name, "/")) {
				finalImageIndex = -1
				incomplete = append(incomplete, fmt.Sprintf("Dockerfile FROM image could not be parsed: %s", rawImage))
				continue
			}
			if unresolved {
				dependency.Raw = rawImage
			}
			dependency.SourceGroup = "FROM"
			dependency.Relationship = RelationshipDirect
			dependency.Scope = ScopeBuild
			if platform != "" {
				if dependency.Attributes == nil {
					dependency.Attributes = make(map[string]string)
				}
				dependency.Attributes["platform"] = platform
			}
			if stage != "" {
				if dependency.Attributes == nil {
					dependency.Attributes = make(map[string]string)
				}
				dependency.Attributes["stage"] = stage
			}
			images = append(images, dependency)
			finalImageIndex = len(images) - 1
		case *instructions.CopyCommand:
			rawSource := strings.Trim(cmd.From, `"'`)
			if rawSource == "" || fragment && !strings.ContainsAny(rawSource, "/:@") {
				continue
			}
			source, unresolved := resolveDockerVariables(rawSource, args)
			if unresolved {
				incomplete = append(incomplete, fmt.Sprintf("Dockerfile COPY --from contains unresolved interpolation: %s", rawSource))
				continue
			}
			if _, isStage := stages[strings.ToLower(source)]; isStage {
				continue
			}
			if _, numericStage := strconv.Atoi(source); numericStage == nil {
				continue
			}
			dependency, ok := dockerImageDependency(source)
			if !ok {
				incomplete = append(incomplete, fmt.Sprintf("Dockerfile COPY --from image could not be parsed: %s", rawSource))
				continue
			}
			dependency.SourceGroup = "COPY --from"
			dependency.Relationship = RelationshipDirect
			dependency.Scope = ScopeBuild
			copyImages = append(copyImages, dependency)
		}
	}

	if requireStage {
		return sourceAnalyzerResult{}, nil
	}
	if finalImageIndex >= 0 {
		images[finalImageIndex].Scope = ScopeRuntime
	}
	dependencies := make([]DependencyReference, 0, len(images)+len(copyImages))
	indexByRaw := make(map[string]int)
	for _, image := range images {
		dependencies = appendOrMergeDockerDependency(dependencies, indexByRaw, image)
	}
	for _, dependency := range copyImages {
		dependencies = appendOrMergeDockerDependency(dependencies, indexByRaw, dependency)
	}
	if frontend, warning := dockerfileFrontend(content); frontend != nil {
		dependencies = append(dependencies, *frontend)
	} else if warning != "" {
		incomplete = append(incomplete, warning)
	}
	dependencies = append(dependencies, runPackages...)
	sortDependencyReferences(dependencies)
	return semanticAnalyzerResult(dependencies, incomplete), nil
}

func dockerfileFrontend(content []byte) (*DependencyReference, string) {
	frontend, _, _, found := parser.ParseDirective("syntax", content)
	if !found {
		return nil, ""
	}
	dep, ok := dockerImageDependency(frontend)
	if _, err := reference.Parse(frontend); err != nil || !ok {
		return nil, "Dockerfile syntax directive is not a literal image"
	}
	dep.SourceGroup = "syntax"
	dep.Relationship = RelationshipDirect
	dep.Scope = ScopeBuild
	return &dep, ""
}

// The frontend is selected before parsing the build instructions. A broken
// instruction makes stage resolution unreliable but leaves this choice intact.
func dockerfileParseFailure(content []byte, err error) (sourceAnalyzerResult, error) {
	frontend, _ := dockerfileFrontend(content)
	if frontend == nil {
		return sourceAnalyzerResult{}, err
	}
	return semanticAnalyzerResult([]DependencyReference{*frontend}, []string{err.Error()}), nil
}

// BuildKit accepts an unfinished continuation at EOF. Keep reporting it as a
// syntax error, while leaving heredoc contents to BuildKit's parser.
func dockerfileHasTrailingContinuation(tree *parser.Result, content []byte) bool {
	last := tree.AST.Children[len(tree.AST.Children)-1]
	if len(last.Heredocs) > 0 {
		return false
	}
	line := lastDockerfileLine(content)
	escape := byte(tree.EscapeToken)
	return len(line) > 0 && line[len(line)-1] == escape && (len(line) == 1 || line[len(line)-2] != escape)
}

func lastDockerfileLine(content []byte) []byte {
	content = bytes.TrimPrefix(content, []byte("\xef\xbb\xbf"))
	for len(content) > 0 {
		start := bytes.LastIndexByte(content, '\n')
		line := bytes.TrimSpace(content[start+1:])
		if len(line) > 0 && line[0] != '#' {
			return line
		}
		content = content[:max(start, 0)]
	}
	return nil
}

// Global defaults and FROM read only earlier global ARGs. Do not reinterpret a literal
// dollar sign, an escape, or unsupported shell syntax as an image name.
func dockerGlobalWord(value string, args map[string]string) (string, bool) {
	// A tag may be quoted separately from the repository.
	if prefix, tag, ok := strings.Cut(value, `:"`); ok && strings.HasSuffix(tag, `"`) {
		value = prefix + ":" + strings.TrimSuffix(tag, `"`)
	} else if len(value) >= 2 && (value[0] == '"' || value[0] == '\'') && value[len(value)-1] == value[0] {
		if value[0] == '\'' && strings.Contains(value, "$") {
			return "", false
		}
		value = value[1 : len(value)-1]
	}
	if strings.ContainsAny(value, "\"'\\`") {
		return "", false
	}
	resolved, unknown := resolveDockerVariables(value, args)
	return resolved, !unknown
}

// Limit the result before appending each substitution. Repeated references
// to earlier ARGs can otherwise double the output at each declaration.
func resolveDockerVariables(value string, args map[string]string) (string, bool) {
	if !strings.Contains(value, "$") {
		return value, false
	}
	const limit = 4096
	var out strings.Builder
	rest := value
	for {
		pos := dockerVariable.FindStringIndex(rest)
		if pos == nil {
			break
		}
		key := strings.Trim(rest[pos[0]+1:pos[1]], "{}")
		replacement, ok := args[key]
		if !ok || pos[0]+len(replacement) > limit-out.Len() {
			return value, true
		}
		out.WriteString(rest[:pos[0]])
		out.WriteString(replacement)
		rest = rest[pos[1]:]
	}
	if len(rest) > limit-out.Len() {
		return value, true
	}
	out.WriteString(rest)
	resolved := out.String()
	return resolved, strings.Contains(resolved, "$")
}

func appendOrMergeDockerDependency(dependencies []DependencyReference, indexByRaw map[string]int, dependency DependencyReference) []DependencyReference {
	index, exists := indexByRaw[dependency.Raw]
	if !exists {
		indexByRaw[dependency.Raw] = len(dependencies)
		return append(dependencies, dependency)
	}
	existing := &dependencies[index]
	if dependency.Scope == ScopeRuntime {
		existing.Scope = ScopeRuntime
	}
	if existing.Attributes == nil && dependency.Attributes != nil {
		existing.Attributes = make(map[string]string)
	}
	for key, value := range dependency.Attributes {
		existing.Attributes[key] = value
	}
	return dependencies
}

// A Docker image ID identifies local content without a registry repository.
var localContainerImageID = regexp.MustCompile(`^(?:sha256:)?[[:xdigit:]]{64}$`)

func literalContainerImage(raw, group string) (DependencyReference, bool) {
	if localContainerImageID.MatchString(raw) {
		return DependencyReference{}, false
	}
	dep, ok := dockerImageDependency(raw)
	if _, err := reference.Parse(raw); err != nil || !ok {
		return DependencyReference{}, false
	}
	dep.SourceGroup = group
	dep.Relationship = RelationshipDirect
	dep.Scope = ScopeRuntime
	return dep, true
}

func dockerImageDependency(raw string) (DependencyReference, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.ContainsAny(raw, " \t") {
		return DependencyReference{}, false
	}
	nameAndTag := raw
	digest := ""
	if before, after, ok := strings.Cut(raw, "@"); ok {
		nameAndTag = before
		digest = after
		if digest == "" {
			return DependencyReference{}, false
		}
	}
	name := nameAndTag
	version := ""
	lastSlash := strings.LastIndex(nameAndTag, "/")
	lastColon := strings.LastIndex(nameAndTag, ":")
	if lastColon > lastSlash {
		name = nameAndTag[:lastColon]
		version = nameAndTag[lastColon+1:]
	}
	if name == "" || version == "" && strings.HasSuffix(nameAndTag, ":") {
		return DependencyReference{}, false
	}
	dependency := DependencyReference{
		PackageType: PackageType("docker"),
		Raw:         raw,
		Name:        name,
		Version:     version,
		OriginKind:  OriginRegistry,
	}
	if digest != "" {
		dependency.Attributes = map[string]string{"digest": digest}
	}
	return dependency, true
}

// Only a complete, literal default identifies a candidate image offline.
var composeImageDefault = regexp.MustCompile(`^\$\{([A-Za-z_][A-Za-z0-9_]*)(:-|-)([^$\s{}]+)\}$`)

func composeDefaultDependency(raw string) (DependencyReference, bool) {
	parts := composeImageDefault.FindStringSubmatch(raw)
	if parts == nil {
		return DependencyReference{}, false
	}
	if _, err := reference.Parse(parts[3]); err != nil {
		return DependencyReference{}, false
	}
	dep, ok := dockerImageDependency(parts[3])
	if !ok {
		return DependencyReference{}, false
	}
	dep.Raw = raw
	dep.VersionConstraint, dep.Version = dep.Version, ""
	dep.Relationship = RelationshipInconclusive
	dep.Attributes = map[string]string{
		"default_image":    parts[3],
		"variable":         parts[1],
		"default_operator": parts[2],
	}
	return dep, true
}

func composeRootKey(key string) bool {
	switch key {
	case "name", "version", "services", "networks", "volumes", "secrets", "configs", "include", "models":
		return true
	}
	return strings.HasPrefix(key, "x-")
}

var composeServiceName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]*$`)

// Compose v1 put services directly at the root. Only accept the entire
// mapping as a service list, never isolated image fields in unrelated YAML.
func legacyComposeServices(root map[string]any) bool {
	hasImage := false
	for name, value := range root {
		if composeRootKey(name) || !composeServiceName.MatchString(name) {
			return false
		}
		service, ok := asStringMap(value)
		if !ok {
			return false
		}
		for key := range service {
			switch key {
			case "image", "build", "extends", "command", "entrypoint", "container_name",
				"environment", "env_file", "labels", "links", "external_links", "depends_on",
				"ports", "expose", "net", "networks", "network_mode", "hostname", "domainname",
				"dns", "dns_search", "extra_hosts", "mac_address", "volumes", "volumes_from",
				"volume_driver", "tmpfs", "working_dir", "user", "restart", "logging", "log_driver",
				"log_opt", "healthcheck", "deploy", "cap_add", "cap_drop", "devices", "privileged",
				"read_only", "security_opt", "stdin_open", "tty", "cpu_shares", "cpu_quota", "cpuset",
				"mem_limit", "memswap_limit", "ulimits", "pid", "ipc", "stop_signal", "stop_grace_period":
			default:
				return false
			}
		}
		if raw, exists := service["image"]; exists {
			image, ok := raw.(string)
			if !ok || strings.TrimSpace(image) == "" {
				return false
			}
			hasImage = true
		} else if service["build"] == nil && service["extends"] == nil {
			return false
		}
	}
	return hasImage
}

func (p dockerComposeParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	base := filepath.Base(path)
	stem := strings.TrimSuffix(base, filepath.Ext(base))
	variant := p.requireServiceImage || stem != "compose" && stem != "docker-compose" && (strings.HasPrefix(stem, "compose") || strings.HasPrefix(stem, "docker-compose"))
	var root map[string]any
	if err := yaml.Unmarshal(content, &root); err != nil {
		if variant {
			return sourceAnalyzerResult{}, nil
		}
		return sourceAnalyzerResult{}, fmt.Errorf("parse Docker Compose file %q: %w", path, err)
	}
	if p.requireServiceImage {
		for key := range root {
			if !composeRootKey(key) {
				return sourceAnalyzerResult{}, nil
			}
		}
	}
	rawServices, exists := root["services"]
	prefix := "services."
	if !exists && !p.requireServiceImage && legacyComposeServices(root) {
		rawServices = root
		prefix = ""
	}
	services, ok := asStringMap(rawServices)
	if !ok {
		if variant {
			return sourceAnalyzerResult{}, nil
		}
		if !exists {
			return semanticAnalyzerResult(nil, nil), nil
		}
		return sourceAnalyzerResult{}, fmt.Errorf("parse Docker Compose file %q: services must be a mapping", path)
	}

	dependencies := make([]DependencyReference, 0)
	incomplete := make([]string, 0)
	hasImage := false
	serviceNames := make([]string, 0, len(services))
	for name := range services {
		serviceNames = append(serviceNames, name)
	}
	slices.Sort(serviceNames)
	for _, serviceName := range serviceNames {
		service, ok := asStringMap(services[serviceName])
		if !ok {
			continue
		}
		rawImage, exists := service["image"]
		if !exists {
			continue
		}
		group := prefix + serviceName + ".image"
		image, ok := rawImage.(string)
		if !ok || strings.TrimSpace(image) == "" {
			incomplete = append(incomplete, group+" is not a non-empty string")
			continue
		}
		hasImage = true
		var dependency DependencyReference
		if strings.Contains(image, "$") {
			incomplete = append(incomplete, fmt.Sprintf("%s contains unresolved interpolation: %s", group, image))
			dependency, ok = composeDefaultDependency(image)
			if !ok {
				continue
			}
		} else {
			dependency, ok = dockerImageDependency(image)
			if !ok {
				incomplete = append(incomplete, fmt.Sprintf("%s could not be parsed: %s", group, image))
				continue
			}
			dependency.Relationship = RelationshipDirect
		}
		dependency.SourceGroup = group
		dependency.Scope = ScopeRuntime
		dependencies = append(dependencies, dependency)
	}
	if p.requireServiceImage && !hasImage {
		return sourceAnalyzerResult{}, nil
	}
	sortDependencyReferences(dependencies)
	return semanticAnalyzerResult(dependencies, incomplete), nil
}
