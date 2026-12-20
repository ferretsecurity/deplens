package analyze

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestMavenPOMDecodesNamedEntities(t *testing.T) {
	const pom = `<project><description>A&ndash;B&copy;&Alpha;&amp;&#x2013;<![CDATA[&ndash;]]></description></project>`
	var parsed struct {
		Description string `xml:"description"`
	}
	if err := unmarshalMavenPOM([]byte(pom), &parsed); err != nil {
		t.Fatal(err)
	}
	if want := "A–B©Α&–&ndash;"; parsed.Description != want {
		t.Fatalf("description = %q, want %q", parsed.Description, want)
	}
}

func TestMavenPOMRejectsInvalidXML(t *testing.T) {
	for _, tc := range []struct{ name, pom, message string }{
		{"unknown entity", `<project><description>&unknownEntity;</description></project>`, "invalid character entity"},
		{"HTML5-only entity", `<project><description>&NoBreak;</description></project>`, "invalid character entity"},
		{"missing semicolon", `<project><description>&ndash</description></project>`, "invalid character entity"},
		{"malformed XML", `<project><description>A&ndash;B</project>`, "closed by"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := (mavenPOMParser{}).Analyze("pom.xml", []byte(tc.pom))
			if err == nil || !strings.Contains(err.Error(), tc.message) {
				t.Fatalf("Analyze error = %v, want %q", err, tc.message)
			}
		})
	}
}

func TestMavenPOMEmptyAndMissingProperties(t *testing.T) {
	const project = `<project><properties><suffix/><empty.version> </empty.version><alias>${suffix}</alias></properties>`
	for _, tc := range []struct {
		name, artifact, version, wantName, wantVersion string
		extraction                                     ExtractionState
	}{
		{"empty suffix", "bundle${alias}_2.12", "1.3.0-SNAPSHOT", "example:bundle_2.12", "[1.3.0-SNAPSHOT]", ExtractionComplete},
		{"empty version", "bundle", "${empty.version}", "example:bundle", "", ExtractionComplete},
		{"missing suffix", "bundle${alias}${missing}_2.12", "1", "example:bundle${alias}${missing}_2.12", "[1]", ExtractionPartial},
		{"missing version", "bundle", "${missing}", "example:bundle", "${missing}", ExtractionPartial},
		{"missing project version", "bundle", "${project.version}", "example:bundle", "${project.version}", ExtractionPartial},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pom := project + "<dependencies><dependency><groupId>example</groupId><artifactId>" + tc.artifact +
				"</artifactId><version>" + tc.version + "</version></dependency></dependencies></project>"
			result, err := (mavenPOMParser{}).Analyze("pom.xml", []byte(pom))
			if err != nil {
				t.Fatal(err)
			}
			dep := dependencyByName(t, result.Dependencies, tc.wantName)
			assertDependency(t, dep, tc.wantName, tc.wantVersion, "dependencies", RelationshipDirect, ScopeRuntime)
			if dep.Raw != "example:"+tc.artifact+":"+tc.version || result.Analysis.Extraction != tc.extraction {
				t.Fatalf("dependency = %+v, analysis = %+v, diagnostics = %+v", dep, result.Analysis, result.Diagnostics)
			}
		})
	}
}

func TestMavenPOMEmptyArtifactIsIncomplete(t *testing.T) {
	const pom = `<project><properties><artifact/></properties>
  <dependencies>
    <dependency><groupId>example</groupId><artifactId>${artifact}</artifactId><version>1</version></dependency>
  </dependencies>
</project>`
	result, err := (mavenPOMParser{}).Analyze("pom.xml", []byte(pom))
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Dependencies) != 0 || len(result.Diagnostics) != 1 {
		t.Fatalf("result = %+v", result)
	}
}

