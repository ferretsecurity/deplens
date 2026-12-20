package analyze

import (
	"path/filepath"
	"testing"
)

func TestHelmRequirementsScan(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "helm", "legacy"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "requirements.yaml")
	if s.Detector != "helm-requirements" || len(s.Dependencies) != 2 {
		t.Fatalf("%+v", s)
	}
	cache, shared := s.Dependencies[0], s.Dependencies[1]
	if cache.Name != "cache" || cache.VersionConstraint != "3.x.x" || cache.Attributes["source_url"] != "alias:stable" || shared.Attributes["source_path"] != "../shared" {
		t.Errorf("%+v", s.Dependencies)
	}
}
