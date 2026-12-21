package analyze

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
)

type gemfileParser struct{}
type gemfileLockParser struct{}

var (
	gemfileRubyCall       = regexp.MustCompile(`^ruby(?:\s+|\s*\(\s*)("[^"]+"|'[^']+')\s*\)?$`)
	gemfileRubyConstraint = regexp.MustCompile(`^(?:(?:~>|>=?|<=?|!=|=)\s*)?[0-9]+(?:\.[0-9A-Za-z]+)*(?:-[0-9A-Za-z.-]+)?$`)
	gemfileAssignment     = regexp.MustCompile(`^([a-z_][A-Za-z0-9_]*)\s*=\s*(.*)$`)
	gemfileLiteral        = regexp.MustCompile(`^(?:"([^"\\]*)"|'([^'\\]*)')$`)
	gemfileCall           = regexp.MustCompile(`^\s*gem(?:\s+|\s*\()`)
	gemfileNameCall       = regexp.MustCompile(`^\s*gem(?:\s+|\s*\()\s*["']((?:\\.|[^"'\\])*)["']`)
	gemfileQuotedString   = regexp.MustCompile(`["']((?:\\.|[^"'\\])*)["']`)
	gemfileOption         = regexp.MustCompile(`(?::|\b)(git|github|path|source|tag|branch|ref)\s*(?::|=>)\s*["']([^"']+)["']`)
	gemfileAnyOption      = regexp.MustCompile(`(?::[A-Za-z_][A-Za-z0-9_]*\s*=>|\b[A-Za-z_][A-Za-z0-9_]*\s*:)`)
	gemfileGroupBlock     = regexp.MustCompile(`^\s*group\s+(.+?)\s+do\s*$`)
	gemfileBlockStart     = regexp.MustCompile(`\bdo\s*(?:\|[^|]*\|)?\s*$`)
	gemfileGroupOption    = regexp.MustCompile(`\bgroups?\s*:\s*(\[[^\]]*\]|:[A-Za-z_][A-Za-z0-9_]*|["'][^"']+["'])`)
	gemfileSymbol         = regexp.MustCompile(`:([A-Za-z_][A-Za-z0-9_]*)`)
	gemfileSourceCall     = regexp.MustCompile(`^\s*source\s*(?:\(\s*)?["']([^"']+)["']`)
	gemfileOriginBlock    = regexp.MustCompile(`^\s*(git|path)\s*(?:\(\s*)?["']([^"']+)["']`)
	gemfileGemspecCall    = regexp.MustCompile(`^\s*gemspec(?:\s|\(|$)`)
	gemfileStaticCall     = regexp.MustCompile(`^\s*gem(?:\s+|\s*\()\s*["'][^"']+["']`)
	gemfileLockSpec       = regexp.MustCompile(`^\s{4}([^\s(]+)\s+\(([^)]+)\)\s*$`)
	gemfileLockDirect     = regexp.MustCompile(`^\s{2}([^\s(!]+)(?:\s+\(([^)]+)\))?!?\s*$`)
	gemfileLockAttribute  = regexp.MustCompile(`^\s{2}(remote|revision|branch|ref|tag):\s*(.+?)\s*$`)
)

type gemfileBlock struct {
	groups     []string
	origin     OriginKind
	attributes map[string]string
}

type gemfileParseResult struct {
	dependencies   []DependencyReference
	incomplete     []string
	hasGemspec     bool
	rubyConstraint string
}

func newGemfileParser(gemfileMatcherConfig) (sourceAnalyzer, error) {
	return gemfileParser{}, nil
}

func newGemfileLockParser(gemfileLockMatcherConfig) (sourceAnalyzer, error) {
	return gemfileLockParser{}, nil
}

func (gemfileParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	parsed, err := parseGemfile(path, content)
	if err != nil {
		return sourceAnalyzerResult{}, err
	}
	// Keep the runtime separate from gems when evaluating lockfile checks.
	if v := parsed.rubyConstraint; v != "" {
		parsed.dependencies = append(parsed.dependencies, DependencyReference{
			Name: "ruby", PackageType: "generic", Raw: "ruby@" + v, VersionConstraint: v,
			SourceGroup: "ruby", Scope: ScopeBuild, Relationship: RelationshipDirect,
		})
	}
	sortDependencyReferences(parsed.dependencies)
	return semanticAnalyzerResult(parsed.dependencies, parsed.incomplete), nil
}