func TestMavenPOMProfilePropertiesAreLocal(t *testing.T) {
	result, err := (mavenPOMParser{}).Analyze("pom.xml", []byte(`<project>
  <groupId>org.example</groupId>
  <properties><revision>1.0</revision><shared>${revision}</shared></properties>
  <dependencies><dependency><groupId>${project.groupId}</groupId><artifactId>root</artifactId><version>${shared}</version></dependency></dependencies>
  <profiles>
    <profile>
      <id>first</id>
      <properties><revision>2.0</revision><first.only>3.0</first.only><project.groupId>org.override</project.groupId></properties>
      <dependencies><dependency><groupId>${project.groupId}</groupId><artifactId>first</artifactId><version>${shared}</version></dependency></dependencies>
    </profile>
    <profile>
      <id>second</id>
      <dependencies><dependency><groupId>org.example</groupId><artifactId>second</artifactId><version>${shared}</version></dependency></dependencies>
    </profile>
    <profile>
      <id>third</id>
      <dependencies><dependency><groupId>org.example</groupId><artifactId>third</artifactId><version>${first.only}</version></dependency></dependencies>
    </profile>
  </profiles>
</project>`))
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	if result.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionPartial}) || len(result.Dependencies) != 4 {
		t.Fatalf("result = %+v", result)
	}
	assertDependency(t, dependencyByName(t, result.Dependencies, "org.example:root"), "org.example:root", "[1.0]", "dependencies", RelationshipDirect, ScopeRuntime)
	assertDependency(t, dependencyByName(t, result.Dependencies, "org.example:first"), "org.example:first", "[2.0]", "profiles.first.dependencies", RelationshipDirect, ScopeRuntime)
	assertDependency(t, dependencyByName(t, result.Dependencies, "org.example:second"), "org.example:second", "[1.0]", "profiles.second.dependencies", RelationshipDirect, ScopeRuntime)
	assertDependency(t, dependencyByName(t, result.Dependencies, "org.example:third"), "org.example:third", "${first.only}", "profiles.third.dependencies", RelationshipDirect, ScopeRuntime)
	root := dependencyByName(t, result.Dependencies, "org.example:root")
	if len(root.Attributes) != 0 {
		t.Fatalf("root attributes = %+v", root.Attributes)
	}
	if len(result.Diagnostics) != 1 || !strings.Contains(result.Diagnostics[0].Message, "profiles.third.dependencies") {
		t.Fatalf("diagnostics = %+v", result.Diagnostics)
	}
}

func TestMavenPOMProfileActivationIsPreserved(t *testing.T) {
	activation := `<activeByDefault>true</activeByDefault><jdk>[17,)</jdk><os><family>unix</family></os><property><name>benchmark</name><value>enabled</value></property><file><exists>benchmark.flag</exists></file>`
	result, err := (mavenPOMParser{}).Analyze("pom.xml", []byte(`<project><profiles>
  <profile><id>conditional</id><activation>`+activation+`</activation>
    <dependencies><dependency><groupId>org.example</groupId><artifactId>client</artifactId><version>1.0</version><scope>test</scope><classifier>tests</classifier></dependency></dependencies>
    <dependencyManagement><dependencies><dependency><groupId>org.example</groupId><artifactId>bom</artifactId><version>2.0</version><type>pom</type><scope>import</scope></dependency></dependencies></dependencyManagement>
  </profile>
  <profile><id>manual</id><dependencies><dependency><groupId>org.example</groupId><artifactId>manual</artifactId></dependency></dependencies></profile>
</profiles></project>`))
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	if result.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete}) || len(result.Dependencies) != 3 {
		t.Fatalf("result = %+v", result)
	}
	client := dependencyByName(t, result.Dependencies, "org.example:client")
	assertDependency(t, client, "org.example:client", "[1.0]", "profiles.conditional.dependencies", RelationshipDirect, ScopeTest)
	if want := (map[string]string{"profile": "conditional", "conditional": "true", "maven_activation": activation, "maven_scope": "test", "classifier": "tests"}); !reflect.DeepEqual(client.Attributes, want) {
		t.Fatalf("client attributes = %+v, want %+v", client.Attributes, want)
	}
	bom := dependencyByName(t, result.Dependencies, "org.example:bom")
	assertDependency(t, bom, "org.example:bom", "[2.0]", "profiles.conditional.dependencyManagement", RelationshipInconclusive, ScopeBuild)
	if want := (map[string]string{"profile": "conditional", "conditional": "true", "maven_activation": activation, "maven_scope": "import", "type": "pom"}); !reflect.DeepEqual(bom.Attributes, want) {
		t.Fatalf("bom attributes = %+v, want %+v", bom.Attributes, want)
	}
	manual := dependencyByName(t, result.Dependencies, "org.example:manual")
	if want := (map[string]string{"profile": "manual", "conditional": "true"}); !reflect.DeepEqual(manual.Attributes, want) {
		t.Fatalf("manual attributes = %+v, want %+v", manual.Attributes, want)
	}
}

