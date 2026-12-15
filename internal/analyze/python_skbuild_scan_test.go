package analyze

import "testing"

func TestScanSkbuildSetup(t *testing.T) {
	result, err := Scan("../../testdata/python/skbuild", nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "setup.py")
	if s.Detector != "python-skbuild" || s.Analysis.Extraction != ExtractionComplete || len(s.Dependencies) != 2 {
		t.Fatal(s)
	}
	for name, version := range map[string]string{"example-lib": ">=2", "demo-docs": "==1.0"} {
		d := dependencyByName(t, s.Dependencies, name)
		if d.VersionConstraint != version || d.PackageType != "pypi" {
			t.Fatal(d)
		}
	}
}
