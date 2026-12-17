package analyze

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

const pythonSplitComma = "comma"

type pythonMatcherConfig struct {
	CDKConstruct *pythonCDKConstructConfig `yaml:"cdk_construct"`
	Call         *pythonCallConfig         `yaml:"call"`
}

type pythonCDKConstructConfig struct {
	Module          string                        `yaml:"module"`
	Construct       string                        `yaml:"construct"`
	KeywordArgument string                        `yaml:"keyword_argument"`
	Within          []string                      `yaml:"within"`
	Conditions      []pythonObjectConditionConfig `yaml:"conditions"`
	Extract         *pythonExtractConfig          `yaml:"extract"`
}

type pythonObjectConditionConfig struct {
	Key     string  `yaml:"key"`
	Equals  *string `yaml:"equals"`
	Present bool    `yaml:"present"`
}

type pythonExtractConfig struct {
	Key   string `yaml:"key"`
	Split string `yaml:"split"`
}

type pythonCallConfig struct {
	Module     string                      `yaml:"module"`
	Function   string                      `yaml:"function"`
	Conditions *pythonCallConditionsConfig `yaml:"conditions"`
	Extract    []pythonCallExtractConfig   `yaml:"extract"`
}

type pythonCallConditionsConfig struct {
	AllOf []pythonCallArgumentConditionConfig `yaml:"all_of"`
	AnyOf []pythonCallArgumentConditionConfig `yaml:"any_of"`
}

type pythonCallArgumentConditionConfig struct {
	Keyword string  `yaml:"keyword"`
	Equals  *string `yaml:"equals"`
	Present bool    `yaml:"present"`
}

type pythonCallExtractConfig struct {
	Keyword string `yaml:"keyword"`
	Literal string `yaml:"literal"`
}

type pythonObjectCondition struct {
	key     string
	equals  *string
	present bool
}

type pythonExtract struct {
	key   string
	split string
}

type pythonImportTable struct {
	namespaces map[string]struct{}
	named      map[string]struct{}
}

type pythonCDKConstructMatcher struct {
	module          string
	construct       string
	keywordArgument string
	within          []string
	conditions      []pythonObjectCondition
	extract         *pythonExtract
}

type pythonCallMatcher struct {
	module     string
	function   string
	conditions pythonCallConditions
	extract    []pythonCallExtract
}

type pythonCallConditions struct {
	allOf []pythonCallArgumentCondition
	anyOf []pythonCallArgumentCondition
}

type pythonCallArgumentCondition struct {
	keyword string
	equals  *string
	present bool
}

type pythonCallExtract struct {
	keyword string
	literal string
}

const (
	pythonLiteralStringList     = "string_list"
	pythonLiteralDictStringList = "dict_string_lists"
)

var pythonIdentifierRegexp = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

func newPythonMatcher(raw pythonMatcherConfig) (sourceAnalyzer, error) {
	if raw.CDKConstruct != nil && raw.Call != nil {
		return nil, fmt.Errorf("exactly one of python.cdk_construct or python.call may be configured")
	}
	if raw.CDKConstruct == nil {
		if raw.Call == nil {
			return nil, fmt.Errorf("python.cdk_construct or python.call: required")
		}
		return newPythonCallMatcher(*raw.Call)
	}

	cfg := raw.CDKConstruct
	if cfg.Module == "" {
		return nil, fmt.Errorf("python.cdk_construct.module: required")
	}
	if cfg.Construct == "" {
		return nil, fmt.Errorf("python.cdk_construct.construct: required")
	}
	if cfg.KeywordArgument == "" {
		return nil, fmt.Errorf("python.cdk_construct.keyword_argument: required")
	}
	if len(cfg.Conditions) == 0 {
		return nil, fmt.Errorf("python.cdk_construct.conditions: must contain at least one entry")
	}

	within := make([]string, 0, len(cfg.Within))
	for idx, segment := range cfg.Within {
		if segment == "" {
			return nil, fmt.Errorf("python.cdk_construct.within[%d]: required", idx)
		}
		within = append(within, segment)
	}

	conditions := make([]pythonObjectCondition, 0, len(cfg.Conditions))
	for idx, cond := range cfg.Conditions {
		if cond.Key == "" {
			return nil, fmt.Errorf("python.cdk_construct.conditions[%d].key: required", idx)
		}
		if cond.Equals == nil && !cond.Present {
			return nil, fmt.Errorf("python.cdk_construct.conditions[%d]: one of equals or present=true is required", idx)
		}
		conditions = append(conditions, pythonObjectCondition{
			key:     cond.Key,
			equals:  cond.Equals,
			present: cond.Present,
		})
	}

	var extract *pythonExtract
	if cfg.Extract != nil {
		if cfg.Extract.Key == "" {
			return nil, fmt.Errorf("python.cdk_construct.extract.key: required")
		}
		if cfg.Extract.Split != pythonSplitComma {
			return nil, fmt.Errorf("python.cdk_construct.extract.split: unsupported value %q", cfg.Extract.Split)
		}
		extract = &pythonExtract{
			key:   cfg.Extract.Key,
			split: cfg.Extract.Split,
		}
	}

	return pythonCDKConstructMatcher{
		module:          cfg.Module,
		construct:       cfg.Construct,
		keywordArgument: cfg.KeywordArgument,
		within:          within,
		conditions:      conditions,
		extract:         extract,
	}, nil
}