func TestMavenPOMProfileMissingIDUsesStablePosition(t *testing.T) {
	result, err := (mavenPOMParser{}).Analyze("pom.xml", []byte(`<project><profiles>
  <profile><id>empty</id></profile>
  <profile><dependencies><dependency><groupId>org.example</groupId><artifactId>client</artifactId><version>1.0</version></dependency></dependencies></profile>
</profiles></project>`))
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	if result.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionPartial}) || len(result.Dependencies) != 1 {
		t.Fatalf("result = %+v", result)
	}
	dependency := result.Dependencies[0]
	if dependency.SourceGroup != "profiles[2].dependencies" || dependency.Attributes["profile"] != "[2]" || dependency.Attributes["conditional"] != "true" {
		t.Fatalf("dependency = %+v", dependency)
	}
	if len(result.Diagnostics) != 1 || !strings.Contains(result.Diagnostics[0].Message, "profiles[2]") || !strings.Contains(result.Diagnostics[0].Message, "id") {
		t.Fatalf("diagnostics = %+v", result.Diagnostics)
	}
}

func TestMavenPOMProfileInvalidDependenciesAreReported(t *testing.T) {
	result, err := (mavenPOMParser{}).Analyze("pom.xml", []byte(`<project><profiles><profile><id>broken</id>
  <dependencies>
    <dependency><groupId>org.example</groupId><artifactId>client</artifactId><version>${missing}</version></dependency>
    <dependency><groupId>org.example</groupId></dependency>
  </dependencies>
  <dependencyManagement><dependencies><dependency><groupId>${missing.group}</groupId><artifactId>bom</artifactId><version>2.0</version></dependency></dependencies></dependencyManagement>
</profile></profiles></project>`))
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	if result.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionPartial}) || len(result.Dependencies) != 2 || len(result.Diagnostics) != 3 {
		t.Fatalf("result = %+v", result)
	}
	client := dependencyByName(t, result.Dependencies, "org.example:client")
	if client.Raw != "org.example:client:${missing}" || client.VersionConstraint != "${missing}" {
		t.Fatalf("client = %+v", client)
	}
	bom := dependencyByName(t, result.Dependencies, "${missing.group}:bom")
	if bom.Raw != "${missing.group}:bom:2.0" || bom.Attributes["profile"] != "broken" {
		t.Fatalf("bom = %+v", bom)
	}
	for _, diagnostic := range result.Diagnostics {
		if diagnostic.Code != incompleteExtractionCode || !strings.Contains(diagnostic.Message, "profiles.broken.") {
			t.Fatalf("diagnostic = %+v", diagnostic)
		}
	}
}

func TestMavenPOMProfileMalformedXMLFails(t *testing.T) {
	_, err := (mavenPOMParser{}).Analyze("pom.xml", []byte(`<project><profiles><profile><id>broken</id><dependencies></profile></profiles></project>`))
	if err == nil {
		t.Fatal("Analyze accepted malformed profile XML")
	}
}

