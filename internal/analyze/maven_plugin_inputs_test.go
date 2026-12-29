package analyze

import "testing"

func TestMavenPluginInputCoordinates(t *testing.T) {
	const input = `<groupId>demo</groupId><artifactId>input</artifactId><version>${tools}</version><classifier>bin</classifier>`
	const props = `<properties><tools>1.2</tools></properties>`
	for _, tc := range []struct{ group, plugin, start, end, suffix string }{
		{"de.qaware.maven", "go-offline-maven-plugin", "<dynamicDependencies><DynamicDependency>", "</DynamicDependency></dynamicDependencies>", "dynamicDependencies"},
		{"org.moditect", "moditect-maven-plugin", "<modules><module><artifact>", "</artifact></module></modules>", "modules"},
		{"org.xolstice.maven.plugins", "protobuf-maven-plugin", "<protocPlugins><protocPlugin>", "</protocPlugin></protocPlugins>", "protocPlugins"},
		{"io.github.ascopes", "protobuf-maven-plugin", "<binaryMavenPlugins><binaryMavenPlugin>", "</binaryMavenPlugin></binaryMavenPlugins>", "binaryMavenPlugins"},
	} {
		config := "<configuration>" + tc.start + input + tc.end + "</configuration>"
		for _, body := range []string{config, "<executions><execution>" + config + "</execution></executions>"} {
			plugin := func(group string) string {
				return "<plugin><groupId>" + group + "</groupId><artifactId>" + tc.plugin + "</artifactId>" + body + "</plugin>"
			}
			pom := "<project>" + props + "<build><pluginManagement><plugins>" + plugin(tc.group) + plugin("unknown") +
				"</plugins></pluginManagement></build><reporting><plugins>" + plugin(tc.group) + "</plugins></reporting></project>"
			got, err := (mavenPOMParser{}).Analyze("pom.xml", []byte(pom))
			if err != nil || len(got.Dependencies) != 4 || got.Analysis.Extraction != ExtractionComplete {
				t.Fatalf("%s: %+v %v", tc.suffix, got, err)
			}
			d := dependencyByName(t, got.Dependencies, "demo:input")
			assertDependency(t, d, d.Name, "1.2", "build.pluginManagement."+tc.suffix, RelationshipInconclusive, ScopeBuild)
			if d.Attributes["maven_plugin"] != tc.group+":"+tc.plugin || d.Attributes["classifier"] != "bin" || d.Raw != "demo:input:${tools}" {
				t.Fatal(d)
			}
		}
	}
}

func TestMavenJavadocReportInputs(t *testing.T) {
	const pom = `<project><profiles><profile><id>docs</id><reporting><plugins>
	<plugin><artifactId>maven-javadoc-plugin</artifactId>
	  <configuration><docletArtifacts><docletArtifact>
	    <groupId>demo</groupId><artifactId>doclet</artifactId><version>1</version>
	  </docletArtifact></docletArtifacts></configuration>
	  <reportSets><reportSet><configuration><additionalDependencies>
	    <additionalDependency><groupId>demo</groupId><artifactId>helpers</artifactId><version>2</version></additionalDependency>
	  </additionalDependencies></configuration></reportSet></reportSets>
	  <dependencies><dependency><groupId>demo</groupId><artifactId>ignored</artifactId></dependency></dependencies>
	</plugin></plugins></reporting></profile></profiles></project>`
	got, err := (mavenPOMParser{}).Analyze("pom.xml", []byte(pom))
	if err != nil || len(got.Dependencies) != 3 || got.Analysis.Extraction != ExtractionComplete {
		t.Fatalf("%+v %v", got, err)
	}
	for name, suffix := range map[string]string{"demo:doclet": "docletArtifacts", "demo:helpers": "additionalDependencies"} {
		d := dependencyByName(t, got.Dependencies, name)
		if d.SourceGroup != "profiles.docs.reporting.plugins."+suffix || d.Scope != ScopeBuild || d.Attributes["conditional"] != "true" || d.Attributes["maven_plugin"] != "org.apache.maven.plugins:maven-javadoc-plugin" {
			t.Fatal(d)
		}
	}
}
