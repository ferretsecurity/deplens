package analyze

import (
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
