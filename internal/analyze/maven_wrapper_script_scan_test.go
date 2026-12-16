package analyze

import (
	"path/filepath"
	"testing"
)

func TestScanMavenWrapperScript(t *testing.T) {
	rules := mustLoadDefaultRules(t)
	result, err := Scan("../../testdata/java/maven-wrapper-script", nil, rules)
	if err != nil || len(result.Sources) != 1 {
		t.Fatal(result, err)
	}
	s := sourceForPath(t, result, "mvnw")
	if s.Detector != "java-maven-wrapper-script" || s.Analysis.Extraction != ExtractionComplete || len(s.Dependencies) != 1 {
		t.Fatal(s)
	}
	d := dependencyByName(t, s.Dependencies, "org.apache.maven.wrapper:maven-wrapper")
	if d.Version != "3.3.4" || d.PackageType != "maven" || d.SourceGroup != "wrapper-script" || d.Scope != ScopeBuild || d.Relationship != RelationshipDirect {
		t.Fatal(d)
	}
	root := t.TempDir()
	const cmd = "@REM Apache Maven Wrapper startup batch script, version 3.3.2\r\nset props=maven-wrapper.properties\r\n"
	for _, name := range []string{"mvnw.cmd", "mvnw", "other.cmd"} {
		mustWriteFile(t, filepath.Join(root, "app", name), cmd)
	}
	got, err := Scan(root, nil, rules)
	if err != nil || len(got.Sources) != 1 {
		t.Fatal(got, err)
	}
	windows := sourceForPath(t, got, "app/mvnw.cmd")
	if dependencyByName(t, windows.Dependencies, d.Name).Version != "3.3.2" {
		t.Fatal(windows)
	}
}
