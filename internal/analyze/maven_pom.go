package analyze

import (
	"encoding/xml"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
)

type mavenPOMParser struct {
	parents *mavenParentResolver
}

type mavenPOM struct {
	XMLName         xml.Name                `xml:"project"`
	ModelVersion    string                  `xml:"modelVersion"`
	BuildExtensions []mavenBuildDeclaration `xml:"build>extensions>extension"`
	Profiles        []mavenProfile          `xml:"profiles>profile"`
	mavenPOMModel
	mavenDeclarations
}

type mavenPOMModel struct {
	Parent     mavenParent     `xml:"parent"`
	Properties mavenProperties `xml:"properties"`
	mavenCoordinate
}

type mavenProfile struct {
	ID         string           `xml:"id"`
	Properties mavenProperties  `xml:"properties"`
	Activation *mavenActivation `xml:"activation"`
	mavenDeclarations
}

type mavenDeclarations struct {
	Dependencies         []mavenDependency         `xml:"dependencies>dependency"`
	DependencyManagement mavenDependencyManagement `xml:"dependencyManagement"`
	BuildPlugins         []mavenBuildDeclaration   `xml:"build>plugins>plugin"`
	ManagedPlugins       []mavenBuildDeclaration   `xml:"build>pluginManagement>plugins>plugin"`
	ReportingPlugins     []mavenBuildDeclaration   `xml:"reporting>plugins>plugin"`
}

type mavenActivation struct {
	InnerXML string `xml:",innerxml"`
}

type mavenParent struct {
	mavenCoordinate
	RelativePath *string `xml:"relativePath"`
}

type mavenDependencyManagement struct {
	Dependencies []mavenDependency `xml:"dependencies>dependency"`
}

type mavenCoordinate struct {
	GroupID    string `xml:"groupId"`
	ArtifactID string `xml:"artifactId"`
	Version    string `xml:"version"`
}

type mavenBuildDeclaration struct {
	mavenCoordinate
	Dependencies []mavenDependency `xml:"dependencies>dependency"`
}

type mavenDependency struct {
	mavenCoordinate
	Scope      string `xml:"scope"`
	Type       string `xml:"type"`
	Classifier string `xml:"classifier"`
	Optional   string `xml:"optional"`
}

type mavenProperties map[string]string

func (p *mavenProperties) UnmarshalXML(decoder *xml.Decoder, start xml.StartElement) error {
	values := make(map[string]string)
	for {
		token, err := decoder.Token()
		if err != nil {
			return err
		}
		switch typed := token.(type) {
		case xml.StartElement:
			var value string
			if err := decoder.DecodeElement(&value, &typed); err != nil {
				return err
			}
			values[typed.Name.Local] = strings.TrimSpace(value)
		case xml.EndElement:
			if typed.Name == start.Name {
				*p = values
				return nil
			}
		}
	}
}

var mavenPropertyExpression = regexp.MustCompile(`\$\{([^}]+)\}`)

func newMavenPOMParser(mavenPOMMatcherConfig) (sourceAnalyzer, error) {
	return mavenPOMParser{}, nil
}

func (parser mavenPOMParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	var pom mavenPOM
	if err := xml.Unmarshal(content, &pom); err != nil {
		return sourceAnalyzerResult{}, fmt.Errorf("parse Maven POM %q: %w", path, err)
	}
	if pom.XMLName.Local != "project" {
		return sourceAnalyzerResult{}, nil
	}

	var inherited mavenProperties
	if parser.parents != nil {
		inherited = parser.parents.properties(path, pom.mavenPOMModel)
	}
	properties := mavenPOMProperties(pom.mavenPOMModel, inherited, nil)
	dependencies := make([]DependencyReference, 0, pom.referenceCount()+len(pom.BuildExtensions))
	incomplete := make([]string, 0)
	dependencies, incomplete = pom.appendReferences(dependencies, incomplete, "", properties)
	dependencies, incomplete = appendMavenBuildReferences(dependencies, incomplete, pom.BuildExtensions, "build.extensions", RelationshipDirect, "", false, properties)
	for index, profile := range pom.Profiles {
		if profile.referenceCount() == 0 {
			continue
		}
		id := strings.TrimSpace(profile.ID)
		group := "profiles." + id
		if id == "" {
			id = fmt.Sprintf("[%d]", index+1)
			group = "profiles" + id
			incomplete = append(incomplete, fmt.Sprintf("%s has no profile id; using its position", group))
		}
		start := len(dependencies)
		profileProperties := mavenPOMProperties(pom.mavenPOMModel, inherited, profile.Properties)
		dependencies, incomplete = profile.appendReferences(dependencies, incomplete, group+".", profileProperties)
		for index := start; index < len(dependencies); index++ {
			dependency := &dependencies[index]
			if dependency.Attributes == nil {
				dependency.Attributes = make(map[string]string)
			}
			dependency.Attributes["profile"] = id
			dependency.Attributes["conditional"] = "true"
			if profile.Activation != nil {
				dependency.Attributes["maven_activation"] = strings.TrimSpace(profile.Activation.InnerXML)
			}
		}
	}
	return semanticAnalyzerResult(dependencies, incomplete), nil
}

