package analyze

import (
	"path/filepath"
	"testing"
)

func TestScanKotlinScript(t *testing.T) {
	rules := mustLoadDefaultRules(t)
	result, err := Scan("../../testdata/kotlin-script", nil, rules)
	if err != nil || len(result.Sources) != 1 {
		t.Fatal(result, err)
	}
	s := sourceForPath(t, result, "example.main.kts")
	if s.Detector != "kotlin-script" || s.Analysis.Extraction != ExtractionComplete || len(s.Dependencies) != 2 {
		t.Fatal(s)
	}
	d := dependencyByName(t, s.Dependencies, "org.example:tools")
	if d.VersionConstraint != "v2" || d.Raw != "org.example:tools:v2" || d.PackageType != "maven" || d.SourceGroup != "@file:DependsOn" || d.Scope != ScopeRuntime || d.Relationship != RelationshipDirect {
		t.Fatal(d)
	}
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "other.kts"), `@file:DependsOn("a:b:1")`)
	got, err := Scan(root, nil, rules)
	if err != nil || len(got.Sources) != 0 {
		t.Fatal(got, err)
	}
}
