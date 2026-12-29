package analyze

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/text/encoding/charmap"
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
	XMLName xml.Name `xml:"parent"`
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

type mavenProcessorPaths struct {
	Paths                    []mavenDependency `xml:"path"`
	ProcessorPaths           []mavenDependency `xml:"processorPath"`
	AnnotationProcessorPaths []mavenDependency `xml:"annotationProcessorPath"`
}

type mavenPluginInputs struct {
	Signatures             []mavenDependency     `xml:"signature"`
	ReportPlugins          []mavenDependency     `xml:"reportPlugins>plugin"`
	Images                 []mavenBootImage      `xml:"image"`
	ArtifactItems          []mavenDependency     `xml:"artifactItems>artifactItem"`
	Processors             []mavenProcessorPaths `xml:"annotationProcessorPaths"`
	DynamicDependencies    []mavenDependency     `xml:"dynamicDependencies>DynamicDependency"`
	ModuleArtifacts        []mavenDependency     `xml:"modules>module>artifact"`
	Doclets                []mavenDependency     `xml:"docletArtifacts>docletArtifact"`
	AdditionalDependencies []mavenDependency     `xml:"additionalDependencies>additionalDependency"`
	ProtocPlugins          []mavenDependency     `xml:"protocPlugins>protocPlugin"`
	BinaryMavenPlugins     []mavenDependency     `xml:"binaryMavenPlugins>binaryMavenPlugin"`
}

