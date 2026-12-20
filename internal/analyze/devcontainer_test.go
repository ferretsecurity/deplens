package analyze

import (
	"strings"
	"testing"
)

func TestDevContainerFeatures(t *testing.T) {
	r, err := (devContainerParser{}).Analyze("devcontainer.json", []byte(`{
 "image":"${localEnv:BASE}",
 "features":{
   "./feature":{},
   "ghcr.io/devcontainers/features/go:1":{"version":"none"},
   "ghcr.io/devcontainers/features/python:2":{"version":"3.10"},
   "ghcr.io/third/disabled:1":false,
   "ghcr.io/devcontainers/features/ruby:1":{},
   "https://example.org/feature.tgz":{}
 },
 "customizations":{"image":"wrong:1"}
 }`))
	if err != nil || len(r.Dependencies) != 4 || r.Analysis.Extraction != ExtractionPartial {
		t.Fatalf("%+v %v", r, err)
	}
	if d := dependencyByName(t, r.Dependencies, "python"); d.VersionConstraint != "3.10" {
		t.Fatal(d)
	}
}

func TestDevContainerImageDigest(t *testing.T) {
	digest := "sha256:" + strings.Repeat("a", 64)
	r, err := (devContainerParser{}).Analyze("devcontainer.json", []byte(`{"image":"redis:7@`+digest+`"}`))
	if err != nil || len(r.Dependencies) != 1 || r.Dependencies[0].Attributes["digest"] != digest || r.Dependencies[0].Version != "7" {
		t.Fatalf("%+v %v", r, err)
	}
}

func TestDevContainerIgnoresUnrelatedData(t *testing.T) {
	for _, doc := range []string{`{"image":"bad image"}`, `{"features":{"node":true}}`, `{"features":[]}`, `{"postCreateCommand":"docker pull example:1"}`, `{"features":{"ghcr.io/example/tool:1":null}}`} {
		r, err := (devContainerParser{}).Analyze("devcontainer.json", []byte(doc))
		if err != nil || len(r.Dependencies) > 0 {
			t.Fatalf("%+v %v", r, err)
		}
	}
}
