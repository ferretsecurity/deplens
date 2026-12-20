package analyze

import "testing"

func TestScanRustToolchainFiles(t *testing.T) {
	result, err := Scan("../../testdata/rust-toolchain", nil, mustLoadDefaultRules(t))
	if err != nil || len(result.Sources) != 2 {
		t.Fatal(result, err)
	}
	for _, s := range result.Sources {
		if s.Detector != "tool-version-file" || len(s.Dependencies) != 1 || s.Analysis.Extraction != ExtractionComplete {
			t.Fatal(s)
		}
		d := dependencyByName(t, s.Dependencies, "rust")
		if d.Scope != ScopeBuild || d.Relationship != RelationshipDirect || d.Version != "" || d.PackageType != "generic" {
			t.Fatal(d)
		}
	}
}