type mavenBuildDeclaration struct {
	mavenCoordinate
	Dependencies   []mavenDependency   `xml:"dependencies>dependency"`
	Configurations []mavenPluginInputs `xml:"configuration"`
	Executions     []mavenPluginInputs `xml:"executions>execution>configuration"`
	ReportSets     []mavenPluginInputs `xml:"reportSets>reportSet>configuration"`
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

func unmarshalMavenPOM(content []byte, target any) error {
	decoder := xml.NewDecoder(bytes.NewReader(content))
	// Maven's model reader recognizes the HTML 4 named entities by default.
	decoder.Entity = xml.HTMLEntity
	decoder.CharsetReader = func(label string, input io.Reader) (io.Reader, error) {
		if !strings.EqualFold(label, "ISO-8859-1") {
			return nil, fmt.Errorf("unsupported Maven POM encoding %q", label)
		}
		return charmap.ISO8859_1.NewDecoder().Reader(input), nil
	}
	return decoder.Decode(target)
}

func (parser mavenPOMParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	var pom mavenPOM
	if err := unmarshalMavenPOM(content, &pom); err != nil {
		return sourceAnalyzerResult{}, fmt.Errorf("parse Maven POM %q: %w", path, err)
	}
	if pom.XMLName.Local != "project" {
		return sourceAnalyzerResult{}, nil
	}

	var inherited mavenInheritedModel
	pomPath := filepath.Base(path)
	if parser.parents != nil {
		if relative, err := filepath.Rel(parser.parents.root.Name(), path); err == nil && filepath.IsLocal(relative) {
			pomPath = filepath.ToSlash(relative)
			inherited = parser.parents.inheritance(relative, pom.mavenPOMModel)
		}
	}
	properties := mavenPOMProperties(pom.mavenPOMModel, inherited.properties, nil)
	management := append(inherited.management, mavenDependencySource{pom.DependencyManagement.Dependencies, pomPath + "#dependencyManagement"})
	dependencies := make([]DependencyReference, 0, pom.referenceCount()+len(pom.BuildExtensions))
	incomplete := make([]string, 0)
	projectDependencies := slices.Clone(inherited.dependencies)
	for index := range projectDependencies {
		projectDependencies[index].location += "#dependencies"
	}
	projectDependencies = append(projectDependencies, mavenDependencySource{pom.Dependencies, pomPath + "#dependencies"})
	dependencies, incomplete = pom.appendReferences(dependencies, incomplete, "", properties, management, projectDependencies)
	dependencies, incomplete = appendMavenInheritedDependencies(dependencies, incomplete, pom.Dependencies, inherited.dependencies, properties, management)
	dependencies, incomplete = appendMavenBuildReferences(dependencies, incomplete, pom.BuildExtensions, "build.extensions", RelationshipDirect, "", false, properties, mavenPluginVersions{})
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
		profileProperties := mavenPOMProperties(pom.mavenPOMModel, inherited.properties, profile.Properties)
		profileManagement := append(slices.Clone(management), mavenDependencySource{profile.DependencyManagement.Dependencies, pomPath + "#" + group + ".dependencyManagement"})
		profileDependencies := append(slices.Clone(projectDependencies), mavenDependencySource{profile.Dependencies, pomPath + "#" + group + ".dependencies"})
		dependencies, incomplete = profile.appendReferences(dependencies, incomplete, group+".", profileProperties, profileManagement, profileDependencies)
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
	if pom.Parent != (mavenParent{}) {
		dependencies, incomplete = appendMavenReference(dependencies, incomplete, pom.Parent.mavenCoordinate, DependencyReference{
			SourceGroup: "parent", Relationship: RelationshipDirect, Scope: ScopeBuild,
		}, properties)
	}
	hasLocalIncomplete := len(incomplete) > 0
	if inherited.warning != "" {
		incomplete = append(incomplete, inherited.warning)
	}
	result := semanticAnalyzerResult(dependencies, incomplete)
	if len(dependencies) == 0 && !hasLocalIncomplete && inherited.warning != "" {
		result.Analysis = SourceAnalysis{Presence: PresenceUnknown, Extraction: ExtractionUnsupported}
	}
	return result, nil
}

func (declarations mavenDeclarations) referenceCount() int {
	return len(declarations.Dependencies) + len(declarations.DependencyManagement.Dependencies) + len(declarations.BuildPlugins) + len(declarations.ManagedPlugins) + len(declarations.ReportingPlugins)
}

func (declarations mavenDeclarations) appendReferences(dependencies []DependencyReference, incomplete []string, prefix string, properties mavenInterpolationProperties, management, projectDependencies []mavenDependencySource) ([]DependencyReference, []string) {
	versions := mavenManagedVersions(management, properties)
	pluginVersions := mavenPluginVersions{managed: versions, management: management, project: projectDependencies}
	if len(declarations.Dependencies) > 0 {
		dependencies, incomplete = appendMavenDependencies(dependencies, incomplete, declarations.Dependencies, prefix+"dependencies", RelationshipDirect, "", properties, versions)
	}
	dependencies, incomplete = appendMavenDependencies(dependencies, incomplete, declarations.DependencyManagement.Dependencies, prefix+"dependencyManagement", RelationshipInconclusive, "", properties, nil)
	dependencies, incomplete = appendMavenBuildReferences(dependencies, incomplete, declarations.BuildPlugins, prefix+"build.plugins", RelationshipDirect, "org.apache.maven.plugins", true, properties, pluginVersions)
	dependencies, incomplete = appendMavenBuildReferences(dependencies, incomplete, declarations.ManagedPlugins, prefix+"build.pluginManagement", RelationshipInconclusive, "org.apache.maven.plugins", true, properties, pluginVersions)
	return appendMavenBuildReferences(dependencies, incomplete, declarations.ReportingPlugins, prefix+"reporting.plugins", RelationshipDirect, "org.apache.maven.plugins", false, properties, pluginVersions)
}

type mavenInterpolationProperties map[string]mavenPropertyValue

type mavenPropertyValue struct {
	text      string
	available bool
}

func (properties mavenInterpolationProperties) setModelValue(key, value string) {
	value = strings.TrimSpace(value)
	// Keep model aliases reserved when matching a shared parent version expression.
	properties[key] = mavenPropertyValue{text: value, available: value != ""}
}

func mavenPOMProperties(pom mavenPOMModel, inherited, overrides mavenProperties) mavenInterpolationProperties {
	properties := make(mavenInterpolationProperties, len(inherited)+len(pom.Properties)+len(overrides)+15)
	// Maven checks explicit properties before unprefixed model expressions.
	properties.setModelValue("parent.groupId", pom.Parent.GroupID)
	properties.setModelValue("parent.artifactId", pom.Parent.ArtifactID)
	properties.setModelValue("parent.version", pom.Parent.Version)
	for _, declarations := range []mavenProperties{inherited, pom.Properties, overrides} {
		for key, value := range declarations {
			properties[key] = mavenPropertyValue{text: value, available: true}
		}
	}
	groupID := strings.TrimSpace(pom.GroupID)
	if groupID == "" {
		groupID = pom.Parent.GroupID
	}
	version := strings.TrimSpace(pom.Version)
	if version == "" {
		version = pom.Parent.Version
	}
	for _, key := range []string{"project.groupId", "pom.groupId"} {
		properties.setModelValue(key, groupID)
	}
	for _, key := range []string{"project.artifactId", "pom.artifactId"} {
		properties.setModelValue(key, pom.ArtifactID)
	}
	for _, key := range []string{"project.version", "pom.version"} {
		properties.setModelValue(key, version)
	}
	for _, prefix := range []string{"project.parent.", "pom.parent."} {
		properties.setModelValue(prefix+"groupId", pom.Parent.GroupID)
		properties.setModelValue(prefix+"artifactId", pom.Parent.ArtifactID)
		properties.setModelValue(prefix+"version", pom.Parent.Version)
	}
	return properties
}

type mavenDependencyKey struct {
	group, artifact, packageType, classifier string
}

type mavenDependencySource struct {
	dependencies []mavenDependency
	location     string
}

type mavenManagedVersion struct {
	constraint string
	location   string
}

type mavenPluginVersions struct {
	managed    map[mavenDependencyKey]mavenManagedVersion
	management []mavenDependencySource
	project    []mavenDependencySource
}

func mavenManagedVersions(sources []mavenDependencySource, properties mavenInterpolationProperties) map[mavenDependencyKey]mavenManagedVersion {
	versions := make(map[mavenDependencyKey]mavenManagedVersion)
	for _, source := range sources {
		for _, declaration := range source.dependencies {
			key, ok := mavenDependencyIdentity(declaration, properties)
			if !ok {
				continue
			}
			delete(versions, key)
			scope, scopeOK := resolveMavenValue(declaration.Scope, properties)
			version, versionOK := resolveMavenValue(declaration.Version, properties)
			if scopeOK && scope != "import" && versionOK && version != "" {
				versions[key] = mavenManagedVersion{version, source.location}
			}
		}
	}
	return versions
}

func mavenArtifactItemVersions(items []mavenDependency, properties mavenInterpolationProperties, versions mavenPluginVersions) map[mavenDependencyKey]mavenManagedVersion {
	selected := make(map[mavenDependencyKey]mavenManagedVersion)
	for _, item := range items {
		if strings.TrimSpace(item.Version) != "" {
			continue
		}
		key, ok := mavenDependencyIdentity(item, properties)
		if !ok {
			continue
		}
		// The dependency plugin tries exact project and management matches before
		// repeating those searches using only groupId and artifactId.
		for _, loose := range []bool{false, true} {
			version, found := findMavenArtifactItemVersion(key, versions.project, properties, versions.managed, loose)
			if !found {
				version, found = findMavenArtifactItemVersion(key, versions.management, properties, nil, loose)
			}
			if found {
				if version.constraint != "" {
					selected[key] = version
				}
				break
			}
		}
	}
	return selected
}

func findMavenArtifactItemVersion(key mavenDependencyKey, sources []mavenDependencySource, properties mavenInterpolationProperties, managed map[mavenDependencyKey]mavenManagedVersion, loose bool) (mavenManagedVersion, bool) {
	// Local and profile declarations precede inherited declarations. Within a
	// declaration list Maven uses the first match, so never iterate a map.
	for _, source := range slices.Backward(sources) {
		for _, declaration := range source.dependencies {
			candidate, ok := mavenDependencyIdentity(declaration, properties)
			if !ok || candidate.group != key.group || candidate.artifact != key.artifact || (!loose && candidate != key) {
				continue
			}
			scope, scopeOK := resolveMavenValue(declaration.Scope, properties)
			if !scopeOK || scope == "import" {
				continue
			}
			if strings.TrimSpace(declaration.Version) == "" {
				if version, found := managed[candidate]; found {
					return version, true
				}
				continue
			}
			version, versionOK := resolveMavenValue(declaration.Version, properties)
			if !versionOK || version == "" {
				// An explicit unresolved version must not silently select another declaration.
				return mavenManagedVersion{}, true
			}
			return mavenManagedVersion{version, source.location}, true
		}
	}
	return mavenManagedVersion{}, false
}

func mavenDependencyIdentity(dependency mavenDependency, properties mavenInterpolationProperties) (mavenDependencyKey, bool) {
	group, groupOK := resolveMavenValue(dependency.GroupID, properties)
	artifact, artifactOK := resolveMavenValue(dependency.ArtifactID, properties)
	packageType, typeOK := resolveMavenValue(dependency.Type, properties)
	classifier, classifierOK := resolveMavenValue(dependency.Classifier, properties)
	if packageType == "" {
		packageType = "jar"
	}
	return mavenDependencyKey{group, artifact, packageType, classifier}, groupOK && artifactOK && typeOK && classifierOK && group != "" && artifact != ""
}

func appendMavenInheritedDependencies(dependencies []DependencyReference, incomplete []string, local []mavenDependency, sources []mavenDependencySource, properties mavenInterpolationProperties, management []mavenDependencySource) ([]DependencyReference, []string) {
	if len(sources) == 0 {
		return dependencies, incomplete
	}
	seen := make(map[mavenDependencyKey]bool)
	for _, declaration := range local {
		if key, ok := mavenDependencyIdentity(declaration, properties); ok {
			seen[key] = true
		} else {
			_, typeOK := resolveMavenValue(declaration.Type, properties)
			_, classifierOK := resolveMavenValue(declaration.Classifier, properties)
			if !typeOK || !classifierOK {
				incomplete = append(incomplete, "dependencies contains an unresolved type or classifier; inherited dependency precedence may be incomplete")
			}
		}
	}
	versions := mavenManagedVersions(management, properties)
	for _, source := range slices.Backward(sources) {
		selected := make([]mavenDependency, 0, len(source.dependencies))
		for _, declaration := range source.dependencies {
			key, ok := mavenDependencyIdentity(declaration, properties)
			if !ok || !seen[key] {
				selected = append(selected, declaration)
				if !ok {
					incomplete = append(incomplete, fmt.Sprintf("%s contains an inherited dependency with an incomplete Maven identity", source.location))
				}
			}
		}
		for _, declaration := range selected {
			if key, ok := mavenDependencyIdentity(declaration, properties); ok {
				seen[key] = true
			}
		}
		start := len(dependencies)
		dependencies, incomplete = appendMavenDependencies(dependencies, incomplete, selected, "inherited.dependencies", RelationshipDirect, "", properties, versions)
		for index := start; index < len(dependencies); index++ {
			if dependencies[index].Attributes == nil {
				dependencies[index].Attributes = make(map[string]string)
			}
			dependencies[index].Attributes["maven_declared_in"] = source.location
		}
	}
	return dependencies, incomplete
}

func appendMavenDependencies(dependencies []DependencyReference, incomplete []string, values []mavenDependency, group string, relationship Relationship, plugin string, properties mavenInterpolationProperties, managedVersions map[mavenDependencyKey]mavenManagedVersion) ([]DependencyReference, []string) {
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
		if len(managedVersions) > 0 && strings.TrimSpace(value.Version) == "" {
			if key, ok := mavenDependencyIdentity(value, properties); ok {
				if managed, exists := managedVersions[key]; exists {
					dependency.VersionConstraint = managed.constraint
					attributes["maven_managed_by"] = managed.location
				}
			}
		}
		if len(attributes) > 0 {
			dependency.Attributes = attributes
		}
		dependencies, incomplete = appendMavenReference(dependencies, incomplete, value.mavenCoordinate, dependency, properties)
	}
	return dependencies, incomplete
}

