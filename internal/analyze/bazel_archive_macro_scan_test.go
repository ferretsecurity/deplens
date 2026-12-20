package analyze

import "testing"

func TestScanBazelArchiveMacro(t *testing.T) {
	result, err := Scan("../../testdata/bazel/macros", nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "deps.bzl")
	if s.Detector != "bazel-archive-macro" || s.Analysis.Extraction != ExtractionComplete || len(s.Dependencies) != 1 {
		t.Fatal(s)
	}
	d := dependencyByName(t, s.Dependencies, "example/demo")
	if d.Attributes["source_ref"] != "v2.0.0" || d.SourceGroup != "http_archive" || d.Version != "" {
		t.Fatal(d)
	}
}
