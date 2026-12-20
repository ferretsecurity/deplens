package analyze

import (
	"path/filepath"
	"testing"
)

func TestScanBazelModule(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "bazel", "modules"), nil, mustLoadDefaultRules(t))
	if err != nil || len(result.Sources) != 1 {
		t.Fatalf("scan: %+v %v", result, err)
	}
	s := result.Sources[0]
	if s.Detector != "bazel-module" || s.Analysis.Extraction != ExtractionComplete || len(s.Dependencies) != 2 {
		t.Fatalf("source: %+v", s)
	}
	for name, want := range map[string]struct {
		version string
		scope   DependencyScope
	}{"rules_cc": {"0.2.16", ScopeBuild}, "rules_python": {"1.8.4", ScopeDevelopment}} {
		d := dependencyByName(t, s.Dependencies, name)
		if d.VersionConstraint != want.version || d.Version != "" || d.Scope != want.scope || d.Relationship != RelationshipDirect || d.SourceGroup != "bazel_dep" || d.PackageType != "generic" {
			t.Fatalf("unexpected dependency %+v", d)
		}
	}
}
