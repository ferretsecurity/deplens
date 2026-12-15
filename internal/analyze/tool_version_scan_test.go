package analyze

import "testing"

func TestScanToolVersionFiles(t *testing.T) {
	result, err := Scan("../../testdata/tool-version", nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Sources) != 6 {
		t.Fatalf("%+v", result.Sources)
	}
	for _, s := range result.Sources {
		if s.Detector != "tool-version-file" || len(s.Dependencies) != 1 || s.Analysis.Extraction != ExtractionComplete {
			t.Errorf("%+v", s)
		}
	}
}

func TestScanPythonVersionFile(t *testing.T) {
	result, err := Scan("../../testdata/pyenv", nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, ".python-version")
	if s.Detector != "tool-version-file" || len(s.Dependencies) != 2 || s.Analysis.Extraction != ExtractionComplete {
		t.Fatal(s)
	}
	for _, d := range s.Dependencies {
		if d.Name != "python" || d.PackageType != "generic" || d.Version != "" || (d.VersionConstraint != "3.12.5" && d.VersionConstraint != "3.13t") {
			t.Fatal(d)
		}
	}
}