func newPythonCallMatcher(raw pythonCallConfig) (sourceAnalyzer, error) {
	if raw.Module == "" {
		return nil, fmt.Errorf("python.call.module: required")
	}
	if raw.Function == "" {
		return nil, fmt.Errorf("python.call.function: required")
	}
	if raw.Conditions == nil {
		return nil, fmt.Errorf("python.call.conditions: required")
	}

	conditions, err := newPythonCallConditions(*raw.Conditions)
	if err != nil {
		return nil, err
	}

	extract, err := newPythonCallExtracts(raw.Extract)
	if err != nil {
		return nil, err
	}

	return pythonCallMatcher{
		module:     raw.Module,
		function:   raw.Function,
		conditions: conditions,
		extract:    extract,
	}, nil
}

func newPythonCallConditions(raw pythonCallConditionsConfig) (pythonCallConditions, error) {
	allOf, err := newPythonCallArgumentConditions(raw.AllOf, "python.call.conditions.all_of")
	if err != nil {
		return pythonCallConditions{}, err
	}
	anyOf, err := newPythonCallArgumentConditions(raw.AnyOf, "python.call.conditions.any_of")
	if err != nil {
		return pythonCallConditions{}, err
	}
	if len(allOf) == 0 && len(anyOf) == 0 {
		return pythonCallConditions{}, fmt.Errorf("python.call.conditions: must contain at least one all_of or any_of entry")
	}
	return pythonCallConditions{allOf: allOf, anyOf: anyOf}, nil
}

func newPythonCallArgumentConditions(raw []pythonCallArgumentConditionConfig, fieldPath string) ([]pythonCallArgumentCondition, error) {
	conditions := make([]pythonCallArgumentCondition, 0, len(raw))
	for idx, cond := range raw {
		if cond.Keyword == "" {
			return nil, fmt.Errorf("%s[%d].keyword: required", fieldPath, idx)
		}
		if cond.Equals == nil && !cond.Present {
			return nil, fmt.Errorf("%s[%d]: one of equals or present=true is required", fieldPath, idx)
		}
		conditions = append(conditions, pythonCallArgumentCondition{
			keyword: cond.Keyword,
			equals:  cond.Equals,
			present: cond.Present,
		})
	}
	return conditions, nil
}

func newPythonCallExtracts(raw []pythonCallExtractConfig) ([]pythonCallExtract, error) {
	extracts := make([]pythonCallExtract, 0, len(raw))
	for idx, extract := range raw {
		if extract.Keyword == "" {
			return nil, fmt.Errorf("python.call.extract[%d].keyword: required", idx)
		}
		switch extract.Literal {
		case pythonLiteralStringList, pythonLiteralDictStringList:
		default:
			return nil, fmt.Errorf("python.call.extract[%d].literal: unsupported value %q", idx, extract.Literal)
		}
		extracts = append(extracts, pythonCallExtract{
			keyword: extract.Keyword,
			literal: extract.Literal,
		})
	}
	return extracts, nil
}

