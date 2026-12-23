package analyze

import "testing"

func TestScanCloudFormationImages(t *testing.T) {
	result, err := Scan("../../testdata/cloudformation", nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "task.yaml")
	if s.Detector != "cloudformation-images" || len(s.Dependencies) != 1 {
		t.Fatalf("source: %+v", s)
	}
	d := s.Dependencies[0]
	if d.Name != "example/queue" || d.Version != "1.5" || d.SourceGroup != "Resources.Worker.Properties.ContainerDefinitions[0].Image" || d.PackageType != "docker" || d.Scope != ScopeRuntime || d.Relationship != RelationshipDirect {
		t.Fatalf("image: %+v", d)
	}
}
