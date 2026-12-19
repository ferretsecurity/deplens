package analyze

import (
	"path/filepath"
	"testing"
)

func TestScanMeteorPackage(t *testing.T) {
	rules := mustLoadDefaultRules(t)
	result, err := Scan("../../testdata/meteor", nil, rules)
	if err != nil || len(result.Sources) != 1 {
		t.Fatal(result, err)
	}
	s := sourceForPath(t, result, "package.js")
	if s.Detector != "meteor-package" || s.Analysis.Extraction != ExtractionComplete || len(s.Dependencies) != 2 {
		t.Fatal(s)
	}
	d := dependencyByName(t, s.Dependencies, "@example/tools")
	if d.VersionConstraint != "2.0.0" || d.Raw != "@example/tools@2.0.0" || d.PackageType != "npm" || d.SourceGroup != "Npm.depends" || d.Scope != ScopeRuntime || d.Relationship != RelationshipDirect {
		t.Fatal(d)
	}
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "other.js"), "Package.describe({}); Npm.depends({a:'1'});")
	mustWriteFile(t, filepath.Join(root, "package.js"), "// Package.describe({});\nNpm.depends({a:'1'});")
	got, err := Scan(root, nil, rules)
	if err != nil || len(got.Sources) != 0 {
		t.Fatal(got, err)
	}
}
