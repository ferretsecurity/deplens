package analyze

import (
	"fmt"
	"strings"
	"unicode"

	"go.yaml.in/yaml/v4"
)

type haskellPackageYAMLMatcherConfig struct{}

type haskellPackageYAMLParser struct{}

type haskellPackageYAMLFile struct {
	Name              string                                 `yaml:"name"`
	Dependencies      yaml.Node                              `yaml:"dependencies"`
	When              yaml.Node                              `yaml:"when"`
	Library           *haskellPackageYAMLComponent           `yaml:"library"`
	Executables       map[string]haskellPackageYAMLComponent `yaml:"executables"`
	Tests             map[string]haskellPackageYAMLComponent `yaml:"tests"`
	Benchmarks        map[string]haskellPackageYAMLComponent `yaml:"benchmarks"`
	InternalLibraries map[string]haskellPackageYAMLComponent `yaml:"internal-libraries"`
}

type haskellPackageYAMLComponent struct {
	Dependencies yaml.Node                    `yaml:"dependencies"`
	When         yaml.Node                    `yaml:"when"`
	Condition    string                       `yaml:"condition"`
	Then         *haskellPackageYAMLComponent `yaml:"then"`
	Else         *haskellPackageYAMLComponent `yaml:"else"`
}

func newHaskellPackageYAMLParser(haskellPackageYAMLMatcherConfig) (sourceAnalyzer, error) {
	return haskellPackageYAMLParser{}, nil
}

func (haskellPackageYAMLParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	var manifest haskellPackageYAMLFile
	if err := yaml.Unmarshal(content, &manifest); err != nil {
		return sourceAnalyzerResult{}, fmt.Errorf("parse Hpack package manifest %q: %w", path, err)
	}
	if strings.TrimSpace(manifest.Name) == "" {
		return sourceAnalyzerResult{}, nil
	}

	dependencies := make([]DependencyReference, 0)
	incomplete := make([]string, 0)
	dependencies, incomplete = appendHaskellPackageYAMLDependencies(dependencies, incomplete, "dependencies", ScopeRuntime, manifest.Dependencies)
	dependencies, incomplete = appendHaskellPackageYAMLWhen(dependencies, incomplete, "when", ScopeRuntime, manifest.When, "")
	if manifest.Library != nil {
		dependencies, incomplete = appendHaskellPackageYAMLComponent(dependencies, incomplete, "library", ScopeRuntime, *manifest.Library, "")
	}
	dependencies, incomplete = appendHaskellPackageYAMLComponentDependencies(dependencies, incomplete, "executables", ScopeRuntime, manifest.Executables)
	dependencies, incomplete = appendHaskellPackageYAMLComponentDependencies(dependencies, incomplete, "tests", ScopeTest, manifest.Tests)
	dependencies, incomplete = appendHaskellPackageYAMLComponentDependencies(dependencies, incomplete, "benchmarks", ScopeBuild, manifest.Benchmarks)
	dependencies, incomplete = appendHaskellPackageYAMLComponentDependencies(dependencies, incomplete, "internal-libraries", ScopeRuntime, manifest.InternalLibraries)

	sortDependencyReferences(dependencies)
	return semanticAnalyzerResult(dependencies, incomplete), nil
}

func appendHaskellPackageYAMLComponentDependencies(dependencies []DependencyReference, incomplete []string, kind string, scope DependencyScope, components map[string]haskellPackageYAMLComponent) ([]DependencyReference, []string) {
	for name, component := range components {
		dependencies, incomplete = appendHaskellPackageYAMLComponent(dependencies, incomplete, kind+"."+name, scope, component, "")
	}
	return dependencies, incomplete
}