func (m pythonCDKConstructMatcher) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	source := string(content)
	imports := collectPythonImports(source, m.module, m.construct)
	if len(imports.namespaces) == 0 && len(imports.named) == 0 {
		return sourceAnalyzerResult{}, nil
	}

	callStarts := pythonConstructorCallStarts(source, imports, m.construct)
	groups := make([]DependencyGroup, 0, len(callStarts))
	dependencies := make([]DependencyReference, 0)
	var incomplete []string
	for _, start := range callStarts {
		location := pythonSourceLocation(source, start)
		args, end, ok := pythonCallArguments(source, start)
		if !ok {
			incomplete = append(incomplete, fmt.Sprintf("job at %s has unreadable arguments", location))
			continue
		}

		kwargsValue, ok := pythonKeywordArgumentValue(args, m.keywordArgument)
		if !ok {
			continue
		}
		name := ""
		if identity, ok := pythonPositionalArgumentValue(args, 1); ok {
			name, _ = resolvePythonStringValue(source, identity, start)
		}
		context := fmt.Sprintf("job %q at %s", name, location)
		if name == "" {
			context = fmt.Sprintf("job at %s", location)
		}

		objectValue, ok := resolvePythonObjectValue(source, kwargsValue, start)
		if !ok {
			incomplete = append(incomplete, context+" has unreadable default_arguments")
			continue
		}

		current := objectValue
		valid := true
		for _, segment := range m.within {
			next, ok := pythonDictValue(source, current, segment, end)
			if !ok {
				valid = false
				break
			}
			resolved, ok := resolvePythonObjectValue(source, next, end)
			if !ok {
				valid = false
				break
			}
			current = resolved
		}
		if !valid {
			incomplete = append(incomplete, context+" has unreadable nested arguments")
			continue
		}

		matched, readable := m.matchesConditions(source, current, end)
		if !readable {
			incomplete = append(incomplete, context+" has an unreadable selection condition")
			continue
		}
		if !matched {
			continue
		}

		if m.extract == nil {
			groups = append(groups, DependencyGroup{Name: name, Location: location, State: GroupMissing})
			continue
		}

		valueExpr, ok := pythonDictValue(source, current, m.extract.key, end)
		if !ok {
			incomplete = append(incomplete, context+" is missing the selected dependency declaration")
			continue
		}
		value, ok := resolvePythonStringValue(source, valueExpr, end)
		if !ok {
			incomplete = append(incomplete, context+" has an unreadable dependency declaration")
			continue
		}

		rawDependencies := splitExtractedValue(value, m.extract.split)
		group := DependencyGroup{Name: name, Location: location, State: GroupEmpty}
		for _, raw := range rawDependencies {
			dependency, err := parsePythonRequirement(raw)
			if err != nil {
				incomplete = append(incomplete, fmt.Sprintf("%s has invalid dependency %q: %v", context, raw, err))
				continue
			}
			dependency.SourceGroup = name
			group.Dependencies = append(group.Dependencies, dependency)
		}
		if len(group.Dependencies) == 0 && len(rawDependencies) > 0 {
			continue
		}
		if len(group.Dependencies) > 0 {
			group.State = GroupReady
			dependencies = append(dependencies, group.Dependencies...)
		}
		groups = append(groups, group)
	}

	if len(incomplete) > 0 {
		severity := DiagnosticError
		extraction := ExtractionFailed
		presence := PresenceUnknown
		if len(dependencies) > 0 {
			severity = DiagnosticWarning
			extraction = ExtractionPartial
			presence = PresencePresent
		}
		return sourceAnalyzerResult{
			Recognized:   true,
			Analysis:     SourceAnalysis{Presence: presence, Extraction: extraction},
			Dependencies: dependencies,
			Groups:       groups,
			Diagnostics:  []Diagnostic{{Severity: severity, Code: "python-cdk-incomplete", Message: strings.Join(incomplete, "; ")}},
		}, nil
	}
	if len(groups) == 0 {
		return sourceAnalyzerResult{}, nil
	}
	return sourceAnalyzerResult{Recognized: true, Analysis: completeAnalysis(dependencies), Dependencies: dependencies, Groups: groups}, nil
}

func (m pythonCallMatcher) isSetup() bool {
	return m.function == "setup" && (m.module == "setuptools" || m.module == "skbuild")
}

func (m pythonCallMatcher) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	return m.AnalyzeInRoot("", path, content)
}

func (m pythonCallMatcher) AnalyzeInRoot(root, path string, content []byte) (sourceAnalyzerResult, error) {
	source := string(content)
	var callStarts []int
	if m.isSetup() && m.module == "skbuild" {
		if !strings.Contains(source, "skbuild") {
			return sourceAnalyzerResult{}, nil
		}
		callStarts = pythonImportedSetupCalls(content, m.module)
	} else {
		imports := collectPythonImports(source, m.module, m.function)
		callStarts = pythonConstructorCallStarts(source, imports, m.function)
		if m.isSetup() && parenthesizedSetuptoolsImport.Match(content) {
			callStarts = append(callStarts, pythonImportedSetupCalls(content, m.module)...)
			sort.Ints(callStarts)
		}
	}
	for _, start := range callStarts {
		args, _, ok := pythonCallArguments(source, start)
		if !ok {
			continue
		}
		args = stripPythonCallComments(args)
		var options map[string][]string
		if m.isSetup() && strings.HasPrefix(strings.TrimSpace(args), "**") {
			options = pythonSetupFragments(content, start)
		}
		if m.conditions.match(source, args, start, options) {
			if len(m.extract) == 0 {
				return sourceAnalyzerResult{Recognized: true, Analysis: identifiedAnalysis()}, nil
			}
			dependencies, unresolved := m.extractWithOptions(args, source, start, options, pythonSetupFile{root, path})
			return pythonExtractionResult(dependencies, unresolved, "python-call-incomplete"), nil
		}
	}

	return sourceAnalyzerResult{}, nil
}

func (m pythonCallMatcher) extractDependencies(args, source string, start int) ([]DependencyReference, []string) {
	return m.extractWithOptions(args, source, start, nil, pythonSetupFile{})
}