func parseGemfile(path string, content []byte) (gemfileParseResult, error) {
	cleaned, err := stripExecutableDSLComments(path, string(content))
	if err != nil {
		return gemfileParseResult{}, err
	}

	result := gemfileParseResult{}
	dependencies := make([]DependencyReference, 0)
	seen := make(map[string]struct{})
	blockStack := make([]gemfileBlock, 0)
	globalSource := ""
	versions := make(map[string]string)

	statements, err := executableDSLStatements(path, cleaned)
	if err != nil {
		return gemfileParseResult{}, err
	}
	rubyPreamble := true
	for lineNumber, line := range statements {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if rubyPreamble && !gemfilePreambleStatement(trimmed) {
			rubyPreamble = false
			if len(blockStack) == 0 {
				result.rubyConstraint = gemfileRubyVersion(trimmed)
			}
		}
		if match := gemfileAssignment.FindStringSubmatch(trimmed); match != nil {
			delete(versions, match[1])
			if value, ok := gemfileLiteralValue(match[2]); ok && len(blockStack) == 0 {
				versions[match[1]] = value
			}
			continue
		}
		if match := gemfileSourceCall.FindStringSubmatch(line); match != nil {
			if gemfileBlockStart.MatchString(line) {
				blockStack = append(blockStack, gemfileBlock{origin: OriginRegistry, attributes: map[string]string{"source_url": match[1]}})
			} else {
				globalSource = match[1]
			}
			continue
		}
		if match := gemfileOriginBlock.FindStringSubmatch(line); match != nil && gemfileBlockStart.MatchString(line) {
			source := DependencyReference{}
			gemfileSetSource(&source, match[1], match[2])
			gemfileSetSourceOptions(&source, line)
			blockStack = append(blockStack, gemfileBlock{origin: source.OriginKind, attributes: source.Attributes})
			continue
		}
		if gemfileGemspecCall.MatchString(line) {
			result.hasGemspec = true
			continue
		}
		if match := gemfileGroupBlock.FindStringSubmatch(line); match != nil {
			groups := gemfileGroups(match[1])
			if len(groups) == 0 {
				result.incomplete = append(result.incomplete, fmt.Sprintf("Gemfile line %d has a dynamic group declaration", lineNumber+1))
			}
			blockStack = append(blockStack, gemfileBlock{groups: groups})
			continue
		}
		if trimmed == "end" {
			if len(blockStack) > 0 {
				blockStack = blockStack[:len(blockStack)-1]
			}
			continue
		}
		if gemfileBlockStart.MatchString(line) {
			blockStack = append(blockStack, gemfileBlock{})
		}
		if !gemfileCall.MatchString(line) {
			continue
		}

		nameMatch := gemfileNameCall.FindStringSubmatchIndex(line)
		if nameMatch == nil || strings.Contains(line[nameMatch[2]:nameMatch[3]], "#{") {
			result.incomplete = append(result.incomplete, fmt.Sprintf("dynamic gem declaration on line %d could not be extracted", lineNumber+1))
			continue
		}
		name := line[nameMatch[2]:nameMatch[3]]
		constraints := make([]string, 0)
		optionStart := len(line)
		if match := gemfileAnyOption.FindStringIndex(line[nameMatch[1]:]); match != nil {
			optionStart = nameMatch[1] + match[0]
		}
		arguments := strings.TrimSpace(line[nameMatch[1]:optionStart])
		if optionStart == len(line) && strings.Contains(line[:nameMatch[2]], "(") {
			arguments = strings.TrimSuffix(arguments, ")")
		}
		arguments = strings.TrimPrefix(arguments, ",")
		for _, argument := range splitTopLevel(arguments, ',') {
			value, ok := gemfileLiteralValue(argument)
			if !ok {
				value, ok = versions[argument]
			}
			if !ok {
				result.incomplete = append(result.incomplete, fmt.Sprintf("dynamic gem version on line %d could not be extracted", lineNumber+1))
				continue
			}
			constraints = append(constraints, value)
		}

		groups := flattenGemfileGroups(blockStack)
		if match := gemfileGroupOption.FindStringSubmatch(line); match != nil {
			groups = append(groups, gemfileGroups(match[1])...)
		}
		groups = uniqueSortedStrings(groups)
		sourceGroup := "default"
		if len(groups) > 0 {
			sourceGroup = strings.Join(groups, ",")
		}

		dependency := DependencyReference{
			Raw:          name,
			Name:         name,
			SourceGroup:  sourceGroup,
			Relationship: RelationshipDirect,
			Scope:        gemfileScope(groups),
		}
		if len(constraints) > 0 {
			dependency.VersionConstraint = strings.Join(constraints, ", ")
			dependency.Raw += "@" + dependency.VersionConstraint
		}
		if globalSource != "" {
			gemfileSetSource(&dependency, "source", globalSource)
		}
		for _, block := range blockStack {
			if block.origin != "" {
				dependency.OriginKind = block.origin
				dependency.Attributes = maps.Clone(block.attributes)
			}
		}
		gemfileSetSourceOptions(&dependency, line)
		key := dependency.SourceGroup + "\x00" + dependency.Raw
		dependencies = appendUniqueDependency(dependencies, seen, key, dependency)
	}

	result.dependencies = dependencies
	return result, nil
}

