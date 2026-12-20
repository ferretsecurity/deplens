package analyze

import (
	"path/filepath"
	"testing"
)

func TestPulumiProjectScan(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "pulumi"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "Pulumi.yaml")
	if s.Detector != "pulumi-project" || len(s.Dependencies) != 1 {
		t.Fatalf("%+v", s)
	}
	d := s.Dependencies[0]
	if d.Name != "random" || d.Version != "4.12.0" || d.SourceGroup != "resources.pet" || d.Raw != "random:RandomPet" {
		t.Fatalf("%+v", d)
	}

	project := sourceForPath(t, result, "go/Pulumi.yml")
	if project.Detector != "pulumi-project" || project.Analysis != identifiedAnalysis() || len(project.Dependencies) != 0 {
		t.Fatalf("%+v", project)
	}
}
