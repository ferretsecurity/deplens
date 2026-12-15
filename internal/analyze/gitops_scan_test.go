package analyze

import (
	"path/filepath"
	"testing"
)

func TestGitOpsScan(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "gitops"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	bucket := sourceForPath(t, result, "bucket.yaml")
	if len(bucket.Dependencies) != 1 || bucket.Dependencies[0].Attributes["endpoint"] != "storage.example.org" || bucket.Dependencies[0].SourceGroup != "spec.bucketName" {
		t.Fatal(bucket)
	}
	chart := sourceForPath(t, result, "unresolved.yaml")
	if chart.Analysis.Extraction != ExtractionUnsupported || len(chart.Dependencies) != 0 {
		t.Fatal(chart)
	}
	s := sourceForPath(t, result, "sources.yaml")
	if s.Detector != "gitops-sources" || len(s.Dependencies) != 3 || s.Analysis.Extraction != ExtractionComplete {
		t.Fatalf("%+v", s)
	}
	want := map[string]OriginKind{"spec.url": OriginGit, "spec.chart.spec.chart": OriginRegistry, "spec.sourceRef.name": OriginWorkspace}
	for _, d := range s.Dependencies {
		if d.OriginKind != want[d.SourceGroup] || d.PackageType != "generic" || d.Scope != ScopeRuntime || d.Relationship != RelationshipDirect || d.Version != "" {
			t.Fatalf("%+v", d)
		}
		delete(want, d.SourceGroup)
		switch d.SourceGroup {
		case "spec.url":
			if d.Attributes["git_branch"] != "main" || d.Name != "https://example.org/team/config.git" {
				t.Fatal(d)
			}
		case "spec.chart.spec.chart":
			if d.VersionConstraint != "2.*" || d.Name != "web" || d.Attributes["repository_name"] != "stable" || d.Attributes["namespace"] != "infra" {
				t.Fatal(d)
			}
		case "spec.sourceRef.name":
			if d.Name != "config" || d.Attributes["resource_kind"] != "GitRepository" {
				t.Fatal(d)
			}
		}
	}
	if len(want) != 0 {
		t.Fatal(want)
	}
}