func appendMavenBuildReferences(dependencies []DependencyReference, incomplete []string, values []mavenBuildDeclaration, group string, relationship Relationship, defaultGroup string, includeDependencies bool, properties mavenInterpolationProperties, versions mavenPluginVersions) ([]DependencyReference, []string) {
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
		if len(dependencies) == start {
			continue
		}
		plugin := dependencies[start].Name
		var configs []mavenPluginInputs
		switch {
		case includeDependencies:
			dependencies, incomplete = appendMavenDependencies(dependencies, incomplete, value.Dependencies, group+".dependencies", relationship, plugin, properties, nil)
			configs = slices.Concat(value.Configurations, value.Executions)
		case strings.HasSuffix(group, "reporting.plugins") && plugin == "org.apache.maven.plugins:maven-javadoc-plugin":
			configs = slices.Concat(value.Configurations, value.ReportSets)
		default:
			continue
		}
		add := func(suffix string, entries []mavenDependency) {
			dependencies, incomplete = appendMavenDependencies(dependencies, incomplete, entries, group+"."+suffix, relationship, plugin, properties, nil)
		}
		for _, cfg := range configs {
			switch plugin {
			case "org.springframework.boot:spring-boot-maven-plugin":
				for _, image := range cfg.Images {
					dependencies, incomplete = appendMavenBootImage(dependencies, incomplete, image, group, relationship, plugin, properties)
				}
			case "org.apache.maven.plugins:maven-dependency-plugin":
				if len(cfg.ArtifactItems) != 0 {
					artifactVersions := mavenArtifactItemVersions(cfg.ArtifactItems, properties, versions)
					dependencies, incomplete = appendMavenDependencies(dependencies, incomplete, cfg.ArtifactItems, group+".artifactItems", relationship, plugin, properties, artifactVersions)
				}
			case "org.codehaus.mojo:animal-sniffer-maven-plugin":
				add("signature", cfg.Signatures)
			case "org.apache.maven.plugins:maven-site-plugin":
				add("reportPlugins", cfg.ReportPlugins)
			case "org.apache.maven.plugins:maven-compiler-plugin":
				for _, paths := range cfg.Processors {
					processors := slices.Concat(paths.Paths, paths.ProcessorPaths, paths.AnnotationProcessorPaths)
					dependencies, incomplete = appendMavenDependencies(dependencies, incomplete, processors, group+".annotationProcessorPaths", relationship, plugin, properties, versions.managed)
				}
			case "org.apache.maven.plugins:maven-javadoc-plugin":
				add("docletArtifacts", cfg.Doclets)
				add("additionalDependencies", cfg.AdditionalDependencies)
			case "de.qaware.maven:go-offline-maven-plugin":
				add("dynamicDependencies", cfg.DynamicDependencies)
			case "org.moditect:moditect-maven-plugin":
				add("modules", cfg.ModuleArtifacts)
			case "org.xolstice.maven.plugins:protobuf-maven-plugin":
				add("protocPlugins", cfg.ProtocPlugins)
			case "io.github.ascopes:protobuf-maven-plugin":
				add("binaryMavenPlugins", cfg.BinaryMavenPlugins)
			}
		}
	}
	return dependencies, incomplete
}