func (m pythonCallMatcher) extractWithOptions(args, source string, start int, options map[string][]string, file pythonSetupFile) ([]DependencyReference, []string) {
	var fragments map[string][]string
	var dependencies []DependencyReference
	var unresolved []string
	for _, argument := range splitTopLevel(args, ',') {
		if strings.HasPrefix(strings.TrimSpace(argument), "**") {
			unresolved = append(unresolved, "install_requires, extras_require, setup_requires or tests_require may be supplied by unsupported **kwargs")
		}
	}
	setup := m.isSetup()
	var bindings *pythonCollectionBindings
	getBindings := func() *pythonCollectionBindings {
		if bindings == nil {
			extrasName := ""
			if setup {
				extrasName, _ = pythonKeywordArgumentValue(args, "extras_require")
			}
			bindings = readPythonCollectionBindings(source, start, extrasName, setup)
		}
		return bindings
	}
	resolve := func(value string) string {
		name := strings.TrimSpace(value)
		if !pythonIdentifierRegexp.MatchString(name) {
			return value
		}
		return getBindings().resolve(name)
	}
	var formatted []string
	readList := func(value string) ([]string, bool) {
		if setup {
			return pythonListItems(value, &formatted)
		}
		return pythonStringListLiteral(value)
	}
	readSequence := func(value string) ([]string, bool) {
		expr := strings.TrimSpace(value)
		if setup && strings.HasPrefix(expr, "list(") && strings.HasSuffix(expr, ")") {
			return getBindings().listItems(expr[5 : len(expr)-1])
		}
		if setup && strings.HasPrefix(expr, "(") {
			if end, ok := pythonMatchingDelimiter(expr, 0, '(', ')'); !ok || end != len(expr)-1 {
				return nil, false
			}
			inner := expr[1 : len(expr)-1]
			if strings.TrimSpace(inner) == "" || topLevelRuneIndex(inner, ',') >= 0 {
				return readList("[" + inner + "]")
			}
			return nil, false
		}
		return readList(expr)
	}
	seen := make(map[string]struct{})
	for _, extract := range m.extract {
		formatted = nil
		value, ok := pythonKeywordArgumentValue(args, extract.keyword)
		if !ok {
			for _, raw := range options[extract.keyword] {
				dep := m.dependencyReference(extract.keyword, raw)
				dependencies = appendUniqueDependency(dependencies, seen, dep.SourceGroup+"\x00"+raw, dep)
			}
			continue
		}

		var extracted []string
		var complete bool
		switch extract.literal {
		case pythonLiteralStringList:
			extracted, complete = readSequence(resolve(value))
		case pythonLiteralDictStringList:
			readValue := pythonStringListLiteral
			if setup && extract.keyword == "extras_require" {
				inline := strings.HasPrefix(value, "{")
				readValue = func(value string) ([]string, bool) {
					// A stored dictionary may have captured an earlier binding.
					if !inline && strings.HasPrefix(strings.TrimSpace(value), "list(") {
						return nil, false
					}
					if _, ok := pythonDependencyStringLiteral(value); ok {
						return pythonExtraRequirements(value)
					}
					return readSequence(value)
				}
				if pythonIdentifierRegexp.MatchString(value) && resolve(value) == "" && (bindings.updatedExtrasOK || len(bindings.updatedExtras) > 0) {
					extracted, complete = bindings.updatedExtras, bindings.updatedExtrasOK
					break
				}
				if tail, ok := strings.CutPrefix(value, "dict"); ok && strings.HasPrefix(strings.TrimSpace(tail), "(") {
					extracted, complete = pythonDictCallExtras([]byte(source), start, resolve)
					break
				}
			}
			extracted, complete = pythonDictStringListsLiteral(resolve(value), resolve, readValue)
		}
		if !complete {
			if setup && ((extract.keyword == "install_requires" && extract.literal == pythonLiteralStringList) || (extract.literal == pythonLiteralDictStringList && extract.keyword == "extras_require")) {
				if fragments == nil {
					fragments = file.fragments([]byte(source), start)
				}
				extracted = append(extracted, fragments[extract.keyword]...)
			}
			if setup && extract.keyword == "install_requires" && strings.Contains(source, "deps_list") {
				extracted = append(extracted, getBindings().tableInstall...)
			}
			if setup && strings.Contains(value, "list(") {
				extracted = append(extracted, getBindings().setRequirements[extract.keyword]...)
			}
			unresolved = append(unresolved, extract.keyword+" contains an unsupported expression; only literal dependency strings are extracted")
		}

		for _, expr := range formatted {
			if base := pythonFormattedRequirement(expr); base != "" {
				dep := m.dependencyReference(extract.keyword, base)
				if dep.Name != "" {
					dep.Raw = expr
					dependencies = appendUniqueDependency(dependencies, seen, dep.SourceGroup+"\x00"+expr, dep)
				}
			}
		}
		for _, raw := range extracted {
			dep := m.dependencyReference(extract.keyword, raw)
			key := dep.SourceGroup + "\x00" + raw
			dependencies = appendUniqueDependency(dependencies, seen, key, dep)
		}
	}
	return dependencies, unresolved
}

