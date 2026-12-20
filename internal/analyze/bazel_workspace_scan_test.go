package analyze

import "testing"

func TestScanBazelWorkspaceFiles(t *testing.T) {
	result, err := Scan("../../testdata/bazel/workspace", nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"WORKSPACE", "WORKSPACE.bazel"} {
		s := sourceForPath(t, result, name)
		if s.Detector != "bazel-workspace" || s.Analysis.Extraction != ExtractionComplete || len(s.Dependencies) != 1 {
			t.Fatal(s)
		}
		d := dependencyByName(t, s.Dependencies, "example/demo")
		if d.Scope != ScopeBuild || d.Relationship != RelationshipDirect || d.OriginKind != OriginURL || d.PackageType != "github" || d.SourceGroup != "http_archive" || d.Attributes["source_ref"] != "v2.0.0" || d.Version != "" {
			t.Fatal(d)
		}
	}
}