func TestMavenPOMProfilePlugins(t *testing.T) {
	result, err := (mavenPOMParser{}).Analyze("pom.xml", []byte(`<project>
  <properties><plugin.version>1</plugin.version></properties>
  <profiles><profile><id>docs</id><activation><jdk>17</jdk></activation>
    <properties><plugin.version>2</plugin.version><plugin.group>org.example</plugin.group></properties>
    <build>
      <plugins><plugin><groupId>${plugin.group}</groupId><artifactId>generator</artifactId><version>${plugin.version}</version></plugin></plugins>
      <pluginManagement><plugins><plugin><artifactId>managed</artifactId></plugin></plugins></pluginManagement>
    </build>
    <reporting><plugins><plugin><artifactId>report</artifactId><version>${unknown}</version></plugin></plugins></reporting>
  </profile></profiles>
</project>`))
	if err != nil {
		t.Fatal(err)
	}
	if result.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionPartial}) || len(result.Dependencies) != 3 || len(result.Diagnostics) != 1 {
		t.Fatalf("result = %+v", result)
	}
	generator := dependencyByName(t, result.Dependencies, "org.example:generator")
	assertDependency(t, generator, "org.example:generator", "[2]", "profiles.docs.build.plugins", RelationshipDirect, ScopeBuild)
	if generator.Raw != "${plugin.group}:generator:${plugin.version}" {
		t.Fatalf("raw = %q", generator.Raw)
	}
	managed := dependencyByName(t, result.Dependencies, "org.apache.maven.plugins:managed")
	assertDependency(t, managed, managed.Name, "", "profiles.docs.build.pluginManagement", RelationshipInconclusive, ScopeBuild)
	report := dependencyByName(t, result.Dependencies, "org.apache.maven.plugins:report")
	assertDependency(t, report, report.Name, "${unknown}", "profiles.docs.reporting.plugins", RelationshipDirect, ScopeBuild)
	for _, dep := range result.Dependencies {
		if dep.Attributes["profile"] != "docs" || dep.Attributes["conditional"] != "true" || dep.Attributes["maven_activation"] != "<jdk>17</jdk>" {
			t.Fatalf("attributes = %+v", dep.Attributes)
		}
	}
}

func TestMavenPOMBuildExtensionRequiresGroup(t *testing.T) {
	result, err := (mavenPOMParser{}).Analyze("pom.xml", []byte(`<project><build>
  <plugins><plugin><artifactId>maven-compiler-plugin</artifactId></plugin></plugins>
  <extensions><extension><artifactId>custom-extension</artifactId></extension></extensions>
</build></project>`))
	if err != nil {
		t.Fatal(err)
	}
	if result.Analysis.Extraction != ExtractionPartial || len(result.Dependencies) != 1 || len(result.Diagnostics) != 1 {
		t.Fatalf("result = %+v", result)
	}
	if result.Dependencies[0].Name != "org.apache.maven.plugins:maven-compiler-plugin" || !strings.Contains(result.Diagnostics[0].Message, "build.extensions") {
		t.Fatalf("result = %+v", result)
	}
}