func (m pythonCallMatcher) dependencyReference(keyword, raw string) DependencyReference {
	dep := DependencyReference{Raw: raw}
	if !m.isSetup() {
		return dep
	}
	switch keyword {
	case "setup_requires":
		dep.Scope = ScopeBuild
	case "tests_require":
		dep.Scope = ScopeTest
	case "install_requires", "extras_require":
	default:
		return dep
	}
	if dep.Scope != "" {
		dep.SourceGroup = keyword
		dep.Relationship = RelationshipDirect
	}
	if parsed, err := parsePythonRequirement(raw); err == nil {
		dep.Name = parsed.Name
		dep.VersionConstraint = parsed.VersionConstraint
		dep.Attributes = parsed.Attributes
	}
	return dep
}

func pythonExtractionResult(dependencies []DependencyReference, incomplete []string, code string) sourceAnalyzerResult {
	result := sourceAnalyzerResult{Recognized: true, Analysis: completeAnalysis(dependencies), Dependencies: dependencies}
	if len(incomplete) == 0 {
		return result
	}
	severity := DiagnosticError
	result.Analysis = failedAnalysis()
	if len(dependencies) > 0 {
		severity = DiagnosticWarning
		result.Analysis = SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionPartial}
	}
	result.Diagnostics = diagnosticsFromMessages(severity, code, incomplete)
	return result
}

func (m pythonCDKConstructMatcher) matchesConditions(source string, objectExpr string, before int) (bool, bool) {
	for _, cond := range m.conditions {
		valueExpr, ok := pythonDictValue(source, objectExpr, cond.key, before)
		if !ok {
			return false, true
		}
		if cond.present {
			continue
		}
		value, ok := resolvePythonStringValue(source, valueExpr, before)
		if !ok {
			return false, false
		}
		if value != *cond.equals {
			return false, true
		}
	}
	return true, true
}

func (c pythonCallConditions) match(source string, args string, before int, options map[string][]string) bool {
	matches := func(condition pythonCallArgumentCondition) bool {
		return condition.present && len(options[condition.keyword]) > 0 || condition.match(source, args, before)
	}
	if len(c.allOf) > 0 {
		for _, condition := range c.allOf {
			if !matches(condition) {
				return false
			}
		}
	}
	if len(c.anyOf) > 0 {
		for _, condition := range c.anyOf {
			if matches(condition) {
				return true
			}
		}
		return false
	}
	return true
}

func (c pythonCallArgumentCondition) match(source string, args string, before int) bool {
	value, ok := pythonKeywordArgumentValue(args, c.keyword)
	if !ok {
		return false
	}
	if c.present {
		return true
	}
	resolved, ok := resolvePythonStringValue(source, value, before)
	if !ok {
		return false
	}
	return resolved == *c.equals
}

func collectPythonImports(source string, module string, construct string) pythonImportTable {
	table := pythonImportTable{
		namespaces: make(map[string]struct{}),
		named:      make(map[string]struct{}),
	}

	lines := strings.Split(source, "\n")
	moduleParts := strings.Split(module, ".")
	parentModule := strings.Join(moduleParts[:max(len(moduleParts)-1, 0)], ".")
	moduleLeaf := moduleParts[len(moduleParts)-1]

	for _, line := range lines {
		trimmed := strings.TrimSpace(stripPythonLineComment(line))
		if trimmed == "" {
			continue
		}

		switch {
		case strings.HasPrefix(trimmed, "import "):
			fields := strings.Fields(trimmed)
			if len(fields) >= 2 && fields[1] == module {
				if len(fields) >= 4 && fields[2] == "as" {
					table.namespaces[fields[3]] = struct{}{}
				} else {
					table.namespaces[module] = struct{}{}
				}
			}
		case strings.HasPrefix(trimmed, "from "):
			parts := strings.SplitN(trimmed, " import ", 2)
			if len(parts) != 2 {
				continue
			}
			fromModule := strings.TrimSpace(strings.TrimPrefix(parts[0], "from "))
			for _, entry := range strings.Split(parts[1], ",") {
				fields := strings.Fields(entry)
				if len(fields) == 0 {
					continue
				}
				name, alias := fields[0], fields[0]
				if len(fields) == 3 && fields[1] == "as" {
					alias = fields[2]
				} else if len(fields) != 1 {
					continue
				}
				if fromModule == module && name == construct {
					table.named[alias] = struct{}{}
				}
				if parentModule != "" && fromModule == parentModule && name == moduleLeaf {
					table.namespaces[alias] = struct{}{}
				}
			}
		}
	}

	return table
}