func (declarations mavenDeclarations) referenceCount() int {
	return len(declarations.Dependencies) + len(declarations.DependencyManagement.Dependencies) + len(declarations.BuildPlugins) + len(declarations.ManagedPlugins) + len(declarations.ReportingPlugins)
}

func (declarations mavenDeclarations) appendReferences(dependencies []DependencyReference, incomplete []string, prefix string, properties map[string]string) ([]DependencyReference, []string) {
	dependencies, incomplete = appendMavenDependencies(dependencies, incomplete, declarations.Dependencies, prefix+"dependencies", RelationshipDirect, "", properties)
	dependencies, incomplete = appendMavenDependencies(dependencies, incomplete, declarations.DependencyManagement.Dependencies, prefix+"dependencyManagement", RelationshipInconclusive, "", properties)
	dependencies, incomplete = appendMavenBuildReferences(dependencies, incomplete, declarations.BuildPlugins, prefix+"build.plugins", RelationshipDirect, "org.apache.maven.plugins", true, properties)
	dependencies, incomplete = appendMavenBuildReferences(dependencies, incomplete, declarations.ManagedPlugins, prefix+"build.pluginManagement", RelationshipInconclusive, "org.apache.maven.plugins", true, properties)
	return appendMavenBuildReferences(dependencies, incomplete, declarations.ReportingPlugins, prefix+"reporting.plugins", RelationshipDirect, "org.apache.maven.plugins", false, properties)
}

func mavenPOMProperties(pom mavenPOMModel, inherited, overrides mavenProperties) map[string]string {
	properties := make(map[string]string, len(inherited)+len(pom.Properties)+len(overrides)+12)
	maps.Copy(properties, inherited)
	maps.Copy(properties, pom.Properties)
	maps.Copy(properties, overrides)
	groupID := strings.TrimSpace(pom.GroupID)
	if groupID == "" {
		groupID = strings.TrimSpace(pom.Parent.GroupID)
	}
	version := strings.TrimSpace(pom.Version)
	if version == "" {
		version = strings.TrimSpace(pom.Parent.Version)
	}
	for _, key := range []string{"project.groupId", "pom.groupId"} {
		properties[key] = groupID
	}
	for _, key := range []string{"project.artifactId", "pom.artifactId"} {
		properties[key] = strings.TrimSpace(pom.ArtifactID)
	}
	for _, key := range []string{"project.version", "pom.version"} {
		properties[key] = version
	}
	for _, prefix := range []string{"project.parent.", "pom.parent."} {
		properties[prefix+"groupId"] = strings.TrimSpace(pom.Parent.GroupID)
		properties[prefix+"artifactId"] = strings.TrimSpace(pom.Parent.ArtifactID)
		properties[prefix+"version"] = strings.TrimSpace(pom.Parent.Version)
	}
	return properties
}

func appendMavenDependencies(dependencies []DependencyReference, incomplete []string, values []mavenDependency, group string, relationship Relationship, plugin string, properties map[string]string) ([]DependencyReference, []string) {
	ordered := slices.Clone(values)
	slices.SortFunc(ordered, func(a, b mavenDependency) int {
		return strings.Compare(strings.TrimSpace(a.GroupID)+":"+strings.TrimSpace(a.ArtifactID), strings.TrimSpace(b.GroupID)+":"+strings.TrimSpace(b.ArtifactID))
	})
	for _, value := range ordered {
		dependency := DependencyReference{
			SourceGroup:  group,
			Relationship: relationship,
			Scope:        mavenDependencyScope(value),
		}
		attributes := make(map[string]string)
		if plugin != "" {
			dependency.Scope = ScopeBuild
			attributes["maven_plugin"] = plugin
		}
		if scope := strings.TrimSpace(value.Scope); scope != "" && scope != "compile" {
			attributes["maven_scope"] = scope
		}
		if packageType := strings.TrimSpace(value.Type); packageType != "" && packageType != "jar" {
			attributes["type"] = packageType
		}
		if classifier := strings.TrimSpace(value.Classifier); classifier != "" {
			attributes["classifier"] = classifier
		}
		if len(attributes) > 0 {
			dependency.Attributes = attributes
		}
		dependencies, incomplete = appendMavenReference(dependencies, incomplete, value.mavenCoordinate, dependency, properties)
	}
	return dependencies, incomplete
}

