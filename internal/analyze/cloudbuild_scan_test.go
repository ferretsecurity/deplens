package analyze

import "testing"

func TestScanCloudBuildImages(t *testing.T) {
	result, err := Scan("../../testdata/cloudbuild", nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "cloudbuild.yaml")
	if s.Detector != "google-cloud-build" || len(s.Dependencies) != 2 || s.Analysis.Extraction != ExtractionComplete {
		t.Fatal(s)
	}
	d := dependencyByName(t, s.Dependencies, "node")
	if d.Scope != ScopeBuild || d.PackageType != "docker" || d.Relationship != RelationshipDirect || d.Version != "22" || d.SourceGroup != "steps[1].name" {
		t.Fatal(d)
	}
	other := sourceForPath(t, result, "cloudbuild.yml")
	if other.Analysis.Extraction != ExtractionPartial || len(other.Dependencies) != 1 || other.Dependencies[0].Name != "registry.example.org:5000/org/builder" {
		t.Fatal(other)
	}
}