func pythonConstructorCallStarts(source string, imports pythonImportTable, construct string) []int {
	starts := make([]int, 0)
	seen := make(map[int]struct{})

	for namespace := range imports.namespaces {
		pattern := namespace + "." + construct + "("
		for idx := strings.Index(source, pattern); idx >= 0; {
			start := idx + len(namespace) + 1 + len(construct)
			if _, ok := seen[start]; !ok {
				seen[start] = struct{}{}
				starts = append(starts, start)
			}
			next := strings.Index(source[idx+len(pattern):], pattern)
			if next < 0 {
				break
			}
			idx += len(pattern) + next
		}
	}
	for named := range imports.named {
		pattern := named + "("
		for idx := strings.Index(source, pattern); idx >= 0; {
			if idx > 0 && isPythonIdentifierByte(source[idx-1]) {
				next := strings.Index(source[idx+len(pattern):], pattern)
				if next < 0 {
					break
				}
				idx += len(pattern) + next
				continue
			}
			start := idx + len(named)
			if _, ok := seen[start]; !ok {
				seen[start] = struct{}{}
				starts = append(starts, start)
			}
			next := strings.Index(source[idx+len(pattern):], pattern)
			if next < 0 {
				break
			}
			idx += len(pattern) + next
		}
	}

	sort.Ints(starts)
	return starts
}

func pythonCallArguments(source string, start int) (string, int, bool) {
	if start < 0 || start >= len(source) || source[start] != '(' {
		return "", 0, false
	}
	end, ok := pythonMatchingDelimiter(source, start, '(', ')')
	if !ok {
		return "", 0, false
	}
	return source[start+1 : end], end, true
}

func pythonKeywordArgumentValue(args string, name string) (string, bool) {
	for _, part := range splitTopLevel(args, ',') {
		idx := topLevelAssignmentIndex(part)
		if idx < 0 {
			continue
		}
		key := strings.TrimSpace(part[:idx])
		if key != name {
			continue
		}
		value := strings.TrimSpace(part[idx+1:])
		if value == "" {
			return "", false
		}
		return value, true
	}
	return "", false
}

func pythonPositionalArgumentValue(args string, index int) (string, bool) {
	position := 0
	for _, part := range splitTopLevel(args, ',') {
		value := strings.TrimSpace(part)
		if value == "" || topLevelAssignmentIndex(value) >= 0 {
			continue
		}
		if position == index {
			return value, true
		}
		position++
	}
	return "", false
}

func pythonSourceLocation(source string, offset int) string {
	line, column := 1, 1
	for index := 0; index < offset && index < len(source); index++ {
		if source[index] == '\n' {
			line, column = line+1, 1
		} else {
			column++
		}
	}
	return fmt.Sprintf("line-%d-column-%d", line, column)
}

func resolvePythonObjectValue(source string, expr string, before int) (string, bool) {
	value := strings.TrimSpace(expr)
	if value == "" {
		return "", false
	}
	if value[0] == '{' {
		end, ok := pythonMatchingDelimiter(value, 0, '{', '}')
		if !ok {
			return "", false
		}
		return value[:end+1], true
	}
	if !pythonIdentifierRegexp.MatchString(value) {
		return "", false
	}
	assigned, ok := findPythonAssignment(source, value, before)
	if !ok {
		return "", false
	}
	return resolvePythonObjectValue(source, assigned, before)
}

func pythonDictValue(source string, dictExpr string, key string, before int) (string, bool) {
	value := strings.TrimSpace(dictExpr)
	if value == "" || value[0] != '{' {
		return "", false
	}
	end, ok := pythonMatchingDelimiter(value, 0, '{', '}')
	if !ok {
		return "", false
	}
	body := value[1:end]
	for _, part := range splitTopLevel(body, ',') {
		idx := topLevelColonIndex(part)
		if idx < 0 {
			continue
		}
		rawKey := strings.TrimSpace(part[:idx])
		resolvedKey, ok := resolvePythonStringValue(source, rawKey, before)
		if !ok || resolvedKey != key {
			continue
		}
		rawValue := strings.TrimSpace(part[idx+1:])
		if rawValue == "" {
			return "", false
		}
		return rawValue, true
	}
	return "", false
}

func resolvePythonStringValue(source string, expr string, before int) (string, bool) {
	value := strings.TrimSpace(expr)
	if value == "" {
		return "", false
	}

	if unquoted, ok := unquotePythonString(value); ok {
		return unquoted, true
	}
	if !pythonIdentifierRegexp.MatchString(value) {
		return "", false
	}

	assigned, ok := findPythonAssignment(source, value, before)
	if !ok {
		return "", false
	}
	return resolvePythonStringValue(source, assigned, before)
}

