package analyze

import "testing"

func TestScanAsdfTools(t *testing.T) {
	result, err := Scan("../../testdata/asdf", nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, ".tool-versions")
	if s.Detector != "asdf-tools" || len(s.Dependencies) != 3 || s.Analysis.Extraction != ExtractionComplete {
		t.Fatal(s)
	}
	d := s.Dependencies[0]
	if d.Name != "nodejs" || d.VersionConstraint != "22.1.0" || d.Version != "" || d.PackageType != "generic" || d.SourceGroup != "tool-versions" || d.Scope != ScopeBuild || d.Relationship != RelationshipDirect {
		t.Fatal(d)
	}
}
