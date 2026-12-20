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
