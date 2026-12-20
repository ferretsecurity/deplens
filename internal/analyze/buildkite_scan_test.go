package analyze

import (
	"path/filepath"
	"testing"
)

func TestScanBuildkitePipeline(t *testing.T) {
	rules := mustLoadDefaultRules(t)
	result, err := Scan("../../testdata/buildkite", nil, rules)
	if err != nil || len(result.Sources) != 1 {
		t.Fatal(result, err)
	}
	s := sourceForPath(t, result, ".buildkite/pipelines/test.yaml")
	if s.Detector != "buildkite-pipeline" || len(s.Dependencies) != 2 || s.Analysis.Extraction != ExtractionComplete {
		t.Fatal(s)
	}
	d := dependencyByName(t, s.Dependencies, "buildkite-plugins/docker-buildkite-plugin")
	if d.SourceGroup != "steps[0].steps[0].plugins[0]" || d.PackageType != "github" || d.Scope != ScopeBuild || d.Relationship != RelationshipDirect || d.OriginKind != OriginGit || d.Attributes["alias"] != "docker" {
		t.Fatal(d)
	}
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "pipeline.yml"), "steps: [{plugins: [wrong#v1]}]")
	mustWriteFile(t, filepath.Join(root, ".buildkite", "pipeline.yml"), "steps: [{plugins: [org/check#v2]}]")
	mustWriteFile(t, filepath.Join(root, ".buildkite", "notes.yaml"), "steps: [{command: 'echo docker#v1'}]")
	got, err := Scan(root, nil, rules)
	if err != nil || len(got.Sources) != 1 || got.Sources[0].Path != ".buildkite/pipeline.yml" {
		t.Fatal(got, err)
	}
}
