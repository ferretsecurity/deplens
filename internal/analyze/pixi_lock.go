package analyze

import (
	"bytes"
	"fmt"
	"io"
	"maps"
	"net/url"
	"slices"
	"strings"

	"github.com/git-pkgs/vers"
	"go.yaml.in/yaml/v4"
)

type pixiLockParserConfig struct{}
type pixiLockParser struct{}

func newPixiLockParser(pixiLockParserConfig) (sourceAnalyzer, error) {
	return pixiLockParser{}, nil
}

func (pixiLockParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	result, err := analyzePixiLock(content)
	if err != nil {
		return sourceAnalyzerResult{}, fmt.Errorf("parse Pixi lockfile %q: %w", path, err)
	}
	return result, nil
}

func analyzePixiLock(content []byte) (sourceAnalyzerResult, error) {
	decoder := yaml.NewDecoder(bytes.NewReader(content))
	var document yaml.Node
	if err := decoder.Decode(&document); err != nil {
		if err == io.EOF {
			return sourceAnalyzerResult{}, nil
		}
		return sourceAnalyzerResult{}, err
	}
	if len(document.Content) != 1 || document.Content[0].Kind != yaml.MappingNode {
		return sourceAnalyzerResult{}, nil
	}
	root, err := pixiLockFields(document.Content[0])
	if err != nil {
		return sourceAnalyzerResult{}, err
	}
	version := resolvePixiLockAlias(root["version"])
	environments := resolvePixiLockAlias(root["environments"])
	packages := resolvePixiLockAlias(root["packages"])
	if version == nil || version.Tag != "!!int" {
		return sourceAnalyzerResult{}, nil
	}
	unsupported := version.Value != "7"
	hasLayout := environments != nil && environments.Kind == yaml.MappingNode && packages != nil && packages.Kind == yaml.SequenceNode
	if !hasLayout && !unsupported {
		return sourceAnalyzerResult{}, nil
	}
	if err := decoder.Decode(&document); err != io.EOF {
		if err != nil {
			return sourceAnalyzerResult{}, err
		}
		return sourceAnalyzerResult{}, fmt.Errorf("expected one YAML document")
	}

	var result sourceAnalyzerResult
	if hasLayout {
		result, err = pixiLockPackages(environments, packages)
		if err != nil {
			return sourceAnalyzerResult{}, err
		}
	}
	if unsupported {
		result.Recognized = true
		result = withUnsupportedLockfileVersions(result, "Pixi", version.Value)
	}
	return result, nil
}

func pixiLockPackages(environments, packages *yaml.Node) (sourceAnalyzerResult, error) {
	selected, incomplete, err := pixiLockSelections(environments)
	if err != nil {
		return sourceAnalyzerResult{}, err
	}
	linked := make(map[string]map[string]*yaml.Node, len(selected))
	for _, row := range packages.Content {
		fields, err := pixiLockFields(row)
		if err != nil {
			return sourceAnalyzerResult{}, err
		}
		artifact := pixiLockString(fields["pypi"])
		if _, ok := selected[artifact]; !ok {
			continue
		}
		// Even a row with incomplete metadata can make an artifact link ambiguous.
		if _, duplicate := linked[artifact]; duplicate {
			linked[artifact] = nil
			continue
		}
		linked[artifact] = fields
	}

	var dependencies []DependencyReference
	seen := make(map[string]struct{})
	for artifact, line := range selected {
		fields, found := linked[artifact]
		switch {
		case !found:
			incomplete = append(incomplete, fmt.Sprintf("line %d: selected PyPI artifact has no package record", line))
			continue
		case fields == nil:
			incomplete = append(incomplete, fmt.Sprintf("line %d: selected PyPI artifact has multiple package records", line))
			continue
		}
		dependency, problem := pixiLockDependency(fields)
		if problem != "" {
			incomplete = append(incomplete, fmt.Sprintf("line %d: %s", fields["pypi"].Line, problem))
		}
		if dependency.Name != "" {
			dependencies = appendUniqueDependency(dependencies, seen, dependency.Raw, dependency)
		}
	}
	if len(dependencies) == 0 && len(incomplete) == 0 {
		return sourceAnalyzerResult{}, nil
	}
	sortDependencyReferences(dependencies)
	slices.Sort(incomplete)
	return semanticAnalyzerResult(dependencies, incomplete), nil
}