func TestMavenPluginDependencyContexts(t *testing.T) {
	const plugin = `<plugin><groupId>${owner}</groupId><artifactId>compiler</artifactId>
 <dependencies><dependency><groupId>example</groupId><artifactId>helper</artifactId><version>${v}</version><scope>test</scope><classifier>extra</classifier></dependency></dependencies>
 <configuration><dependencies><dependency><artifactId>ignored</artifactId></dependency></dependencies></configuration></plugin>`
	build := "<build><plugins>" + plugin + "</plugins><pluginManagement><plugins>" + plugin + "</plugins></pluginManagement></build>"
	pom := "<project><properties><owner>tools</owner><v>1</v></properties>" + build + "<profiles><profile><id>docs</id><properties><owner>docs</owner><v>${missing}</v></properties>" + build + "</profile></profiles></project>"
	result, err := (mavenPOMParser{}).Analyze("pom.xml", []byte(pom))
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Dependencies) != 8 || result.Analysis.Extraction != ExtractionPartial || len(result.Diagnostics) != 2 {
		t.Fatalf("result = %+v", result)
	}
	want := map[string]Relationship{"build.plugins.dependencies": RelationshipDirect, "build.pluginManagement.dependencies": RelationshipInconclusive, "profiles.docs.build.plugins.dependencies": RelationshipDirect, "profiles.docs.build.pluginManagement.dependencies": RelationshipInconclusive}
	for _, dep := range result.Dependencies {
		if dep.Name != "example:helper" {
			continue
		}
		version, owner := "[1]", "tools:compiler"
		if strings.HasPrefix(dep.SourceGroup, "profiles.") {
			version, owner = "${v}", "docs:compiler"
			if dep.Attributes["profile"] != "docs" || dep.Attributes["conditional"] != "true" {
				t.Fatalf("profile = %+v", dep)
			}
		}
		assertDependency(t, dep, "example:helper", version, dep.SourceGroup, want[dep.SourceGroup], ScopeBuild)
		if dep.Attributes["maven_plugin"] != owner || dep.Attributes["maven_scope"] != "test" || dep.Attributes["classifier"] != "extra" || dep.Raw != "example:helper:${v}" {
			t.Fatalf("dependency = %+v", dep)
		}
		delete(want, dep.SourceGroup)
	}
	if len(want) > 0 {
		t.Fatalf("missing groups = %+v", want)
	}
	for _, d := range result.Diagnostics {
		if !strings.Contains(d.Message, "dependencies example:helper uses unresolved version expression") {
			t.Fatalf("diagnostic = %+v", d)
		}
	}
}

func TestMavenPOMStandaloneDoesNotLoadLocalParent(t *testing.T) {
	path := filepath.Join("..", "..", "testdata", "java", "maven-pom-inheritance", "modules", "child", "pom.xml")
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	result, err := (mavenPOMParser{}).Analyze(path, content)
	if err != nil {
		t.Fatal(err)
	}
	dep := dependencyByName(t, result.Dependencies, "${project.groupId}:${consumer}_${scala.version}")
	if dep.VersionConstraint != "${lib.version}" || result.Analysis.Extraction != ExtractionPartial {
		t.Fatalf("standalone reference = %+v, analysis = %+v", dep, result.Analysis)
	}
	for _, ref := range result.Dependencies {
		if ref.SourceGroup == "inherited.dependencies" || ref.Attributes["maven_declared_in"] != "" {
			t.Fatalf("standalone parser followed a parent: %+v", ref)
		}
	}
}

func TestMavenPOMParentCoordinateAliases(t *testing.T) {
	const project = "<artifactId>app</artifactId><version>2</version>"
	const dependencies = "<dependencies><dependency><groupId>${project.parent.groupId}</groupId>" +
		"<artifactId>${pom.parent.artifactId}-${project.artifactId}</artifactId>" +
		"<version>${project.parent.version}</version></dependency></dependencies>"
	for _, tc := range []struct {
		name, parent, wantName, wantVersion string
	}{
		{"declared", "<parent><groupId>example</groupId><artifactId>base</artifactId><version>1</version></parent>", "example:base-app", "[1]"},
		{"absent", "", "${project.parent.groupId}:${pom.parent.artifactId}-${project.artifactId}", "${project.parent.version}"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result, err := (mavenPOMParser{}).Analyze("pom.xml", []byte("<project>"+tc.parent+project+dependencies+"</project>"))
			if err != nil {
				t.Fatal(err)
			}
			dep := dependencyByName(t, result.Dependencies, tc.wantName)
			if dep.VersionConstraint != tc.wantVersion {
				t.Fatalf("dependency = %+v", dep)
			}
		})
	}
}

