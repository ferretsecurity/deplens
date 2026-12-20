package analyze

import "testing"

func TestMavenBootInputs(t *testing.T) {
	for _, bad := range []string{"file:///tmp/java", "https://example.com/image", "${image}", "org/tool@sha256:no", "org/tool:bad tag", "../local", "docker://example/tool@1.2.3"} {
		if _, ok := mavenBootInput(bad, true); ok {
			t.Errorf("accepted %q", bad)
		}
	}
	if _, ok := mavenBootInput("org/tool@1.2.3", false); ok {
		t.Error("builder must be an image")
	}
}

func TestMavenBootExecutionContext(t *testing.T) {
	const pom = `<project><build><pluginManagement><plugins>
 <plugin><groupId>other</groupId><artifactId>spring-boot-maven-plugin</artifactId>
 <configuration><image><builder>ignore/me</builder></image></configuration></plugin>
 <plugin><groupId>org.springframework.boot</groupId><artifactId>spring-boot-maven-plugin</artifactId>
 <executions><execution><configuration><image><builder>org/build</builder><runImage>${missing}</runImage></image></configuration></execution></executions>
 </plugin></plugins></pluginManagement></build></project>`
	result, err := (mavenPOMParser{}).Analyze("pom.xml", []byte(pom))
	if err != nil || len(result.Dependencies) != 3 || result.Analysis.Extraction != ExtractionPartial {
		t.Fatalf("%+v %v", result, err)
	}
	for _, d := range result.Dependencies {
		if d.Name == "org/build" && d.Relationship == RelationshipInconclusive && d.SourceGroup == "build.pluginManagement.image.builder" {
			return
		}
	}
	t.Fatalf("missing managed builder in %+v", result.Dependencies)
}
