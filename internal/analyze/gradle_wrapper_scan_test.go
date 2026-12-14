package analyze

import (
	"path/filepath"
	"testing"
)

func TestScanGradleWrapperVersion(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "java", "gradle-tool"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "gradle/wrapper/gradle-wrapper.properties")
	if s.Detector != "java-gradle-wrapper" || len(s.Dependencies) != 1 {
		t.Fatalf("%+v", s)
	}
	d := s.Dependencies[0]
	if d.Name != "gradle" || d.Version != "8.14.3" || d.PackageType != "generic" || d.Scope != ScopeBuild || d.Attributes["source_url"] != "https://services.gradle.org/distributions/gradle-8.14.3-bin.zip" {
		t.Fatalf("%+v", d)
	}
}
