package analyze

import "testing"

func TestScanFVM(t *testing.T) {
	result, err := Scan("../../testdata/fvm", nil, mustLoadDefaultRules(t))
	if err != nil || len(result.Sources) != 2 {
		t.Fatal(result, err)
	}
	for _, tc := range []struct{ path, key, value string }{
		{".fvmrc", "flutter", "3.41.9"},
		{".fvm/fvm_config.json", "flutterSdkVersion", "master"},
	} {
		s := sourceForPath(t, result, tc.path)
		if s.Detector != "fvm" || s.Analysis.Extraction != ExtractionComplete || len(s.Dependencies) != 1 {
			t.Fatal(s)
		}
		d := dependencyByName(t, s.Dependencies, "flutter/flutter")
		if d.PackageType != "github" || d.Raw != tc.value || d.VersionConstraint != d.Raw || d.SourceGroup != tc.key || d.Scope != ScopeBuild || d.Relationship != RelationshipDirect {
			t.Fatal(d)
		}
	}
}
