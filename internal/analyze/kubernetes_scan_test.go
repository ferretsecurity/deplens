package analyze

import (
	"path/filepath"
	"testing"
)

func TestKubernetesWorkloadsScan(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "kubernetes"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "workloads.yaml")
	if s.Detector != "kubernetes-images" || len(s.Dependencies) != 3 || s.Analysis.Extraction != ExtractionComplete {
		t.Fatalf("%+v", s)
	}
	if got := s.Dependencies[1]; got.Name != "registry.example.com:5000/team/worker" || got.Version != "2.1" || got.PackageType != "docker" {
		t.Fatalf("%+v", got)
	}
}

func TestArgoCronWorkflowScan(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "kubernetes"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "argo.yaml")
	if s.Detector != "kubernetes-images" || len(s.Dependencies) != 1 || s.Analysis.Extraction != ExtractionComplete {
		t.Fatalf("%+v", s)
	}
	d := s.Dependencies[0]
	if d.Name != "alpine" || d.Version != "3.20" || d.SourceGroup != "spec.workflowSpec.templates[0].containerSet.containers[0].image" || d.Scope != ScopeRuntime || d.Relationship != RelationshipDirect {
		t.Fatalf("%+v", d)
	}
}
