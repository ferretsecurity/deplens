package analyze

import "testing"

func TestDroneLegacyImages(t *testing.T) {
	got, err := (droneCIParser{}).Analyze(".drone.yml", []byte(`build:
  image: example/builder:v9
clone:
  image: plugins/git:next
  settings:
    image: ignored
compose:
  db:
    image: postgres:15
pipeline:
  test:
    image: alpine:3
    settings:
      image: ignored
---
kind: secret
steps: [{image: ignored}]
`))
	if err != nil || len(got.Dependencies) != 4 {
		t.Fatal(got, err)
	}
	for name, group := range map[string]string{"example/builder": "build.image", "plugins/git": "clone.image", "postgres": "compose.db.image", "alpine": "pipeline.test.image"} {
		if d := dependencyByName(t, got.Dependencies, name); d.SourceGroup != group {
			t.Fatal(d)
		}
	}
}

func TestDroneDynamicImage(t *testing.T) {
	got, err := (droneCIParser{}).Analyze(".drone.yml", []byte("build: {image: 'repo/ci:node$$NODE_VERSION'}"))
	if err != nil || !got.Recognized || len(got.Dependencies) != 0 || got.Analysis.Extraction != ExtractionUnsupported {
		t.Fatal(got, err)
	}
}
