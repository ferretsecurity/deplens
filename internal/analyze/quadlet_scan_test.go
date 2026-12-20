package analyze

import (
	"path/filepath"
	"testing"
)

func TestScanQuadlet(t *testing.T) {
	rules := mustLoadDefaultRules(t)
	result, err := Scan("../../testdata/quadlet", nil, rules)
	if err != nil || len(result.Sources) != 3 {
		t.Fatal(result, err)
	}
	for _, tt := range []struct{ path, name, version, group string }{
		{"db.container", "docker.io/library/postgres", "17", "Container.Image"},
		{"base.image", "registry.example:5000/org/base", "1.2", "Image.Image"},
		{"cache.volume", "cache.build", "", "Volume.Image"},
	} {
		s := sourceForPath(t, result, tt.path)
		if s.Detector != "quadlet" || len(s.Dependencies) != 1 || s.Analysis.Extraction != ExtractionComplete {
			t.Fatal(s)
		}
		d := dependencyByName(t, s.Dependencies, tt.name)
		if d.Version != tt.version || d.SourceGroup != tt.group {
			t.Fatal(d)
		}
		if tt.path == "cache.volume" {
			if d.OriginKind != OriginPath || d.PackageType != "generic" {
				t.Fatal(d)
			}
		} else if d.OriginKind != OriginRegistry || d.PackageType != "docker" {
			t.Fatal(d)
		}
	}
	root := t.TempDir()
	for _, p := range []string{"test.volume", "test.image", "test.container.bak", "test.ini"} {
		mustWriteFile(t, filepath.Join(root, p), "[Volume]\nDriver=local\nImage=hello\n[Container]\nImage=unrelated")
	}
	result, err = Scan(root, nil, rules)
	if err != nil || len(result.Sources) != 0 {
		t.Fatal(result, err)
	}
}
