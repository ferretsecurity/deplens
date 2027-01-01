package analyze

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/git-pkgs/vers"
)

type pythonPyprojectParserConfig struct{}

type pythonPyprojectParser struct {
	static      tomlQueryParser
	development []tomlQuery
}

func newPythonPyprojectParser(pythonPyprojectParserConfig) (sourceAnalyzer, error) {
	queries := make([]tomlQuery, 0, 7)
	for _, path := range []string{
		"build-system.requires[]",
		"project.dependencies[]",
		"project.optional-dependencies.*[]",
		"dependency-groups.*[]",
		poetryMainGroup,
		"tool.poetry.group.*.dependencies",
		poetryLegacyGroup,
	} {
		query, err := compileTOMLQuery(path)
		if err != nil {
			return nil, err
		}
		if path == poetryLegacyGroup {
			query.poetry = true
		}
		queries = append(queries, query)
	}
	parser := pythonPyprojectParser{static: tomlQueryParser{queries: queries}}
	for _, path := range []string{
		"tool.uv.dev-dependencies",
		"tool.pdm.dev-dependencies.*",
		"tool.hatch.envs.*.dependencies",
		"tool.hatch.envs.*.extra-dependencies",
	} {
		query, err := compileTOMLQuery(path)
		if err != nil {
			return nil, err
		}
		parser.development = append(parser.development, query)
	}
	return parser, nil
}

func (p pythonPyprojectParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	return p.AnalyzeInRoot(scanRoot{path: filepath.Dir(path)}, path, content)
}

func (p pythonPyprojectParser) AnalyzeInRoot(scan scanRoot, path string, content []byte) (sourceAnalyzerResult, error) {
	var document map[string]any
	if err := toml.Unmarshal(content, &document); err != nil {
		return sourceAnalyzerResult{}, fmt.Errorf("parse toml file %q: %w", path, err)
	}
	var dependencies []DependencyReference
	var incomplete []string
	for _, query := range p.static.queries {
		if query.segments[0].key == "dependency-groups" {
			groupDependencies, messages := pyprojectDependencyGroups(document["dependency-groups"], query)
			dependencies = append(dependencies, groupDependencies...)
			incomplete = append(incomplete, messages...)
			continue
		}
		nodes := evalTOMLQuery([]tomlMatchedValue{{value: document}}, query)
		dependencies = append(dependencies, extractTOMLDependencies(nodes, query, func(dependency *DependencyReference, key string, value any) {
			parsePoetryDeclaration(dependency, key, value, document)
		})...)
	}
	result := sourceAnalyzerResult{Dependencies: dependencies}
	for _, query := range p.development {
		for _, node := range evalTOMLQuery([]tomlMatchedValue{{value: document}}, query) {
			entries, ok := node.value.([]any)
			if !ok {
				incomplete = append(incomplete, node.sourceGroup+" must be an array of requirements")
				continue
			}
			for index, value := range entries {
				dep, err := parseDevelopmentRequirement(value)
				if err != nil {
					incomplete = append(incomplete, fmt.Sprintf("%s[%d]: %v", node.sourceGroup, index, err))
					continue
				}
				dep.Scope = ScopeDevelopment
				dep.SourceGroup = node.sourceGroup
				result.Dependencies = append(result.Dependencies, dep)
			}
		}
	}
	addRuntime := func(group, constraint string) {
		result.Dependencies = append(result.Dependencies, DependencyReference{
			PackageType: "generic", Raw: constraint, Name: "python", VersionConstraint: constraint,
			SourceGroup: group, Relationship: RelationshipDirect, Scope: ScopeRuntime,
		})
	}
	requirement := pyprojectValue(document, "project", "requires-python")
	if requirement != nil {
		constraint, _ := requirement.(string)
		constraint = strings.TrimSpace(constraint)
		if !validPythonVersionSpecifiers(constraint) {
			incomplete = append(incomplete, "project.requires-python must be a Python version constraint")
		} else {
			addRuntime("project.requires-python", constraint)
		}
	}
	poetryRuntime := pyprojectValue(document, "tool", "poetry", "dependencies", "python")
	if poetryRuntime != nil {
		constraint, _ := poetryRuntime.(string)
		constraint = strings.TrimSpace(constraint)
		if _, valid := parsePoetryConstraint(constraint); !valid {
			incomplete = append(incomplete, "tool.poetry.dependencies.python must be a Poetry version constraint")
		} else {
			addRuntime(poetryMainGroup+".python", constraint)
		}
	}
	dynamic := pyprojectValue(document, "project", "dynamic")
	fields, ok := dynamic.([]any)
	if dynamic != nil && !ok {
		incomplete = append(incomplete, "project.dynamic must be a list of field names")
	}
	declared := make(map[string]bool)
	for _, field := range fields {
		name, ok := field.(string)
		if !ok {
			incomplete = append(incomplete, "project.dynamic must contain only field names")
			continue
		}
		declared[name] = true
	}
	for _, field := range []string{"dependencies", "optional-dependencies"} {
		if !declared[field] {
			continue
		}
		if pyprojectValue(document, "project", field) != nil {
			incomplete = append(incomplete, "project."+field+" is declared both statically and dynamically")
		}
		directive := pyprojectValue(document, "tool", "setuptools", "dynamic", field)
		if field == "dependencies" {
			dependencies, messages := readSetuptoolsDependencyFiles(scan, path, directive, "project.dependencies")
			result.Dependencies = append(result.Dependencies, dependencies...)
			incomplete = append(incomplete, messages...)
			continue
		}
		extras, ok := directive.(map[string]any)
		if !ok {
			incomplete = append(incomplete, "project.optional-dependencies is dynamic without readable setuptools file declarations")
			continue
		}
		names := make([]string, 0, len(extras))
		for name := range extras {
			names = append(names, name)
		}
		slices.Sort(names)
		for _, name := range names {
			dependencies, messages := readSetuptoolsDependencyFiles(scan, path, extras[name], "project.optional-dependencies."+name)
			result.Dependencies = append(result.Dependencies, dependencies...)
			incomplete = append(incomplete, messages...)
		}
	}
	if declared["requires-python"] {
		incomplete = append(incomplete, "dynamic project.requires-python cannot be resolved statically")
	}
	if pixi, ok := pyprojectValue(document, "tool", "pixi").(map[string]any); ok {
		deps, messages := pixiDependencies(pixi, "tool.pixi")
		result.Dependencies = append(result.Dependencies, deps...)
		incomplete = append(incomplete, messages...)
	}
	if len(result.Dependencies) > 0 || declared["dependencies"] || declared["optional-dependencies"] || len(incomplete) > 0 {
		return pythonExtractionResult(result.Dependencies, incomplete, "python-pyproject-incomplete"), nil
	}
	return result, nil
}

