package analyze

import "testing"

func TestScanPythonVersionFile(t *testing.T) {
	result, err := Scan("../../testdata/pyenv", nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, ".python-version")
	if s.Detector != "python-version" || len(s.Dependencies) != 2 || s.Analysis.Extraction != ExtractionComplete {
		t.Fatal(s)
	}
	for _, d := range s.Dependencies {
		if d.Name != "python" || d.PackageType != "generic" || d.Version != "" || (d.VersionConstraint != "3.12.5" && d.VersionConstraint != "3.13t") {
			t.Fatal(d)
		}
	}
}