// Only resolve plain strings; evaluating Ruby expressions is outside this parser.
func gemfileLiteralValue(expression string) (string, bool) {
	match := gemfileLiteral.FindStringSubmatch(strings.TrimSpace(expression))
	if match == nil || strings.ContainsAny(expression, "#") {
		return "", false
	}
	return match[1] + match[2], true
}

// A declaration's source replaces the inherited source, including its Git ref.
func gemfileSetSource(dependency *DependencyReference, kind, value string) {
	switch kind {
	case "path":
		dependency.OriginKind = OriginPath
		dependency.Attributes = map[string]string{"source_path": value}
	case "git", "github":
		dependency.OriginKind = OriginGit
		if kind == "github" {
			value = strings.TrimSuffix(value, ".git")
			if !strings.Contains(value, "/") {
				value += "/" + value
			}
			value = "https://github.com/" + value + ".git"
		}
		dependency.Attributes = map[string]string{"source_url": value}
	case "source":
		dependency.OriginKind = OriginRegistry
		dependency.Attributes = map[string]string{"source_url": value}
	}
}

func gemfileSetSourceOptions(dependency *DependencyReference, line string) {
	options := gemfileOption.FindAllStringSubmatch(line, -1)
	for _, match := range options {
		switch match[1] {
		case "git", "github", "path", "source":
			gemfileSetSource(dependency, match[1], match[2])
		}
	}
	if dependency.OriginKind == OriginGit {
		for _, match := range options {
			switch match[1] {
			case "tag", "branch", "ref":
				dependency.Attributes["source_ref"] = match[2]
				dependency.Attributes["source_ref_kind"] = match[1]
			}
		}
	}
}

// Only accept a runtime directive before arbitrary Ruby code. A later
// line that looks like a directive may be inside a method or heredoc.
func gemfilePreambleStatement(line string) bool {
	if strings.ContainsAny(line, "%`") || strings.Contains(line, "<<") || strings.HasSuffix(line, "\\") {
		return false
	}
	return gemfileStaticCall.MatchString(line) || gemfileSourceCall.MatchString(line) ||
		gemfileGroupBlock.MatchString(line) || strings.HasPrefix(line, "platforms ") ||
		(strings.HasPrefix(line, "git_source(") && strings.HasSuffix(line, "}")) || line == "end"
}

func gemfileRubyVersion(line string) string {
	match := gemfileRubyCall.FindStringSubmatch(line)
	if match == nil {
		return ""
	}
	v := strings.TrimSpace(match[1][1 : len(match[1])-1])
	if !gemfileRubyConstraint.MatchString(v) {
		return ""
	}
	return v
}

func executableDSLStatements(path, content string) ([]string, error) {
	statements := make([]string, 0)
	var current strings.Builder
	depth := 0
	var quote rune
	escaped := false
	for _, line := range strings.Split(content, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" && current.Len() == 0 {
			continue
		}
		if current.Len() > 0 {
			current.WriteByte(' ')
		}
		current.WriteString(trimmed)
		for _, char := range line {
			if quote != 0 {
				if escaped {
					escaped = false
				} else if char == '\\' {
					escaped = true
				} else if char == quote {
					quote = 0
				}
				continue
			}
			if char == '"' || char == '\'' {
				quote = char
			} else if char == '(' || char == '[' {
				depth++
			} else if char == ')' || char == ']' {
				depth--
				if depth < 0 {
					return nil, fmt.Errorf("parse executable dependency file %q: unmatched closing delimiter", path)
				}
			}
		}
		if depth == 0 && !strings.HasSuffix(trimmed, ",") {
			statements = append(statements, current.String())
			current.Reset()
		}
	}
	if depth != 0 {
		return nil, fmt.Errorf("parse executable dependency file %q: unterminated delimiter", path)
	}
	if current.Len() > 0 {
		statements = append(statements, current.String())
	}
	return statements, nil
}

func gemfileGroups(value string) []string {
	groups := make([]string, 0)
	for _, match := range gemfileSymbol.FindAllStringSubmatch(value, -1) {
		groups = append(groups, match[1])
	}
	if len(groups) == 0 {
		for _, match := range gemfileQuotedString.FindAllStringSubmatch(value, -1) {
			groups = append(groups, match[1])
		}
	}
	return uniqueSortedStrings(groups)
}

func flattenGemfileGroups(stack []gemfileBlock) []string {
	groups := make([]string, 0)
	for _, level := range stack {
		groups = append(groups, level.groups...)
	}
	return groups
}

func uniqueSortedStrings(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		if value == "" {
			continue
		}
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	slices.Sort(result)
	return result
}

