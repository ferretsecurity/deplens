package analyze

import (
	"path/filepath"
	"testing"
)

func TestHelmValuesScan(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "helm-values"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "values.yaml")
	if s.Detector != "helm-values" || len(s.Dependencies) != 2 || s.Analysis.Extraction != ExtractionComplete {
		t.Fatalf("%+v", s)
	}
	for _, d := range s.Dependencies {
		switch d.SourceGroup {
		case "server.image":
			if d.Name != "registry.example.org:5000/team/server" || d.Version != "1.2" || d.PackageType != "docker" {
				t.Errorf("%+v", d)
			}
		case "sidecars[0].image":
			if d.Name != "busybox" || d.Attributes["digest"] == "" || d.Version != "" {
				t.Errorf("%+v", d)
			}
		default:
			t.Errorf("%+v", d)
		}
	}
}
