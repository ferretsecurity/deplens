package analyze

import "testing"

func TestBuildkitePluginReferences(t *testing.T) {
	const sha = "0123456789abcdef0123456789abcdef01234567"
	for _, tc := range []struct{ raw, name, kind string }{
		{"docker#v5.12.0", "buildkite-plugins/docker-buildkite-plugin", "tag"},
		{"Team/check#" + sha, "team/check-buildkite-plugin", "revision"},
		{"org/check#main", "org/check-buildkite-plugin", ""},
	} {
		d, ok := buildkitePluginReference(tc.raw, "plugins[0]")
		if !ok || d.Name != tc.name || d.Raw != tc.raw || d.Attributes["source_ref_kind"] != tc.kind || d.Attributes["source_url"] != "https://github.com/"+tc.name || d.VersionConstraint != d.Attributes["source_ref"] {
			t.Fatal(tc, d)
		}
	}
	for _, raw := range []string{"docker", "docker#", "../local#v1", "org/sub/name#v1", "org/name#${VERSION}", "https://example.test/a#v1"} {
		if d, ok := buildkitePluginReference(raw, ""); ok {
			t.Fatal(d)
		}
	}
}

func TestBuildkiteResourceDocuments(t *testing.T) {
	content := `kind: Other
steps:
  - plugins: [wrong#v1]
---
apiVersion: backstage.io/v1alpha1
kind: Resource
spec:
  type: buildkite-pipeline
  implementation:
    apiVersion: buildkite.elastic.dev/v1
    kind: Pipeline
    spec:
      initial_step_plugins:
        - sparse-checkout#v1.6.0: {}
---
steps:
  - plugins: [org/plugin#v1, "./local"]
`
	result, err := (buildkiteParser{}).Analyze("pipeline.yml", []byte(content))
	if err != nil || len(result.Dependencies) != 2 || result.Analysis.Extraction != ExtractionPartial || result.Dependencies[0].SourceGroup != "spec.implementation.spec.initial_step_plugins[0]" {
		t.Fatal(result, err)
	}
}