func TestMavenPOMUnprefixedParentAliases(t *testing.T) {
	const parent = "<parent><groupId>example</groupId><artifactId>base</artifactId><version>1</version></parent>"
	const dependency = `<dependencies><dependency><groupId>${parent.groupId}</groupId><artifactId>${parent.artifactId}</artifactId><version>${parent.version}</version></dependency></dependencies>`
	for _, tc := range []struct {
		name, model, wantName, wantVersion string
	}{
		{"declared parent", parent, "example:base", "[1]"},
		{"explicit property", parent + "<properties><parent.version>3</parent.version></properties>", "example:base", "[3]"},
		{"explicit empty property", parent + "<properties><parent.version/></properties>", "example:base", ""},
		{"missing parent", "", "${parent.groupId}:${parent.artifactId}", "${parent.version}"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pom := "<project>" + tc.model + "<groupId>child</groupId><artifactId>app</artifactId><version>2</version>" + dependency + "</project>"
			result, err := (mavenPOMParser{}).Analyze("pom.xml", []byte(pom))
			if err != nil {
				t.Fatal(err)
			}
			dep := dependencyByName(t, result.Dependencies, tc.wantName)
			if dep.VersionConstraint != tc.wantVersion {
				t.Fatalf("version constraint = %q, want %q", dep.VersionConstraint, tc.wantVersion)
			}
		})
	}
}

func TestMavenPOMManagedVersion(t *testing.T) {
	const ga = "<groupId>example</groupId><artifactId>lib</artifactId>"
	for _, tc := range []struct {
		name, managed, direct, constraint string
		applied                           bool
	}{
		{"default jar", "<type>jar</type><version>1</version>", "", "[1]", true},
		{"resolved key and range", "<type>${kind}</type><classifier>tests</classifier><version>[1,2)</version>", "<type>test-jar</type><classifier>tests</classifier>", "[1,2)", true},
		{"different type", "<type>pom</type><version>2</version>", "", "", false},
		{"different classifier", "<classifier>tests</classifier><version>2</version>", "", "", false},
		{"unresolved classifier", "<classifier>${unknown}</classifier><version>1</version>", "<classifier>${unknown}</classifier>", "", false},
		{"explicit version", "<version>1</version>", "<version>2</version>", "[2]", false},
		{"explicit expression", "<version>1</version>", "<version>${missing}</version>", "${missing}", false},
		{"unresolved management", "<version>${missing}</version>", "", "", false},
		{"imported BOM", "<type>pom</type><scope>import</scope><version>2</version>", "<type>pom</type>", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pom := "<project><properties><kind>test-jar</kind></properties>" +
				"<dependencies><dependency>" + ga + tc.direct + "</dependency></dependencies>" +
				"<dependencyManagement><dependencies><dependency>" + ga + tc.managed + "</dependency></dependencies></dependencyManagement></project>"
			result, err := (mavenPOMParser{}).Analyze("pom.xml", []byte(pom))
			if err != nil {
				t.Fatal(err)
			}
			if len(result.Dependencies) != 2 {
				t.Fatalf("references = %+v", result.Dependencies)
			}
			direct, managed := result.Dependencies[0], result.Dependencies[1]
			assertDependency(t, direct, "example:lib", tc.constraint, "dependencies", RelationshipDirect, ScopeRuntime)
			origin := direct.Attributes["maven_managed_by"]
			if tc.applied && (direct.Raw != "example:lib" || origin != "pom.xml#dependencyManagement") || !tc.applied && origin != "" {
				t.Fatalf("direct declaration = %+v", direct)
			}
			if managed.Relationship != RelationshipInconclusive || managed.SourceGroup != "dependencyManagement" {
				t.Fatalf("management declaration = %+v", managed)
			}
		})
	}
}