var pythonVersionSpecifierPattern = regexp.MustCompile(`^(===|==|!=|~=|<=|>=|<|>)\s*([^,;\s]+)$`)
var pythonCompatibleReleasePattern = regexp.MustCompile(`(?i)^v?(?:[0-9]+!)?[0-9]+\.[0-9]+`)

func validPythonVersionSpecifiers(constraint string) bool {
	for clause := range strings.SplitSeq(constraint, ",") {
		parts := pythonVersionSpecifierPattern.FindStringSubmatch(strings.TrimSpace(clause))
		if parts == nil {
			return false
		}
		operator, version := parts[1], parts[2]
		// Arbitrary equality deliberately permits non-PEP 440 versions.
		if operator == "===" {
			if strings.ContainsAny(version, "(){}") {
				return false
			}
			continue
		}
		if (operator == "==" || operator == "!=") && strings.HasSuffix(version, ".*") {
			if _, err := vers.ParseNative(clause, "pypi"); err != nil {
				return false
			}
			continue
		}
		if !vers.ValidWithScheme(version, "pypi") {
			return false
		}
		if operator != "==" && operator != "!=" && strings.Contains(version, "+") {
			return false
		}
		if operator == "~=" && !pythonCompatibleReleasePattern.MatchString(version) {
			return false
		}
	}
	return true
}

func pyprojectValue(document map[string]any, path ...string) any {
	var value any = document
	for _, key := range path {
		table, ok := value.(map[string]any)
		if !ok {
			return nil
		}
		value = table[key]
	}
	return value
}

func readSetuptoolsDependencyFiles(scan scanRoot, manifest string, directive any, group string) ([]DependencyReference, []string) {
	table, ok := directive.(map[string]any)
	if !ok || len(table) != 1 {
		return nil, []string{group + " is dynamic without a supported setuptools file declaration"}
	}
	var files []string
	switch value := table["file"].(type) {
	case string:
		files = append(files, value)
	case []any:
		for _, item := range value {
			file, ok := item.(string)
			if !ok {
				return nil, []string{group + " setuptools file list must contain only paths"}
			}
			files = append(files, file)
		}
	}
	if len(files) == 0 {
		return nil, []string{group + " requires a non-empty setuptools file declaration"}
	}
	root, err := os.OpenRoot(scan.path)
	if err != nil {
		return nil, []string{fmt.Sprintf("%s cannot open scan root: %v", group, err)}
	}
	defer root.Close()
	manifestDir, err := filepath.Rel(scan.path, filepath.Dir(manifest))
	if err != nil {
		return nil, []string{fmt.Sprintf("%s cannot locate manifest in scan root: %v", group, err)}
	}
	var dependencies []DependencyReference
	var incomplete []string
	for _, file := range files {
		if strings.TrimSpace(file) == "" || filepath.IsAbs(file) {
			incomplete = append(incomplete, fmt.Sprintf("%s has invalid relative file path %q", group, file))
			continue
		}
		relative := manifestDir + string(filepath.Separator) + file
		content, err := scan.read(root, relative)
		if err != nil {
			incomplete = append(incomplete, fmt.Sprintf("%s cannot read setuptools file %q within scan root: %v", group, file, err))
			continue
		}
		for lineNumber, line := range strings.Split(string(content), "\n") {
			raw := strings.TrimSpace(stripPythonLineComment(line))
			if raw == "" {
				continue
			}
			dependency, err := parsePythonRequirement(raw)
			if err != nil {
				incomplete = append(incomplete, fmt.Sprintf("%s file %q line %d: %v", group, file, lineNumber+1, err))
				continue
			}
			dependency.SourceGroup = group
			dependencies = append(dependencies, dependency)
		}
	}
	return dependencies, incomplete
}