func pixiLockDependency(fields map[string]*yaml.Node) (DependencyReference, string) {
	if fields["conda"] != nil || fields["conda_source"] != nil || fields["kind"] != nil {
		return DependencyReference{}, "selected PyPI record has a conflicting package kind"
	}
	if editable := resolvePixiLockAlias(fields["editable"]); editable != nil {
		if editable.Kind != yaml.ScalarNode || editable.Tag != "!!bool" {
			return DependencyReference{}, "selected PyPI record has an invalid editable flag"
		}
		switch strings.ToLower(editable.Value) {
		case "true":
			return DependencyReference{}, ""
		case "false":
		default:
			return DependencyReference{}, "selected PyPI record has an invalid editable flag"
		}
	}
	name := pixiLockString(fields["name"])
	version := pixiLockVersion(fields["version"])
	if !pyRequirementNamePattern.MatchString(name) || version == "" {
		return DependencyReference{}, "selected PyPI record requires an explicit name and PyPI version"
	}
	return DependencyReference{Raw: name + "==" + version, Name: name, Version: version}, ""
}

func pixiLockSelections(node *yaml.Node) (map[string]int, []string, error) {
	environments, err := pixiLockFields(node)
	if err != nil {
		return nil, nil, err
	}
	selected := make(map[string]int)
	var incomplete []string
	seenEnvironments := make(map[*yaml.Node]struct{})
	seenSequences := make(map[*yaml.Node]struct{})
	for _, name := range slices.Sorted(maps.Keys(environments)) {
		environment := resolvePixiLockAlias(environments[name])
		if _, seen := seenEnvironments[environment]; seen {
			continue
		}
		seenEnvironments[environment] = struct{}{}
		fields, err := pixiLockFields(environment)
		if err != nil {
			return nil, nil, err
		}
		if fields["packages"] == nil {
			continue
		}
		platforms, err := pixiLockFields(fields["packages"])
		if err != nil {
			return nil, nil, err
		}
		for _, name := range slices.Sorted(maps.Keys(platforms)) {
			platform := platforms[name]
			selections := resolvePixiLockAlias(platform)
			if _, seen := seenSequences[selections]; seen {
				continue
			}
			seenSequences[selections] = struct{}{}
			if selections.Kind != yaml.SequenceNode {
				return nil, nil, fmt.Errorf("line %d: expected a sequence of Pixi package selections", platform.Line)
			}
			for _, entry := range selections.Content {
				line := entry.Line
				selection := resolvePixiLockAlias(entry)
				if selection.Kind != yaml.MappingNode || len(selection.Content) != 2 {
					incomplete = append(incomplete, fmt.Sprintf("line %d: expected one Pixi package selection", line))
					continue
				}
				if pixiLockString(selection.Content[0]) != "pypi" {
					continue
				}
				artifact := pixiLockString(selection.Content[1])
				if artifact == "" {
					incomplete = append(incomplete, fmt.Sprintf("line %d: expected a PyPI artifact locator", line))
					continue
				}
				if !pixiLockRemoteArtifact(artifact) {
					continue
				}
				if first, found := selected[artifact]; !found || line < first {
					selected[artifact] = line
				}
			}
		}
	}
	return selected, incomplete, nil
}

func pixiLockFields(node *yaml.Node) (map[string]*yaml.Node, error) {
	node = resolvePixiLockAlias(node)
	if node.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("line %d: expected a mapping", node.Line)
	}
	fields := make(map[string]*yaml.Node, len(node.Content)/2)
	for i := 0; i < len(node.Content); i += 2 {
		key := node.Content[i]
		name := pixiLockString(key)
		if name == "" {
			return nil, fmt.Errorf("line %d: expected a string key", key.Line)
		}
		if _, exists := fields[name]; exists {
			return nil, fmt.Errorf("line %d: duplicate key %q", key.Line, name)
		}
		fields[name] = node.Content[i+1]
	}
	return fields, nil
}

func pixiLockString(node *yaml.Node) string {
	node = resolvePixiLockAlias(node)
	if node != nil && node.Kind == yaml.ScalarNode && node.Tag == "!!str" {
		return node.Value
	}
	return ""
}

func pixiLockVersion(node *yaml.Node) string {
	node = resolvePixiLockAlias(node)
	if node == nil || node.Kind != yaml.ScalarNode {
		return ""
	}
	switch node.Tag {
	case "!!str", "!!int", "!!float":
	default:
		return ""
	}
	// Keep the declared spelling, including trailing zeros in plain numeric scalars.
	version := node.Value
	if _, err := vers.NormalizeWithScheme(version, "pypi"); err != nil || version != strings.TrimSpace(version) {
		return ""
	}
	return version
}

func resolvePixiLockAlias(node *yaml.Node) *yaml.Node {
	if node != nil && node.Kind == yaml.AliasNode {
		return node.Alias
	}
	return node
}

func pixiLockRemoteArtifact(locator string) bool {
	artifact, err := url.Parse(locator)
	if err != nil || (artifact.Scheme != "https" && artifact.Scheme != "http") || artifact.Hostname() == "" {
		return false
	}
	return strings.HasSuffix(artifact.Path, ".whl") || strings.HasSuffix(artifact.Path, ".tar.gz") || strings.HasSuffix(artifact.Path, ".zip")
}