func appendMavenReference(dependencies []DependencyReference, incomplete []string, value mavenCoordinate, dependency DependencyReference, properties mavenInterpolationProperties) ([]DependencyReference, []string) {
	rawGroup := strings.TrimSpace(value.GroupID)
	rawArtifact := strings.TrimSpace(value.ArtifactID)
	rawVersion := strings.TrimSpace(value.Version)
	group := dependency.SourceGroup
	resolvedGroup, groupOK := resolveMavenValue(rawGroup, properties)
	resolvedArtifact, artifactOK := resolveMavenValue(rawArtifact, properties)
	if (groupOK && resolvedGroup == "") || (artifactOK && resolvedArtifact == "") {
		incomplete = append(incomplete, fmt.Sprintf("%s contains a dependency without both groupId and artifactId", group))
		return dependencies, incomplete
	}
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
			dependency.VersionConstraint = resolvedVersion
		} else {
			dependency.VersionConstraint = rawVersion
			incomplete = append(incomplete, fmt.Sprintf("%s %s uses unresolved version expression %q", group, dependency.Name, rawVersion))
		}
	}
	return append(dependencies, dependency), incomplete
}

func resolveMavenValue(value string, properties mavenInterpolationProperties) (string, bool) {
	current := strings.TrimSpace(value)
	for range 16 {
		unresolved := false
		changed := false
		next := mavenPropertyExpression.ReplaceAllStringFunc(current, func(expression string) string {
			match := mavenPropertyExpression.FindStringSubmatch(expression)
			replacement := properties[match[1]]
			if !replacement.available {
				unresolved = true
				return expression
			}
			changed = true
			return replacement.text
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
