package analyze

import (
	"path/filepath"
	"testing"
)

func TestKustomizeImagesScan(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "kustomize"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "kustomization.yaml")
	if s.Detector != "kustomize-images" || len(s.Dependencies) != 1 {
		t.Fatalf("%+v", s)
	}
	d := s.Dependencies[0]
	if d.Name != "registry.example.com:5000/team/job" || d.PackageType != "docker" || d.Version != "2.0" || d.Attributes["digest"] != "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef" {
		t.Fatalf("%+v", d)
	}
}
