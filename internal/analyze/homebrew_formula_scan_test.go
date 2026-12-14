package analyze

import (
	"path/filepath"
	"testing"
)

func TestScanHomebrewFormula(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "homebrew", "formula"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "Formula/t/tool.rb")
	if s.Detector != "homebrew-formula" || len(s.Dependencies) != 3 {
		t.Fatalf("%+v", s)
	}
	archive := dependencyByName(t, s.Dependencies, "demo/tool")
	if archive.PackageType != "github" || archive.Version != "v1.2.3" || archive.SourceGroup != "url" {
		t.Fatalf("%+v", archive)
	}
	if dependencyByName(t, s.Dependencies, "go").Scope != ScopeBuild || dependencyByName(t, s.Dependencies, "libyaml").Scope != ScopeRuntime {
		t.Fatalf("%+v", s)
	}
}
