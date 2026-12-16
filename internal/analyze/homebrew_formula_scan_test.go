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

func TestScanFormulaPackageArchives(t *testing.T) {
	result, err := Scan("../../testdata/homebrew/formula", nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		file          string
		kind          PackageType
		name, version string
	}{
		{"tiny-tool.rb", "generic", "tiny-tool", "1.2.3"},
		{"template.rb", "cargo", "template", "1.2.3"},
		{"task.rb", "pypi", "task-cli", "1.2.0"},
	} {
		s := sourceForPath(t, result, "Formula/t/"+tc.file)
		if len(s.Dependencies) != 1 {
			t.Fatal(s)
		}
		d := s.Dependencies[0]
		if d.Name != tc.name || d.PackageType != tc.kind || d.Version != tc.version || d.SourceGroup != "url" || d.OriginKind != OriginURL || d.Scope != ScopeBuild || d.Relationship != RelationshipInconclusive {
			t.Fatal(d)
		}
	}
}

func TestScanFormulaOriginalSourceArchive(t *testing.T) {
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "Formula", "t", "tiny-tool.rb"), `class TinyTool < Formula
  url "https://example.org/Tiny-Tool_2.4.orig.tar.gz"
end`)
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil || len(result.Sources) != 1 {
		t.Fatalf("%+v %v", result, err)
	}
	d := dependencyByName(t, result.Sources[0].Dependencies, "tiny-tool")
	if d.Version != "2.4" || d.SourceGroup != "url" || d.Relationship != RelationshipInconclusive {
		t.Fatal(d)
	}
}

func TestScanFormulaDatedRelease(t *testing.T) {
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "Formula", "tiny-tool.rb"), `class TinyTool < Formula
  url "https://example.org/tiny-tool-20261201.tar.gz"
  version "2.0"
  sha256 "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
end`)
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil || len(result.Sources) != 1 {
		t.Fatalf("%+v %v", result, err)
	}
	d := dependencyByName(t, result.Sources[0].Dependencies, "tiny-tool")
	if d.Version != "" || d.SourceGroup != "url" || d.Relationship != RelationshipInconclusive {
		t.Fatal(d)
	}
}
