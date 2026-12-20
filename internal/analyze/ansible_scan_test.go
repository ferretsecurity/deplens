package analyze

import (
	"path/filepath"
	"testing"
)

func TestGalaxyCollectionScan(t *testing.T) {
	got, err := Scan(filepath.Join("..", "..", "testdata", "ansible", "galaxy"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, got, "galaxy.yml")
	if s.Detector != "ansible-galaxy" || len(s.Dependencies) != 2 || s.Analysis.Extraction != ExtractionComplete {
		t.Fatalf("%+v", s)
	}
	d := dependencyByName(t, s.Dependencies, "community.windows")
	if d.SourceGroup != "dependencies" || d.VersionConstraint != ">=1.0.0,<2.0.0" || d.OriginKind != OriginRegistry || d.PackageType != "generic" {
		t.Fatalf("%+v", d)
	}
}

func TestScanGalaxyGit(t *testing.T) {
	got, err := Scan(filepath.Join("..", "..", "testdata", "ansible", "git"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, got, "requirements.yml")
	if s.Analysis.Extraction != ExtractionComplete || len(s.Dependencies) != 2 {
		t.Fatal(s)
	}
	for name, ref := range map[string]string{"https://example.org/org/role.git": "main", "file:///example/collection": "devel"} {
		d := dependencyByName(t, s.Dependencies, name)
		if d.OriginKind != OriginGit || d.PackageType != "generic" || d.Attributes["source_ref"] != ref || d.Attributes["source_ref_kind"] != "revision" {
			t.Fatal(d)
		}
	}
}