func gemfileScope(groups []string) DependencyScope {
	for _, group := range groups {
		if strings.Contains(strings.ToLower(group), "test") {
			return ScopeTest
		}
	}
	for _, group := range groups {
		if strings.Contains(strings.ToLower(group), "development") || strings.Contains(strings.ToLower(group), "dev") {
			return ScopeDevelopment
		}
	}
	return ScopeRuntime
}

type gemfileLockSection struct {
	kind       string
	attributes map[string]string
	specs      []DependencyReference
}

func (gemfileLockParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	lines := strings.Split(strings.ReplaceAll(string(content), "\r\n", "\n"), "\n")
	sections := make([]gemfileLockSection, 0)
	direct := make(map[string]string)
	incomplete := make([]string, 0)
	var current *gemfileLockSection
	inSpecs := false
	inDependencies := false
	recognized := false

	flush := func() {
		if current != nil {
			sections = append(sections, *current)
			current = nil
		}
	}

	for lineNumber, line := range lines {
		if line == "" {
			continue
		}
		if !strings.HasPrefix(line, " ") && !strings.HasPrefix(line, "\t") {
			switch strings.TrimSpace(line) {
			case "GEM", "GIT", "PATH":
				flush()
				current = &gemfileLockSection{kind: strings.TrimSpace(line), attributes: make(map[string]string)}
				inSpecs = false
				inDependencies = false
				recognized = true
			case "DEPENDENCIES":
				flush()
				inDependencies = true
				inSpecs = false
				recognized = true
			default:
				flush()
				inDependencies = false
				inSpecs = false
			}
			continue
		}
		if inDependencies {
			if match := gemfileLockDirect.FindStringSubmatch(line); match != nil {
				direct[match[1]] = strings.TrimSpace(match[2])
			} else if strings.TrimSpace(line) != "" {
				incomplete = append(incomplete, fmt.Sprintf("Gemfile.lock line %d has an unsupported dependency entry", lineNumber+1))
			}
			continue
		}
		if current == nil {
			continue
		}
		if strings.TrimSpace(line) == "specs:" {
			inSpecs = true
			continue
		}
		if !inSpecs {
			if match := gemfileLockAttribute.FindStringSubmatch(line); match != nil {
				current.attributes[match[1]] = match[2]
			}
			continue
		}
		if match := gemfileLockSpec.FindStringSubmatch(line); match != nil {
			dependency := DependencyReference{
				Raw:         match[1] + "@" + match[2],
				Name:        match[1],
				Version:     match[2],
				SourceGroup: current.kind,
			}
			switch current.kind {
			case "GEM":
				dependency.OriginKind = OriginRegistry
			case "GIT":
				dependency.OriginKind = OriginGit
			case "PATH":
				dependency.OriginKind = OriginPath
			}
			dependency.Attributes = gemfileLockAttributes(current.kind, current.attributes)
			// Bundler separates the platform at the first hyphen in a locked spec.
			if version, platform, ok := strings.Cut(match[2], "-"); ok && version != "" && platform != "" {
				dependency.Version = version
				ensureDependencyAttribute(&dependency, "platform", platform)
			}
			current.specs = append(current.specs, dependency)
		}
	}
	flush()

	if !recognized {
		return sourceAnalyzerResult{}, fmt.Errorf("parse Gemfile.lock %q: no recognized lockfile sections", path)
	}

	dependencies := make([]DependencyReference, 0)
	seen := make(map[string]struct{})
	foundDirect := make(map[string]struct{})
	for _, section := range sections {
		for _, dependency := range section.specs {
			if constraint, exists := direct[dependency.Name]; exists {
				dependency.Relationship = RelationshipDirect
				dependency.VersionConstraint = constraint
				foundDirect[dependency.Name] = struct{}{}
			} else {
				dependency.Relationship = RelationshipTransitive
			}
			key := dependency.SourceGroup + "\x00" + dependency.Raw
			dependencies = appendUniqueDependency(dependencies, seen, key, dependency)
		}
	}
	for name := range direct {
		if _, exists := foundDirect[name]; !exists {
			incomplete = append(incomplete, fmt.Sprintf("direct Gemfile.lock dependency %s has no resolved spec", name))
		}
	}
	sortDependencyReferences(dependencies)
	return semanticAnalyzerResult(dependencies, incomplete), nil
}

func gemfileLockAttributes(kind string, raw map[string]string) map[string]string {
	attributes := make(map[string]string)
	for key, value := range raw {
		switch {
		case kind == "PATH" && key == "remote":
			attributes["source_path"] = value
		case key == "remote":
			attributes["source_url"] = value
		case key == "revision":
			attributes["source_ref"] = value
		default:
			attributes[key] = value
		}
	}
	if len(attributes) == 0 {
		return nil
	}
	return attributes
}
