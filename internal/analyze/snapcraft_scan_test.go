package analyze

import (
	"path/filepath"
	"testing"
)

func TestScanSnapcraft(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "snapcraft"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	source := sourceForPath(t, result, "snap/snapcraft.yaml")
	if source.Detector != "snapcraft" || source.Analysis != (SourceAnalysis{PresencePresent, ExtractionComplete}) {
		t.Fatalf("unexpected source: %+v", source)
	}
	want := map[string]map[string]DependencyScope{
		"parts.app.build-packages":    {"cmake": ScopeBuild, "g++": ScopeBuild},
		"parts.app.stage-packages":    {"libgomp1": ScopeRuntime},
		"parts.helper.build-packages": {"libgomp1": ScopeBuild},
	}
	for _, dep := range source.Dependencies {
		scope, ok := want[dep.SourceGroup][dep.Name]
		if !ok || dep.Scope != scope || dep.PackageType != "deb" || dep.Relationship != RelationshipDirect {
			t.Fatalf("unexpected dependency: %+v", dep)
		}
		delete(want[dep.SourceGroup], dep.Name)
	}
	for group, missing := range want {
		if len(missing) > 0 {
			t.Errorf("%s missing %v", group, missing)
		}
	}
}
