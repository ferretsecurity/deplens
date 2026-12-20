package analyze

import (
	"path/filepath"
	"testing"
)

func TestScanMavenExtensions(t *testing.T) {
	rules := mustLoadDefaultRules(t)
	result, err := Scan("../../testdata/java/maven-inputs/extensions", nil, rules)
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, ".mvn/extensions.xml")
	d := dependencyByName(t, s.Dependencies, "org.example:build-events")
	if s.Detector != "java-maven-extensions" || d.Scope != ScopeBuild || d.Relationship != RelationshipDirect || d.SourceGroup != "extensions" || d.PackageType != "maven" || d.VersionConstraint != "[1.2.3]" {
		t.Fatal(s)
	}
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "extensions.xml"), "<extensions/>")
	result, err = Scan(root, nil, rules)
	if err != nil || len(result.Sources) != 0 {
		t.Fatal(result, err)
	}
}
