package analyze

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSkaffoldImagesScan(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "skaffold"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "skaffold.yaml")
	if s.Detector != "skaffold-images" || s.Analysis.Extraction != ExtractionComplete || len(s.Dependencies) != 3 {
		t.Fatalf("%+v", s)
	}
	want := map[string]struct {
		group   string
		origin  OriginKind
		scope   DependencyScope
		version string
	}{
		"example/base":    {"build.artifacts[0].requires[0].image", OriginWorkspace, ScopeBuild, ""},
		"example/migrate": {"customActions[0].containers[0].image", OriginRegistry, ScopeBuild, "2"},
		"alpine":          {"profiles[0].verify[0].container.image", OriginRegistry, ScopeTest, "3.20"},
	}
	for _, dep := range s.Dependencies {
		w, ok := want[dep.Name]
		if !ok || dep.SourceGroup != w.group || dep.OriginKind != w.origin || dep.Scope != w.scope || dep.Version != w.version || dep.PackageType != "docker" {
			t.Fatalf("%+v", dep)
		}
		delete(want, dep.Name)
	}
}

func TestSkaffoldRequiredModuleScan(t *testing.T) {
	root := filepath.Join("..", "..", "testdata", "skaffold")
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "consumer/skaffold.yaml")
	if len(s.Dependencies) != 3 || s.Analysis.Extraction != ExtractionComplete {
		t.Fatalf("%+v", s)
	}
	for _, d := range s.Dependencies {
		if d.OriginKind != OriginWorkspace || (d.Scope == ScopeBuild) != (d.Name == "local/base") {
			t.Fatalf("%+v", d)
		}
	}
	for _, s := range result.Sources {
		if s.Path == "base/skaffold.yaml" {
			t.Fatal("output-only configuration reported as an input")
		}
	}
}

func TestSkaffoldModuleBoundaries(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "root")
	if err := os.Mkdir(root, 0755); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(parent, "outside.yaml")
	if err := os.WriteFile(outside, []byte("apiVersion: skaffold/v4\nkind: Config\nbuild: {artifacts: [{image: base}]}"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "link.yaml")); err != nil {
		t.Skip(err)
	}
	for _, path := range []string{"../outside.yaml", "link.yaml", "missing.yaml", "https://example.com/remote.yaml"} {
		data := []byte("apiVersion: skaffold/v4\nkind: Config\nrequires:\n  - path: " + path + "\nbuild: {artifacts: [{image: app, requires: [{image: base}]}]}")
		got, err := (skaffoldParser{}).AnalyzeInRoot(scanRoot{path: root}, filepath.Join(root, "skaffold.yaml"), data)
		if err != nil || len(got.Dependencies) != 0 || got.Analysis.Extraction != ExtractionUnsupported {
			t.Fatalf("%s: %+v %v", path, got, err)
		}
	}
}
