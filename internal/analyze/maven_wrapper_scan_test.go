package analyze

import (
	"path/filepath"
	"testing"
)

func TestScanMavenWrapper(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "java", "maven-tool"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, ".mvn/wrapper/maven-wrapper.properties")
	if s.Detector != "java-maven-wrapper" || len(s.Dependencies) != 2 {
		t.Fatalf("%+v", s)
	}
	want := map[string]string{"org.apache.maven:apache-maven": "3.9.9", "org.apache.maven.wrapper:maven-wrapper": "3.3.2"}
	for _, d := range s.Dependencies {
		if want[d.Name] != d.Version || d.Version == "" || d.PackageType != "maven" || d.Scope != ScopeBuild || d.Attributes["source_url"] != d.Raw {
			t.Fatalf("%+v", d)
		}
		delete(want, d.Name)
	}
}
