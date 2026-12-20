package analyze

import (
	"path/filepath"
	"testing"
)

func TestScanMavenBoot(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "java", "maven-inputs", "boot"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "pom.xml")
	if len(s.Dependencies) != 4 || s.Analysis.Extraction != ExtractionComplete {
		t.Fatalf("%+v", s)
	}
	want := map[string]string{"example/builder": "1.0", "localhost:5000/example/run": "2", "example/tools": "3"}
	for _, d := range s.Dependencies {
		if d.Name == "org.springframework.boot:spring-boot-maven-plugin" {
			continue
		}
		if d.Scope != ScopeBuild || d.Relationship != RelationshipDirect || d.Attributes["maven_plugin"] != "org.springframework.boot:spring-boot-maven-plugin" || want[d.Name] != d.Version || d.Version == "" {
			t.Fatalf("%+v", d)
		}
		if d.PackageType != "docker" || d.Name == "example/tools" && d.Attributes["digest"] == "" {
			t.Fatalf("%+v", d)
		}
		delete(want, d.Name)
	}
	if len(want) != 0 {
		t.Fatal(want)
	}
}
