package analyze

import "testing"

func TestScanScalafmt(t *testing.T) {
	result, err := Scan("../../testdata/scalafmt", nil, mustLoadDefaultRules(t))
	if err != nil || len(result.Sources) != 1 {
		t.Fatal(result, err)
	}
	s := sourceForPath(t, result, ".scalafmt.conf")
	if s.Detector != "scalafmt" || s.Analysis.Extraction != ExtractionComplete || len(s.Dependencies) != 1 {
		t.Fatal(s)
	}
	d := dependencyByName(t, s.Dependencies, "scalameta/scalafmt")
	if d.PackageType != "github" || d.Raw != "3.8.6" || d.VersionConstraint != d.Raw || d.SourceGroup != "version" || d.Scope != ScopeBuild || d.Relationship != RelationshipDirect {
		t.Fatal(d)
	}
}
