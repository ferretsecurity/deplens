package analyze

import "testing"

func TestHelmValuesImageContexts(t *testing.T) {
	for _, input := range []string{"repository: example.com/team/repo\ntag: stable", "image: https://example.org/banner.png", "image: false", "image: {pullPolicy: Always}"} {
		got, err := (helmValuesParser{}).Analyze("values.yaml", []byte(input))
		if err != nil || got.Recognized {
			t.Errorf("%q: %+v %v", input, got, err)
		}
	}
	got, err := (helmValuesParser{}).Analyze("values.yaml", []byte(`
images:
  worker: {repository: acme/worker, tag: 3.10}
initImage: "acme/init:{{ .Chart.AppVersion }}"
`))
	if err != nil || got.Analysis.Extraction != ExtractionPartial || len(got.Dependencies) != 1 || got.Dependencies[0].Version != "3.10" || got.Dependencies[0].SourceGroup != "images.worker" {
		t.Fatalf("%+v %v", got, err)
	}
}
