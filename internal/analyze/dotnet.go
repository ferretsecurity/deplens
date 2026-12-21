package analyze

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"maps"
	"regexp"
	"slices"
	"strings"
)

type dotnetProjectParser struct{}
type dotnetCentralPackagesParser struct{ requirePackageItems bool }
type dotnetPackagesConfigParser struct{}
type dotnetPackagesLockParser struct{}

type dotnetPackagesLockFile struct {
	Version      *int                                       `json:"version"`
	Dependencies map[string]map[string]dotnetLockDependency `json:"dependencies"`
}

type dotnetLockDependency struct {
	Type        string `json:"type"`
	Requested   string `json:"requested"`
	Resolved    string `json:"resolved"`
	ContentHash string `json:"contentHash"`
}

type dotnetXMLNode struct {
	name       string
	attributes map[string]string
	text       string
	children   []*dotnetXMLNode
}

var literalNuGetName = regexp.MustCompile(`^[a-zA-Z0-9_]+(?:[.-][a-zA-Z0-9_]+)*$`)
var msbuildPropertyExpression = regexp.MustCompile(`\$\(([^)]+)\)`)

func newDotnetProjectParser(dotnetProjectMatcherConfig) (sourceAnalyzer, error) {
	return dotnetProjectParser{}, nil
}

func newDotnetCentralPackagesParser(config dotnetCentralPackagesMatcherConfig) (sourceAnalyzer, error) {
	return dotnetCentralPackagesParser{requirePackageItems: config.RequirePackageItems}, nil
}

func newDotnetPackagesConfigParser(dotnetPackagesConfigMatcherConfig) (sourceAnalyzer, error) {
	return dotnetPackagesConfigParser{}, nil
}

func newDotnetPackagesLockParser(dotnetPackagesLockMatcherConfig) (sourceAnalyzer, error) {
	return dotnetPackagesLockParser{}, nil
}

func (dotnetProjectParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	root, err := parseDotnetXML(path, content)
	if err != nil {
		return sourceAnalyzerResult{}, err
	}
	if root.name != "Project" {
		return sourceAnalyzerResult{}, nil
	}
	properties := dotnetProperties(root)
	dependencies, incomplete := dotnetMSBuildItems(root, "PackageReference", RelationshipDirect, properties)
	return dotnetBuildResult(root, dependencies, incomplete), nil
}

func (p dotnetCentralPackagesParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	// Shared build files may contain only properties or unrelated targets.
	if p.requirePackageItems && !bytes.Contains(content, []byte("PackageReference")) && !bytes.Contains(content, []byte("PackageVersion")) && !bytes.Contains(content, []byte("GlobalPackageReference")) &&
		!bytes.Contains(content, []byte("Sdk")) && !bytes.Contains(content, []byte("DotNetCliToolReference")) {
		return sourceAnalyzerResult{}, nil
	}
	root, err := parseDotnetXML(path, content)
	if err != nil {
		return sourceAnalyzerResult{}, err
	}
	if root.name != "Project" {
		return sourceAnalyzerResult{}, nil
	}
	properties := dotnetProperties(root)
	references, referenceDiagnostics := dotnetMSBuildItems(root, "PackageReference", RelationshipDirect, properties)
	versions, versionDiagnostics := dotnetMSBuildItems(root, "PackageVersion", RelationshipInconclusive, properties)
	globals, globalDiagnostics := dotnetMSBuildItems(root, "GlobalPackageReference", RelationshipDirect, properties)
	items := append(references, versions...)
	items = append(items, globals...)
	diagnostics := append(referenceDiagnostics, versionDiagnostics...)
	diagnostics = append(diagnostics, globalDiagnostics...)
	if p.requirePackageItems {
		items = slices.DeleteFunc(items, func(item DependencyReference) bool {
			if literalNuGetName.MatchString(item.Name) {
				return false
			}
			diagnostics = append(diagnostics, fmt.Sprintf("expected a literal NuGet package name, got %q", item.Name))
			return true
		})
	}
	result := dotnetBuildResult(root, items, diagnostics)
	if p.requirePackageItems && len(result.Dependencies) == 0 && len(references)+len(versions)+len(globals) == 0 {
		return sourceAnalyzerResult{}, nil
	}
	return result, nil
}