func appendMavenBuildReferences(dependencies []DependencyReference, incomplete []string, values []mavenBuildDeclaration, group string, relationship Relationship, defaultGroup string, includeDependencies bool, properties map[string]string) ([]DependencyReference, []string) {
	ordered := slices.Clone(values)
	for index := range ordered {
		if strings.TrimSpace(ordered[index].GroupID) == "" {
			ordered[index].GroupID = defaultGroup
		}
	}
	slices.SortFunc(ordered, func(a, b mavenBuildDeclaration) int {
		return strings.Compare(strings.TrimSpace(a.GroupID)+":"+strings.TrimSpace(a.ArtifactID), strings.TrimSpace(b.GroupID)+":"+strings.TrimSpace(b.ArtifactID))
	})
	for _, value := range ordered {
		dependency := DependencyReference{
			SourceGroup:  group,
			Relationship: relationship,
			Scope:        ScopeBuild,
		}
		start := len(dependencies)
		dependencies, incomplete = appendMavenReference(dependencies, incomplete, value.mavenCoordinate, dependency, properties)
		if includeDependencies && len(value.Dependencies) > 0 && len(dependencies) > start {
			dependencies, incomplete = appendMavenDependencies(dependencies, incomplete, value.Dependencies, group+".dependencies", relationship, dependencies[start].Name, properties)
		}
	}
	return dependencies, incomplete
}

func appendMavenReference(dependencies []DependencyReference, incomplete []string, value mavenCoordinate, dependency DependencyReference, properties map[string]string) ([]DependencyReference, []string) {
	rawGroup := strings.TrimSpace(value.GroupID)
	rawArtifact := strings.TrimSpace(value.ArtifactID)
	rawVersion := strings.TrimSpace(value.Version)
	group := dependency.SourceGroup
	if rawGroup == "" || rawArtifact == "" {
		incomplete = append(incomplete, fmt.Sprintf("%s contains a dependency without both groupId and artifactId", group))
		return dependencies, incomplete
	}
	resolvedGroup, groupOK := resolveMavenValue(rawGroup, properties)
	resolvedArtifact, artifactOK := resolveMavenValue(rawArtifact, properties)
	dependency.Name = resolvedGroup + ":" + resolvedArtifact
	if !groupOK || !artifactOK {
		dependency.Name = rawGroup + ":" + rawArtifact
		incomplete = append(incomplete, fmt.Sprintf("%s %s uses an unresolved coordinate expression", group, dependency.Name))
	}
	dependency.Raw = rawGroup + ":" + rawArtifact
	if rawVersion != "" {
		dependency.Raw += ":" + rawVersion
		resolvedVersion, ok := resolveMavenValue(rawVersion, properties)
		if ok {
			dependency.VersionConstraint = normalizeMavenManifestConstraint(resolvedVersion)
		} else {
			dependency.VersionConstraint = rawVersion
			incomplete = append(incomplete, fmt.Sprintf("%s %s uses unresolved version expression %q", group, dependency.Name, rawVersion))
		}
	}
	return append(dependencies, dependency), incomplete
}

func resolveMavenValue(value string, properties map[string]string) (string, bool) {
	current := strings.TrimSpace(value)
	for range 16 {
		unresolved := false
		changed := false
		next := mavenPropertyExpression.ReplaceAllStringFunc(current, func(expression string) string {
			match := mavenPropertyExpression.FindStringSubmatch(expression)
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
			return current, !mavenPropertyExpression.MatchString(current)
		}
	}
	return current, false
}

func normalizeMavenManifestConstraint(value string) string {
	value = strings.TrimSpace(value)
	if value == "" || strings.HasPrefix(value, "[") || strings.HasPrefix(value, "(") {
		return value
	}
	return "[" + value + "]"
}

func mavenDependencyScope(value mavenDependency) DependencyScope {
	if strings.EqualFold(strings.TrimSpace(value.Optional), "true") {
		return ScopeOptional
	}
	switch strings.ToLower(strings.TrimSpace(value.Scope)) {
	case "test":
		return ScopeTest
	case "provided", "system", "import":
		return ScopeBuild
	default:
		return ScopeRuntime
	}
}