func TestMavenPOMManagedVersionProfileBoundaries(t *testing.T) {
	const ga = "<groupId>example</groupId><artifactId>lib</artifactId>"
	const deps = "<dependencies><dependency>" + ga + "</dependency></dependencies>"
	const manager = "<dependencyManagement><dependencies><dependency>" + ga + "<version>2</version></dependency></dependencies></dependencyManagement>"
	rootManager := strings.ReplaceAll(manager, "<artifactId>lib</artifactId>", "<artifactId>tool</artifactId>")
	pluginDeps := strings.ReplaceAll(deps, "<artifactId>lib</artifactId>", "<artifactId>tool</artifactId>")
	pom := "<project>" + deps + rootManager + "<profiles><profile><id>one</id>" + deps + manager +
		"</profile><profile><id>two</id>" + deps + "</profile></profiles>" +
		"<build><plugins><plugin><artifactId>plugin</artifactId>" + pluginDeps + "</plugin></plugins></build></project>"
	result, err := (mavenPOMParser{}).Analyze("pom.xml", []byte(pom))
	if err != nil {
		t.Fatal(err)
	}
	for _, ref := range result.Dependencies {
		switch ref.SourceGroup {
		case "profiles.one.dependencies":
			if ref.VersionConstraint != "[2]" || ref.Attributes["maven_managed_by"] != "pom.xml#profiles.one.dependencyManagement" || ref.Attributes["conditional"] != "true" {
				t.Fatalf("profile dependency = %+v", ref)
			}
		case "dependencies", "profiles.two.dependencies", "build.plugins.dependencies":
			if ref.VersionConstraint != "" {
				t.Fatalf("unexpected managed version = %+v", ref)
			}
		}
	}
}

func TestMavenParentBuildReference(t *testing.T) {
	result, err := (mavenPOMParser{}).Analyze("pom.xml", []byte(`<project>
 <parent><groupId>example</groupId><artifactId>base</artifactId>
 <version>${revision}</version><relativePath/></parent>
 <properties><revision>3.1</revision></properties></project>`))
	if err != nil || len(result.Dependencies) != 1 {
		t.Fatalf("%+v %v", result, err)
	}
	d := result.Dependencies[0]
	if d.Name != "example:base" || d.Raw != "example:base:${revision}" || d.VersionConstraint != "[3.1]" || d.SourceGroup != "parent" || d.Scope != ScopeBuild {
		t.Fatalf("%+v", d)
	}
}

func TestMavenCompilerProcessorContexts(t *testing.T) {
	const config = `<configuration><annotationProcessorPaths>
 <processorPath><groupId>demo</groupId><artifactId>proc</artifactId><version>${v}</version><classifier>extra</classifier></processorPath>
 <annotationProcessorPath><groupId>demo</groupId><artifactId>bare</artifactId></annotationProcessorPath>
 <ignored><groupId>demo</groupId><artifactId>wrong</artifactId></ignored>
 </annotationProcessorPaths></configuration>`
	const compiler = "<artifactId>maven-compiler-plugin</artifactId>"
	plugins := "<plugin>" + compiler + config + "</plugin><plugin><groupId>other</groupId>" + compiler + config + "</plugin><plugin><artifactId>other</artifactId>" + config + "</plugin>"
	pom := `<project><properties><v>1</v></properties><profiles><profile><id>docs</id><properties><v>2</v></properties><build><pluginManagement><plugins>` + plugins + `</plugins></pluginManagement></build></profile></profiles><reporting><plugins><plugin>` + compiler + config + `</plugin></plugins></reporting></project>`
	result, err := (mavenPOMParser{}).Analyze("pom.xml", []byte(pom))
	if err != nil || len(result.Dependencies) != 6 {
		t.Fatal(result, err)
	}
	got := map[string]string{}
	for _, d := range result.Dependencies {
		if !strings.HasPrefix(d.Name, "demo:") {
			continue
		}
		if d.Relationship != RelationshipInconclusive || d.Scope != ScopeBuild || d.SourceGroup != "profiles.docs.build.pluginManagement.annotationProcessorPaths" || d.Attributes["conditional"] != "true" || d.Attributes["maven_plugin"] != "org.apache.maven.plugins:maven-compiler-plugin" {
			t.Fatal(d)
		}
		if d.Name == "demo:proc" && d.Attributes["classifier"] != "extra" {
			t.Fatal(d)
		}
		got[d.Name] = d.VersionConstraint
	}
	if !reflect.DeepEqual(got, map[string]string{"demo:proc": "[2]", "demo:bare": ""}) {
		t.Fatal(got)
	}
}