func (dotnetPackagesConfigParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	root, err := parseDotnetXML(path, content)
	if err != nil {
		return sourceAnalyzerResult{}, err
	}
	if root.name != "packages" {
		return sourceAnalyzerResult{}, nil
	}
	dependencies := make([]DependencyReference, 0)
	incomplete := make([]string, 0)
	for _, child := range root.children {
		if child.name != "package" {
			continue
		}
		name := strings.TrimSpace(child.attributes["id"])
		version := strings.TrimSpace(child.attributes["version"])
		if name == "" {
			incomplete = append(incomplete, "packages.config contains a package without an id")
			continue
		}
		dependency := DependencyReference{
			Raw:          name,
			Name:         name,
			SourceGroup:  "package",
			Relationship: RelationshipDirect,
			Scope:        ScopeRuntime,
		}
		if version != "" {
			dependency.Raw += "@" + version
			dependency.Version = version
		}
		if strings.EqualFold(child.attributes["developmentDependency"], "true") {
			dependency.Scope = ScopeDevelopment
		}
		if framework := strings.TrimSpace(child.attributes["targetFramework"]); framework != "" {
			dependency.Attributes = map[string]string{"target_framework": framework}
		}
		dependencies = append(dependencies, dependency)
	}
	sortDependencyReferences(dependencies)
	return semanticAnalyzerResult(dependencies, incomplete), nil
}

func (dotnetPackagesLockParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	var file dotnetPackagesLockFile
	if err := json.Unmarshal(content, &file); err != nil {
		return sourceAnalyzerResult{}, fmt.Errorf("parse .NET packages lockfile %q: %w", path, err)
	}
	if file.Version == nil {
		return sourceAnalyzerResult{}, nil
	}

	dependencies := make([]DependencyReference, 0)
	incomplete := make([]string, 0)
	for _, targetFramework := range sortedStringKeys(file.Dependencies) {
		for _, name := range sortedStringKeys(file.Dependencies[targetFramework]) {
			entry := file.Dependencies[targetFramework][name]
			if entry.Type == "Project" {
				continue
			}
			if entry.Resolved == "" {
				incomplete = append(incomplete, fmt.Sprintf("dependencies.%s.%s: resolved version is required", targetFramework, name))
				continue
			}

			dependency := DependencyReference{
				Raw:               name + "@" + entry.Resolved,
				Name:              name,
				Version:           entry.Resolved,
				VersionConstraint: entry.Requested,
				SourceGroup:       targetFramework,
				OriginKind:        OriginRegistry,
				Relationship:      dotnetLockRelationship(entry.Type),
				Scope:             ScopeRuntime,
			}
			if entry.ContentHash != "" {
				dependency.Attributes = map[string]string{"content_hash": entry.ContentHash}
			}
			dependencies = append(dependencies, dependency)
		}
	}
	sortDependencyReferences(dependencies)
	result := semanticAnalyzerResult(dependencies, incomplete)
	if *file.Version != 1 && *file.Version != 2 {
		return withUnsupportedLockfileVersions(result, "NuGet", fmt.Sprint(*file.Version)), nil
	}
	return result, nil
}

func dotnetLockRelationship(lockType string) Relationship {
	if strings.EqualFold(lockType, "Direct") {
		return RelationshipDirect
	}
	return RelationshipTransitive
}

func parseDotnetXML(path string, content []byte) (*dotnetXMLNode, error) {
	decoder := xml.NewDecoder(bytes.NewReader(content))
	var root *dotnetXMLNode
	stack := make([]*dotnetXMLNode, 0)
	for {
		token, err := decoder.Token()
		if err != nil {
			if err == io.EOF {
				if root == nil {
					return nil, fmt.Errorf("parse .NET XML %q: empty document", path)
				}
				return root, nil
			}
			return nil, fmt.Errorf("parse .NET XML %q: %w", path, err)
		}
		switch typed := token.(type) {
		case xml.StartElement:
			node := &dotnetXMLNode{name: typed.Name.Local, attributes: make(map[string]string)}
			for _, attribute := range typed.Attr {
				node.attributes[attribute.Name.Local] = attribute.Value
			}
			if len(stack) == 0 {
				if root != nil {
					return nil, fmt.Errorf("parse .NET XML %q: multiple root elements", path)
				}
				root = node
			} else {
				parent := stack[len(stack)-1]
				parent.children = append(parent.children, node)
			}
			stack = append(stack, node)
		case xml.CharData:
			if len(stack) > 0 {
				stack[len(stack)-1].text += string(typed)
			}
		case xml.EndElement:
			if len(stack) == 0 {
				return nil, fmt.Errorf("parse .NET XML %q: unexpected closing element", path)
			}
			stack = stack[:len(stack)-1]
		}
	}
}