func appendHaskellPackageYAMLDependencies(dependencies []DependencyReference, incomplete []string, group string, scope DependencyScope, node yaml.Node) ([]DependencyReference, []string) {
	if node.Kind == yaml.AliasNode && node.Alias != nil {
		node = *node.Alias
	}
	values := make([]string, 0)
	switch node.Kind {
	case 0:
	case yaml.ScalarNode:
		if node.Tag != "!!null" {
			values = append(values, node.Value)
		}
	case yaml.SequenceNode:
		for _, value := range node.Content {
			if value.Kind == yaml.AliasNode && value.Alias != nil {
				value = value.Alias
			}
			if value.Kind != yaml.ScalarNode {
				incomplete = append(incomplete, group+": unsupported dependency declaration")
				continue
			}
			values = append(values, value.Value)
		}
	case yaml.MappingNode:
		for index := 0; index+1 < len(node.Content); index += 2 {
			name, constraint := node.Content[index], node.Content[index+1]
			if name.Kind != yaml.ScalarNode || constraint.Kind != yaml.ScalarNode {
				incomplete = append(incomplete, group+": unsupported dependency declaration")
				continue
			}
			value := name.Value
			if constraint.Tag != "!!null" && strings.TrimSpace(constraint.Value) != "" {
				value += " " + constraint.Value
			}
			values = append(values, value)
		}
	default:
		incomplete = append(incomplete, group+": unsupported dependencies")
	}
	for index, value := range values {
		dependency, message := haskellPackageYAMLDependency(value, group, scope)
		if message != "" {
			incomplete = append(incomplete, fmt.Sprintf("%s dependency %d: %s", group, index+1, message))
			continue
		}
		dependencies = append(dependencies, dependency)
	}
	return dependencies, incomplete
}

func appendHaskellPackageYAMLComponent(dependencies []DependencyReference, incomplete []string, group string, scope DependencyScope, component haskellPackageYAMLComponent, condition string) ([]DependencyReference, []string) {
	start := len(dependencies)
	dependencies, incomplete = appendHaskellPackageYAMLDependencies(dependencies, incomplete, group+".dependencies", scope, component.Dependencies)
	if condition != "" {
		for index := start; index < len(dependencies); index++ {
			dependencies[index].Attributes = map[string]string{"condition": condition}
		}
	}
	return appendHaskellPackageYAMLWhen(dependencies, incomplete, group+".when", scope, component.When, condition)
}

func appendHaskellPackageYAMLWhen(dependencies []DependencyReference, incomplete []string, group string, scope DependencyScope, node yaml.Node, parentCondition string) ([]DependencyReference, []string) {
	if node.Kind == 0 || node.Tag == "!!null" {
		return dependencies, incomplete
	}
	nodes := []*yaml.Node{&node}
	if node.Kind == yaml.SequenceNode {
		nodes = node.Content
	}
	for _, entry := range nodes {
		var conditional haskellPackageYAMLComponent
		if entry.Kind != yaml.MappingNode || entry.Decode(&conditional) != nil || strings.TrimSpace(conditional.Condition) == "" {
			incomplete = append(incomplete, group+": invalid conditional")
			continue
		}
		condition := conditional.Condition
		if parentCondition != "" {
			condition = "(" + parentCondition + ") && (" + condition + ")"
		}
		if conditional.Then == nil && conditional.Else == nil {
			dependencies, incomplete = appendHaskellPackageYAMLComponent(dependencies, incomplete, group, scope, conditional, condition)
			continue
		}
		if conditional.Then != nil {
			dependencies, incomplete = appendHaskellPackageYAMLComponent(dependencies, incomplete, group+".then", scope, *conditional.Then, condition)
		}
		if conditional.Else != nil {
			condition = "!(" + conditional.Condition + ")"
			if parentCondition != "" {
				condition = "(" + parentCondition + ") && (" + condition + ")"
			}
			dependencies, incomplete = appendHaskellPackageYAMLComponent(dependencies, incomplete, group+".else", scope, *conditional.Else, condition)
		}
	}
	return dependencies, incomplete
}

func haskellPackageYAMLDependency(value, group string, scope DependencyScope) (DependencyReference, string) {
	value = strings.TrimSpace(value)
	if value == "" {
		return DependencyReference{}, "package is required"
	}

	nameEnd := strings.IndexFunc(value, unicode.IsSpace)
	name := value
	constraint := ""
	if nameEnd >= 0 {
		name = value[:nameEnd]
		constraint = strings.TrimSpace(value[nameEnd:])
	}
	if !isHaskellCabalPackageName(name) {
		return DependencyReference{}, fmt.Sprintf("invalid package declaration %q", value)
	}

	dependency := DependencyReference{
		Raw:          name,
		Name:         name,
		SourceGroup:  group,
		OriginKind:   OriginRegistry,
		Relationship: RelationshipDirect,
		Scope:        scope,
	}
	if constraint != "" {
		dependency.Raw += "@" + constraint
		dependency.VersionConstraint = constraint
	}
	return dependency, ""
}
