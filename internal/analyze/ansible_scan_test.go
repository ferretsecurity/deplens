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
