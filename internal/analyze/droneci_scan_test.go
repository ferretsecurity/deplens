package analyze

import (
	"path/filepath"
	"testing"
)

func TestScanDroneCI(t *testing.T) {
	rules := mustLoadDefaultRules(t)
	result, err := Scan("../../testdata/drone", nil, rules)
	if err != nil || len(result.Sources) != 1 {
		t.Fatal(result, err)
	}
	s := sourceForPath(t, result, ".drone.yml")
	if s.Detector != "droneci" || s.Analysis.Extraction != ExtractionComplete || len(s.Dependencies) != 2 {
		t.Fatal(s)
	}
	d := dependencyByName(t, s.Dependencies, "golang")
	if d.Version != "1.24" || d.PackageType != "docker" || d.SourceGroup != "steps[0].image" || d.Scope != ScopeBuild || d.Relationship != RelationshipDirect {
		t.Fatal(d)
	}
	root := t.TempDir()
	const body = "steps: [{image: redis:7}]"
	mustWriteFile(t, filepath.Join(root, "drone.yaml"), body)
	mustWriteFile(t, filepath.Join(root, "app", ".drone.yaml"), body)
	mustWriteFile(t, filepath.Join(root, ".woodpecker.yml"), "build: {image: ignored}")
	got, err := Scan(root, nil, rules)
	if err != nil || len(got.Sources) != 1 || got.Sources[0].Path != "app/.drone.yaml" {
		t.Fatal(got, err)
	}
}
