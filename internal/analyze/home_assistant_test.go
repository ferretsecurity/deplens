package analyze

import "testing"

func TestHomeAssistantRequirements(t *testing.T) {
	p := homeAssistantParser{}
	for _, body := range []string{
		`{"name":"web","requirements":["wrong"]}`,
		`{"name":"Other","domain":"other","requirements":["wrong"]}`,
		`{"name":"Demo","domain":"demo","dependencies":["wrong"]}`,
	} {
		got, err := p.Analyze("demo/manifest.json", []byte(body))
		if err != nil || got.Recognized {
			t.Fatalf("%s: %+v %v", body, got, err)
		}
	}
	got, err := p.Analyze("demo/manifest.json", []byte(`{"name":"Demo","domain":"demo","requirements":["demo-client[http]>=1.2",false,"{{pkg}}"]}`))
	if err != nil || got.Analysis.Extraction != ExtractionPartial || len(got.Diagnostics) != 2 || len(got.Dependencies) != 1 || got.Dependencies[0].Attributes["extras"] != "http" {
		t.Fatalf("%+v %v", got, err)
	}
}
