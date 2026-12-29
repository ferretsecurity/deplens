package analyze

import "testing"

func TestScanPipelineImages(t *testing.T) {
	result, err := Scan("../../testdata/pipelines", nil, mustLoadDefaultRules(t))
	if err != nil || len(result.Sources) != 2 {
		t.Fatal(result, err)
	}
	for _, test := range []struct {
		path        string
		detector    DetectorID
		name, group string
	}{
		{"build.bitbucket-pipelines.yml", "bitbucket-pipelines", "node", "pipelines.default[0].step.image"},
		{"azure-pipelines.yml", "azure-pipelines", "redis", "stages[0].jobs[0].container.image"},
	} {
		s := sourceForPath(t, result, test.path)
		if s.Detector != test.detector || s.Analysis.Extraction != ExtractionComplete || len(s.Dependencies) != 1 {
			t.Fatal(s)
		}
		d := dependencyByName(t, s.Dependencies, test.name)
		if d.Scope != ScopeBuild || d.PackageType != "docker" || d.SourceGroup != test.group {
			t.Fatal(d)
		}
	}
}