func pythonStringListLiteral(expr string) ([]string, bool) {
	return pythonListItems(expr, nil)
}

func pythonListItems(expr string, expressions *[]string) ([]string, bool) {
	value := strings.TrimSpace(expr)
	if value == "" || value[0] != '[' {
		return nil, false
	}
	end, ok := pythonMatchingDelimiter(value, 0, '[', ']')
	if !ok || end != len(value)-1 {
		return nil, false
	}

	items := splitTopLevel(value[1:end], ',')
	result := make([]string, 0, len(items))
	complete := true
	for _, item := range items {
		resolved, ok := pythonDependencyStringLiteral(item)
		if !ok {
			if expressions != nil {
				*expressions = append(*expressions, strings.TrimSpace(item))
			}
			complete = false
			continue
		}
		result = append(result, resolved)
	}
	return result, complete
}

func pythonExtraRequirements(expr string) ([]string, bool) {
	raw, ok := pythonDependencyStringLiteral(expr)
	if !ok {
		return pythonStringListLiteral(expr)
	}
	// Escapes can encode multiple requirement lines.
	if strings.ContainsAny(raw, "\\\r\n") {
		return nil, false
	}
	if strings.TrimSpace(raw) == "" {
		return nil, true
	}
	if _, err := parsePythonRequirement(raw); err != nil {
		return nil, false
	}
	return []string{raw}, true
}

func pythonDictStringListsLiteral(expr string, resolve func(string) string, readValue func(string) ([]string, bool)) ([]string, bool) {
	value := strings.TrimSpace(expr)
	if value == "" || value[0] != '{' {
		return nil, false
	}
	end, ok := pythonMatchingDelimiter(value, 0, '{', '}')
	if !ok || end != len(value)-1 {
		return nil, false
	}

	parts := splitTopLevel(value[1:end], ',')
	result := make([]string, 0)
	complete := true
	for _, part := range parts {
		idx := topLevelColonIndex(part)
		if idx < 0 {
			complete = false
			continue
		}
		key := strings.TrimSpace(part[:idx])
		if _, ok := pythonDependencyStringLiteral(key); !ok {
			complete = false
			continue
		}
		items, readable := readValue(resolve(part[idx+1:]))
		if !readable {
			complete = false
		}
		result = append(result, items...)
	}
	return result, complete
}

func stripPythonCallComments(args string) string {
	clean := []byte(args)
	for index := 0; index < len(args); index++ {
		switch args[index] {
		case '\'', '"':
			end, ok := pythonStringEnd(args, index)
			if !ok {
				return string(clean)
			}
			index = end
		case '#':
			for index < len(args) && args[index] != '\n' {
				clean[index] = ' '
				index++
			}
		}
	}
	return string(clean)
}

func pythonDependencyStringLiteral(expr string) (string, bool) {
	value := strings.TrimSpace(expr)
	if value == "" || strings.ContainsRune("bBfF", rune(value[0])) {
		return "", false
	}
	end, ok := pythonStringEnd(value, 0)
	if !ok || end != len(value)-1 {
		return "", false
	}
	return unquotePythonString(value)
}

func findPythonAssignment(source string, name string, before int) (string, bool) {
	pattern := regexp.MustCompile(`(?m)^[ \t]*` + regexp.QuoteMeta(name) + `[ \t]*=`)
	matches := pattern.FindAllStringIndex(source[:before], -1)
	for idx := len(matches) - 1; idx >= 0; idx-- {
		start := matches[idx][1]
		start = skipPythonWhitespace(source, start)
		if start >= before {
			continue
		}
		if expr, ok := pythonExpressionAt(source, start); ok {
			return expr, true
		}
	}
	return "", false
}

func pythonExpressionAt(source string, start int) (string, bool) {
	if start < 0 || start >= len(source) {
		return "", false
	}
	switch source[start] {
	case '{':
		end, ok := pythonMatchingDelimiter(source, start, '{', '}')
		if !ok {
			return "", false
		}
		return source[start : end+1], true
	case '\'', '"':
		end, ok := pythonStringEnd(source, start)
		if !ok {
			return "", false
		}
		return source[start : end+1], true
	default:
		if isPythonStringPrefix(source, start) {
			end, ok := pythonStringEnd(source, start+1)
			if !ok {
				return "", false
			}
			return source[start : end+1], true
		}
		end := start
		for end < len(source) && source[end] != '\n' && source[end] != '\r' {
			end++
		}
		return strings.TrimSpace(source[start:end]), true
	}
}

func pythonMatchingDelimiter(source string, start int, open byte, close byte) (int, bool) {
	depth := 0
	for i := start; i < len(source); i++ {
		switch source[i] {
		case '\'', '"':
			end, ok := pythonStringEnd(source, i)
			if !ok {
				return 0, false
			}
			i = end
		case '#':
			i = pythonLineEnd(source, i)
		case open:
			depth++
		case close:
			depth--
			if depth == 0 {
				return i, true
			}
		}
	}
	return 0, false
}