func dotnetProperties(root *dotnetXMLNode) map[string]string {
	properties := make(map[string]string)
	for _, group := range root.children {
		if group.name != "PropertyGroup" || strings.TrimSpace(group.attributes["Condition"]) != "" {
			continue
		}
		for _, property := range group.children {
			if strings.TrimSpace(property.attributes["Condition"]) != "" || len(property.children) > 0 {
				continue
			}
			// MSBuild expands property references when assigning each property,
			// before later declarations can replace its inputs.
			value, ok := resolveMSBuildValue(property.text, properties)
			if !ok {
				delete(properties, property.name)
				continue
			}
			properties[property.name] = value
		}
	}
	return properties
}

func dotnetMSBuildItems(root *dotnetXMLNode, itemName string, defaultRelationship Relationship, properties map[string]string) ([]DependencyReference, []string) {
	dependencies := make([]DependencyReference, 0)
	incomplete := make([]string, 0)
	for _, group := range dotnetItemGroups(root) {
		for _, item := range group.children {
			if item.name != itemName {
				continue
			}
			include := strings.TrimSpace(item.attributes["Include"])
			update := strings.TrimSpace(item.attributes["Update"])
			name := include
			relationship := defaultRelationship
			operation := "Include"
			if name == "" {
				name = update
				relationship = RelationshipInconclusive
				operation = "Update"
			}
			if name == "" {
				if strings.TrimSpace(item.attributes["Remove"]) != "" {
					continue
				}
				incomplete = append(incomplete, fmt.Sprintf("%s contains an item without Include or Update", itemName))
				continue
			}

			base := DependencyReference{
				Raw:          name,
				Name:         name,
				SourceGroup:  itemName,
				Relationship: relationship,
				Scope:        dotnetItemScope(item),
			}
			if itemName == "GlobalPackageReference" {
				base.Scope = ScopeBuild
			}
			attributes := make(map[string]string)
			if operation == "Update" {
				attributes["item_operation"] = operation
			}
			if condition := combineMSBuildConditions(group.condition, item.attributes["Condition"]); condition != "" {
				attributes["condition"] = condition
			}
			for _, field := range []string{"IncludeAssets", "PrivateAssets", "ExcludeAssets"} {
				if value := dotnetItemValue(item, field); value != "" {
					attributes[msbuildAttributeName(field)] = value
				}
			}
			for _, declaration := range dotnetItemVersions(item, itemName) {
				dependency := base
				rawVersion := declaration.value
				if rawVersion != "" {
					dependency.Raw += "@" + rawVersion
					resolvedVersion, ok := resolveMSBuildValue(rawVersion, properties)
					if ok {
						dependency.VersionConstraint = resolvedVersion
					} else {
						dependency.VersionConstraint = rawVersion
						incomplete = append(incomplete, fmt.Sprintf("%s %s uses unresolved version expression %q", itemName, name, rawVersion))
					}
				}
				if len(attributes) > 0 || declaration.condition != "" {
					dependency.Attributes = maps.Clone(attributes)
				}
				if declaration.condition != "" {
					dependency.Attributes["version_condition"] = declaration.condition
				}
				dependencies = append(dependencies, dependency)
			}
		}
	}
	sortDependencyReferences(dependencies)
	return dependencies, incomplete
}

type dotnetItemGroup struct {
	children  []*dotnetXMLNode
	condition string
}

func dotnetItemGroups(root *dotnetXMLNode) []dotnetItemGroup {
	groups := make([]dotnetItemGroup, 0)
	var visit func(*dotnetXMLNode, string)
	visit = func(node *dotnetXMLNode, condition string) {
		for _, child := range node.children {
			childCondition := combineMSBuildConditions(condition, child.attributes["Condition"])
			if child.name == "ItemGroup" {
				groups = append(groups, dotnetItemGroup{children: child.children, condition: childCondition})
			}
			visit(child, childCondition)
		}
	}
	visit(root, "")
	return groups
}

