package analyze

import (
	"path/filepath"
	"testing"
)

func TestHomeAssistantScan(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "home-assistant"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "custom_components/demo/manifest.json")
	if s.Detector != "home-assistant" || s.Analysis.Extraction != ExtractionComplete || len(s.Dependencies) != 1 {
		t.Fatalf("%+v", s)
	}
	d := s.Dependencies[0]
	if d.Name != "demo.client" || d.PackageType != "pypi" || d.VersionConstraint != "==1.2.3" || d.SourceGroup != "requirements" || d.Scope != ScopeRuntime {
		t.Fatalf("%+v", d)
	}
}