func pythonStringEnd(source string, start int) (int, bool) {
	quoteIdx := start
	if isPythonStringPrefix(source, start) {
		quoteIdx++
	}
	if quoteIdx >= len(source) {
		return 0, false
	}
	quote := source[quoteIdx]
	if quote != '\'' && quote != '"' {
		return 0, false
	}
	for i := quoteIdx + 1; i < len(source); i++ {
		if source[i] == '\\' {
			i++
			continue
		}
		if source[i] == quote {
			return i, true
		}
	}
	return 0, false
}

func pythonLineEnd(source string, start int) int {
	for i := start; i < len(source); i++ {
		if source[i] == '\n' {
			return i
		}
	}
	return len(source) - 1
}

func splitTopLevel(value string, sep rune) []string {
	parts := make([]string, 0)
	start := 0
	depthParen := 0
	depthBrace := 0
	depthBracket := 0

	for i := 0; i < len(value); i++ {
		switch value[i] {
		case '\'', '"':
			end, ok := pythonStringEnd(value, i)
			if !ok {
				return []string{value}
			}
			i = end
		case '#':
			i = pythonLineEnd(value, i)
		case '(':
			depthParen++
		case ')':
			depthParen--
		case '{':
			depthBrace++
		case '}':
			depthBrace--
		case '[':
			depthBracket++
		case ']':
			depthBracket--
		default:
			if rune(value[i]) == sep && depthParen == 0 && depthBrace == 0 && depthBracket == 0 {
				parts = append(parts, strings.TrimSpace(value[start:i]))
				start = i + 1
			}
		}
	}
	parts = append(parts, strings.TrimSpace(value[start:]))

	filtered := make([]string, 0, len(parts))
	for _, part := range parts {
		if part != "" {
			filtered = append(filtered, part)
		}
	}
	return filtered
}

func topLevelAssignmentIndex(value string) int {
	return topLevelRuneIndex(value, '=')
}

func topLevelColonIndex(value string) int {
	return topLevelRuneIndex(value, ':')
}

func topLevelRuneIndex(value string, needle byte) int {
	depthParen := 0
	depthBrace := 0
	depthBracket := 0
	for i := 0; i < len(value); i++ {
		switch value[i] {
		case '\'', '"':
			end, ok := pythonStringEnd(value, i)
			if !ok {
				return -1
			}
			i = end
		case '#':
			i = pythonLineEnd(value, i)
		case '(':
			depthParen++
		case ')':
			depthParen--
		case '{':
			depthBrace++
		case '}':
			depthBrace--
		case '[':
			depthBracket++
		case ']':
			depthBracket--
		default:
			if value[i] == needle && depthParen == 0 && depthBrace == 0 && depthBracket == 0 {
				return i
			}
		}
	}
	return -1
}

func unquotePythonString(value string) (string, bool) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", false
	}
	start := 0
	if isPythonStringPrefix(trimmed, 0) {
		start = 1
	}
	if start >= len(trimmed) {
		return "", false
	}
	quote := trimmed[start]
	if quote != '\'' && quote != '"' {
		return "", false
	}
	if len(trimmed) < start+2 || trimmed[len(trimmed)-1] != quote {
		return "", false
	}
	body := trimmed[start+1 : len(trimmed)-1]
	body = strings.ReplaceAll(body, `\\`, `\`)
	if quote == '\'' {
		body = strings.ReplaceAll(body, `\'`, `'`)
	} else {
		body = strings.ReplaceAll(body, `\"`, `"`)
	}
	return body, true
}

func isPythonStringPrefix(source string, idx int) bool {
	if idx < 0 || idx >= len(source) {
		return false
	}
	if idx+1 >= len(source) {
		return false
	}
	prefix := unicode.ToLower(rune(source[idx]))
	return strings.ContainsRune("rubf", prefix) && (source[idx+1] == '\'' || source[idx+1] == '"')
}

func isPythonIdentifierByte(ch byte) bool {
	return ch == '_' || ('0' <= ch && ch <= '9') || ('A' <= ch && ch <= 'Z') || ('a' <= ch && ch <= 'z')
}

func skipPythonWhitespace(source string, idx int) int {
	for idx < len(source) && (source[idx] == ' ' || source[idx] == '\t' || source[idx] == '\n' || source[idx] == '\r') {
		idx++
	}
	return idx
}

func stripPythonLineComment(line string) string {
	for idx := 0; idx < len(line); idx++ {
		switch line[idx] {
		case '\'', '"':
			end, ok := pythonStringEnd(line, idx)
			if !ok {
				return line
			}
			idx = end
		case '#':
			return line[:idx]
		}
	}
	return line
}