type dotnetVersionDeclaration struct {
	value     string
	condition string
}

func dotnetItemVersions(item *dotnetXMLNode, itemName string) []dotnetVersionDeclaration {
	fields := []string{"Version"}
	if itemName == "PackageReference" {
		fields = append(fields, "VersionOverride")
	}

	var declarations []dotnetVersionDeclaration
	hasCondition := false
	for _, field := range fields {
		if value := strings.TrimSpace(item.attributes[field]); value != "" {
			declarations = append(declarations, dotnetVersionDeclaration{value: value})
		}
		for _, child := range item.children {
			if child.name != field {
				continue
			}
			declaration := dotnetVersionDeclaration{
				value:     strings.TrimSpace(child.text),
				condition: strings.TrimSpace(child.attributes["Condition"]),
			}
			if declaration != (dotnetVersionDeclaration{}) {
				declarations = append(declarations, declaration)
				hasCondition = hasCondition || declaration.condition != ""
			}
		}
	}
	if !hasCondition {
		return []dotnetVersionDeclaration{{value: dotnetItemVersion(item, itemName)}}
	}

	seen := make(map[dotnetVersionDeclaration]struct{})
	unique := declarations[:0]
	for _, declaration := range declarations {
		if _, ok := seen[declaration]; !ok {
			seen[declaration] = struct{}{}
			unique = append(unique, declaration)
		}
	}
	return unique
}

func dotnetItemVersion(item *dotnetXMLNode, itemName string) string {
	if version := dotnetItemValue(item, "Version"); version != "" || itemName != "PackageReference" {
		return version
	}
	return dotnetItemValue(item, "VersionOverride")
}

func dotnetItemValue(node *dotnetXMLNode, field string) string {
	if value := strings.TrimSpace(node.attributes[field]); value != "" {
		return value
	}
	for _, child := range node.children {
		if child.name == field {
			return strings.TrimSpace(child.text)
		}
	}
	return ""
}

func dotnetItemScope(item *dotnetXMLNode) DependencyScope {
	if strings.EqualFold(dotnetItemValue(item, "DevelopmentDependency"), "true") {
		return ScopeDevelopment
	}
	includeAssets := splitMSBuildAssets(dotnetItemValue(item, "IncludeAssets"))
	if len(includeAssets) > 0 {
		buildOnly := true
		for _, asset := range includeAssets {
			switch asset {
			case "build", "buildtransitive", "analyzers":
			default:
				buildOnly = false
			}
		}
		if buildOnly {
			return ScopeBuild
		}
	}
	return ScopeRuntime
}

func splitMSBuildAssets(value string) []string {
	fields := strings.FieldsFunc(strings.ToLower(value), func(r rune) bool {
		return r == ';' || r == ',' || r == ' '
	})
	result := fields[:0]
	for _, field := range fields {
		if field != "" {
			result = append(result, field)
		}
	}
	return result
}

func resolveMSBuildValue(value string, properties map[string]string) (string, bool) {
	current := strings.TrimSpace(value)
	for range 16 {
		unresolved := false
		changed := false
		next := msbuildPropertyExpression.ReplaceAllStringFunc(current, func(expression string) string {
			match := msbuildPropertyExpression.FindStringSubmatch(expression)
			replacement, ok := properties[match[1]]
			if !ok || replacement == "" {
				unresolved = true
				return expression
			}
			changed = true
			return replacement
		})
		current = next
		if unresolved {
			return current, false
		}
		if !changed {
			return current, !msbuildPropertyExpression.MatchString(current)
		}
	}
	return current, false
}

func combineMSBuildConditions(group, item string) string {
	values := make([]string, 0, 2)
	for _, value := range []string{group, item} {
		if value = strings.TrimSpace(value); value != "" {
			values = append(values, value)
		}
	}
	return strings.Join(values, " && ")
}

func msbuildAttributeName(value string) string {
	var words []string
	start := 0
	for index := 1; index < len(value); index++ {
		if value[index] >= 'A' && value[index] <= 'Z' {
			words = append(words, strings.ToLower(value[start:index]))
			start = index
		}
	}
	words = append(words, strings.ToLower(value[start:]))
	return strings.Join(words, "_")
}