func TestMavenArtifactItemContexts(t *testing.T) {
	const config = `<configuration><artifactItems>
 <artifactItem><groupId>example</groupId><artifactId>tool</artifactId><version>${v}</version><type>zip</type><classifier>bin</classifier></artifactItem>
 <artifactItem><groupId>example</groupId><artifactId>data</artifactId><destFileName>other.jar</destFileName></artifactItem>
 </artifactItems></configuration>`
	const plugin = "<artifactId>maven-dependency-plugin</artifactId>"
	plugins := "<plugin>" + plugin + config + "</plugin><plugin><groupId>custom</groupId>" + plugin + config + "</plugin><plugin><artifactId>other</artifactId>" + config + "</plugin>"
	pom := `<project><properties><v>1</v></properties><profiles><profile><id>docs</id><properties><v>2</v></properties><build><pluginManagement><plugins>` + plugins + `</plugins></pluginManagement></build></profile></profiles><reporting><plugins><plugin>` + plugin + config + `</plugin></plugins></reporting></project>`
	result, err := (mavenPOMParser{}).Analyze("pom.xml", []byte(pom))
	if err != nil || len(result.Dependencies) != 6 {
		t.Fatal(result, err)
	}
	got := map[string]string{}
	for _, d := range result.Dependencies {
		if !strings.HasPrefix(d.Name, "example:") {
			continue
		}
		if d.Relationship != RelationshipInconclusive || d.Scope != ScopeBuild || d.SourceGroup != "profiles.docs.build.pluginManagement.artifactItems" || d.Attributes["conditional"] != "true" || d.Attributes["maven_plugin"] != "org.apache.maven.plugins:maven-dependency-plugin" {
			t.Fatal(d)
		}
		if d.Name == "example:tool" && (d.Attributes["classifier"] != "bin" || d.Attributes["type"] != "zip") {
			t.Fatal(d)
		}
		got[d.Name] = d.VersionConstraint
	}
	if !reflect.DeepEqual(got, map[string]string{"example:tool": "[2]", "example:data": ""}) {
		t.Fatal(got)
	}
}

func TestMavenPluginConfigurationArtifacts(t *testing.T) {
	const config = `<configuration>
 <signature><groupId>org.example</groupId><artifactId>api</artifactId><version>${api.version}</version></signature>
 <reportPlugins><plugin><groupId>org.example</groupId><artifactId>report</artifactId><version>2</version></plugin></reportPlugins>
 </configuration>`
	for _, tc := range []struct{ group, id, artifact, field, version string }{
		{"org.codehaus.mojo", "animal-sniffer-maven-plugin", "org.example:api", "signature", "[1.0]"},
		{"org.apache.maven.plugins", "maven-site-plugin", "org.example:report", "reportPlugins", "[2]"},
		{"other", "animal-sniffer-maven-plugin", "", "", ""},
		{"other", "maven-site-plugin", "", "", ""},
	} {
		for _, body := range []string{config, "<executions><execution>" + config + "</execution></executions>"} {
			pom := "<project><properties><api.version>1.0</api.version></properties><build><plugins><plugin><groupId>" + tc.group + "</groupId><artifactId>" + tc.id + "</artifactId>" + body + "</plugin></plugins></build></project>"
			got, err := (mavenPOMParser{}).Analyze("pom.xml", []byte(pom))
			if err != nil {
				t.Fatal(err)
			}
			if tc.artifact == "" {
				if len(got.Dependencies) != 1 {
					t.Fatal(got)
				}
				continue
			}
			d := dependencyByName(t, got.Dependencies, tc.artifact)
			if len(got.Dependencies) != 2 || d.Attributes["maven_plugin"] != tc.group+":"+tc.id || d.SourceGroup != "build.plugins."+tc.field || d.VersionConstraint != tc.version || d.Scope != ScopeBuild {
				t.Fatal(got)
			}
		}
	}
}
