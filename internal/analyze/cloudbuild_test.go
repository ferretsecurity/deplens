package analyze

import (
	"strings"
	"testing"
)

func TestCloudBuildImages(t *testing.T) {
	digest := "sha256:" + strings.Repeat("a", 64)
	doc := `steps:
 - name: example.org/org/image:v2@` + digest + `
 - name: 'gcr.io/$PROJECT_ID/tool'
 - name: 'bad image'
 - name: {image: wrong}
 - args: ['image:1']
 - name: example.org/org/image:v2@` + digest
	s, err := (cloudBuildParser{}).Analyze("cloudbuild.yaml", []byte(doc))
	if err != nil || len(s.Dependencies) != 2 || s.Analysis.Extraction != ExtractionPartial || len(s.Diagnostics) != 4 {
		t.Fatalf("%+v %v", s, err)
	}
	d := s.Dependencies[0]
	if d.Name != "example.org/org/image" || d.Version != "v2" || d.Attributes["digest"] != digest || s.Dependencies[1].SourceGroup != "steps[5].name" {
		t.Fatal(s)
	}
}

func TestCloudBuildIgnoresOutputs(t *testing.T) {
	for _, doc := range []string{"images: ['wrong:1']", "job: {steps: [{name: wrong}]}", "steps: []", "steps: {name: wrong}"} {
		s, err := (cloudBuildParser{}).Analyze("cloudbuild.yaml", []byte(doc))
		if err != nil || s.Recognized || len(s.Dependencies) != 0 {
			t.Fatalf("%+v %v", s, err)
		}
	}
}
