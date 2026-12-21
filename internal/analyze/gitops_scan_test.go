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
	s := sourceForPath(t, result, "sources.yaml")
	if s.Detector != "gitops-sources" || len(s.Dependencies) != 4 || s.Analysis.Extraction != ExtractionComplete {
		t.Fatalf("%+v", s)
	}
	want := map[string]OriginKind{
		"spec.url":              OriginGit,
		"spec.chart.spec.chart": OriginRegistry,
		"spec.sourceRef.name":   OriginWorkspace,
		"spec.chart":            OriginRegistry,
	}
	for _, d := range s.Dependencies {
		if d.OriginKind != want[d.SourceGroup] || d.PackageType != "generic" || d.Scope != ScopeRuntime || d.Relationship != RelationshipDirect || d.Version != "" {
			t.Fatalf("%+v", d)
		}
		delete(want, d.SourceGroup)
		switch d.SourceGroup {
		case "spec.chart":
			if d.Name != "demo" || d.VersionConstraint != "1.2.3" || d.Attributes["source_url"] != "https://charts.example.org" {
				t.Fatal(d)
			}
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

func TestGitOpsGitChartScan(t *testing.T) {
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "release.yaml"), `apiVersion: helm.toolkit.fluxcd.io/v2
kind: HelmRelease
metadata:
  name: podinfo
spec:
  chart:
    spec:
      chart: ./charts/podinfo
      sourceRef:
        kind: GitRepository
        name: podinfo
`)
	got, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, got, "release.yaml")
	if s.Detector != "gitops-sources" || s.Analysis.Extraction != ExtractionComplete || len(s.Dependencies) != 1 {
		t.Fatal(s)
	}
	d := s.Dependencies[0]
	if d.Name != "podinfo" || d.PackageType != "generic" || d.OriginKind != OriginWorkspace || d.Attributes["source_path"] != "./charts/podinfo" {
		t.Fatal(d)
	}
}
