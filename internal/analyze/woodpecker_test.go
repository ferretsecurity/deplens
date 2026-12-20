package analyze

import (
	"strings"
	"testing"
)

func TestWoodpeckerImages(t *testing.T) {
	digest := "sha256:" + strings.Repeat("a", 64)
	got, err := (woodpeckerParser{}).Analyze(".woodpecker.yml", []byte(`variables:
  - &tool registry.example:5000/org/ci:v2@`+digest+`
  - &paths [src, tests]
steps:
  - name: build
    image: *tool
    when:
      - <<: *paths
    settings:
      image: not-a-job
---
pipeline:
  check:
    image: alpine:3.20
`))
	if err != nil || len(got.Dependencies) != 2 || got.Analysis.Extraction != ExtractionComplete {
		t.Fatal(got, err)
	}
	d := dependencyByName(t, got.Dependencies, "registry.example:5000/org/ci")
	if d.SourceGroup != "steps[0].image" || d.Version != "v2" || d.Attributes["digest"] != digest || d.PackageType != "docker" || d.Scope != ScopeBuild || d.Relationship != RelationshipDirect {
		t.Fatal(d)
	}
	if dependencyByName(t, got.Dependencies, "alpine").SourceGroup != "pipeline.check.image" {
		t.Fatal(got)
	}
}

func TestWoodpeckerImageBoundaries(t *testing.T) {
	for _, raw := range []string{"node:${VERSION}", "bad image", "example@sha256:123", "[alpine]", "UPPER:tag"} {
		got, err := (woodpeckerParser{}).Analyze(".woodpecker.yaml", []byte("steps:\n  test:\n    image: "+raw))
		if err != nil || !got.Recognized || len(got.Dependencies) != 0 || got.Analysis.Extraction != ExtractionUnsupported || len(got.Diagnostics) != 1 {
			t.Fatal(raw, got, err)
		}
	}
	got, err := (woodpeckerParser{}).Analyze(".woodpecker.yml", []byte("image: example\nvariables: {image: ignored}\nsteps: [{settings: {image: ignored}}]"))
	if err != nil || got.Recognized {
		t.Fatal(got, err)
	}
	if _, err := (woodpeckerParser{}).Analyze(".woodpecker.yml", []byte("steps: [")); err == nil {
		t.Fatal("expected YAML error")
	}
}
