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

func TestKubernetesJSONScan(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "kubernetes"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "jobs.json")
	if s.Detector != "kubernetes-images" || len(s.Dependencies) != 1 || s.Analysis.Extraction != ExtractionComplete {
		t.Fatalf("%+v", s)
	}
	d := s.Dependencies[0]
	if d.Name != "example.org/report" || d.Version != "v2" || d.SourceGroup != "items[0].spec.template.spec.containers[0].image" {
		t.Fatalf("%+v", d)
	}
}

func TestDynamoGraphScan(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "kubernetes"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "dynamo.yaml")
	if s.Detector != "kubernetes-images" || len(s.Dependencies) != 1 || s.Analysis.Extraction != ExtractionComplete {
		t.Fatalf("%+v", s)
	}
	d := s.Dependencies[0]
	if d.Name != "registry.example.org/worker" || d.Version != "v2" || d.SourceGroup != "spec.components[0].podTemplate.spec.containers[0].image" {
		t.Fatalf("%+v", d)
	}
}

func TestOpenShiftTemplateScan(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "kubernetes"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "openshift.yaml")
	if s.Detector != "kubernetes-images" || len(s.Dependencies) != 1 || s.Analysis.Extraction != ExtractionComplete {
		t.Fatalf("%+v", s)
	}
	d := s.Dependencies[0]
	if d.Name != "registry.example.org/worker" || d.Version != "v3" || d.SourceGroup != "objects[0].spec.template.spec.containers[0].image" {
		t.Fatalf("%+v", d)
	}
}

func TestKubeVelaScan(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "kubernetes"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "vela.yaml")
	if s.Detector != "kubernetes-images" || len(s.Dependencies) != 1 || s.Analysis.Extraction != ExtractionComplete {
		t.Fatalf("%+v", s)
	}
	d := s.Dependencies[0]
	if d.Name != "nginx" || d.Version != "1.27" || d.SourceGroup != "spec.components[0].properties.image" {
		t.Fatalf("%+v", d)
	}
}

func TestTektonPipelineRunScan(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "kubernetes"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "tekton.yaml")
	if s.Detector != "kubernetes-images" || len(s.Dependencies) != 2 || s.Analysis.Extraction != ExtractionComplete {
		t.Fatalf("%+v", s)
	}
	d := s.Dependencies[1]
	if d.Name != "alpine" || d.Version != "3.20" || d.SourceGroup != "spec.pipelineSpec.finally[0].taskSpec.steps[0].image" || d.Scope != ScopeBuild || d.Relationship != RelationshipDirect {
		t.Fatalf("%+v", d)
	}
}