// Keep direct PEP 508 references as written, including Hatch root paths.
// Reading an environment declaration never requires expanding its variables.
func parseDevelopmentRequirement(value any) (DependencyReference, error) {
	raw, _ := value.(string)
	raw = strings.TrimSpace(raw)
	dep, err := parsePythonRequirement(raw)
	if err == nil && dep.VersionConstraint != "" && !validPythonVersionSpecifiers(dep.VersionConstraint) {
		return DependencyReference{}, fmt.Errorf("invalid Python version constraint")
	}
	if err == nil || !strings.Contains(raw, "@") {
		return dep, err
	}
	parsed := parsePEP508Dep(raw)
	if parsed.name == "" || parsed.originKind == "" || !pythonRequirementPattern.MatchString(parsed.name) {
		return dep, err
	}
	if marker := parsed.attributes["marker"]; marker != "" && validatePEP508Marker(marker) != nil {
		return dep, err
	}
	return DependencyReference{PackageType: "pypi", Raw: raw, Name: parsed.name, OriginKind: parsed.originKind, Attributes: parsed.attributes, Relationship: RelationshipDirect}, nil
}

const maxPythonGroupExpansionSteps = 10000

var pythonGroupNameSeparators = regexp.MustCompile(`[-_.]+`)

// Expand each group's includes in place, retaining the group that declared each
// requirement as provenance. Only comparison names are normalized.
func pyprojectDependencyGroups(value any, query tomlQuery) ([]DependencyReference, []string) {
	if value == nil {
		return nil, nil
	}
	groups, ok := value.(map[string]any)
	if !ok {
		return nil, []string{"dependency-groups must be a table"}
	}
	names := slices.Sorted(maps.Keys(groups))
	var incomplete []string
	normalized := make(map[string][]string)
	for _, name := range names {
		key := pythonGroupNameSeparators.ReplaceAllString(strings.ToLower(name), "-")
		if len(normalized[key]) > 0 {
			incomplete = append(incomplete, fmt.Sprintf("dependency-groups has duplicate normalized name %q", key))
		}
		normalized[key] = append(normalized[key], name)
	}
	var dependencies []DependencyReference
	active := make(map[string]bool)
	// Only charge included groups. A large expansion must never hide direct requirements.
	steps := 0
	takeStep := func() bool {
		steps++
		if steps == maxPythonGroupExpansionSteps+1 {
			incomplete = append(incomplete, fmt.Sprintf("dependency-groups expansion limit of %d steps exceeded", maxPythonGroupExpansionSteps))
		}
		return steps <= maxPythonGroupExpansionSteps
	}
	var expand func(string, string)
	expand = func(name, target string) {
		if len(active) > 0 && !takeStep() {
			return
		}
		if active[name] {
			incomplete = append(incomplete, fmt.Sprintf("dependency-groups.%s includes a cycle through %q", target, name))
			return
		}
		entries, ok := groups[name].([]any)
		if !ok {
			incomplete = append(incomplete, "dependency-groups."+name+" must be an array of requirements")
			return
		}
		active[name] = true
		defer delete(active, name)
		for index, value := range entries {
			if name != target && !takeStep() {
				return
			}
			if _, ok := value.(string); ok {
				deps := extractTOMLDependencies([]tomlMatchedValue{{value: value, sourceGroup: "dependency-groups." + target}}, query, nil)
				for _, dep := range deps {
					if name != target {
						if dep.Attributes == nil {
							dep.Attributes = make(map[string]string)
						}
						dep.Attributes["included_from"] = name
					}
					dependencies = append(dependencies, dep)
				}
				continue
			}
			include, ok := value.(map[string]any)
			includedName, isString := include["include-group"].(string)
			if !ok || len(include) != 1 || !isString {
				incomplete = append(incomplete, fmt.Sprintf("dependency-groups.%s[%d] must be a requirement or include-group table", name, index))
				continue
			}
			key := pythonGroupNameSeparators.ReplaceAllString(strings.ToLower(includedName), "-")
			matches := normalized[key]
			if len(matches) != 1 {
				incomplete = append(incomplete, fmt.Sprintf("dependency-groups.%s includes missing or ambiguous group %q", name, includedName))
				continue
			}
			expand(matches[0], target)
		}
	}
	for _, name := range names {
		expand(name, name)
	}
	return dependencies, incomplete
}
