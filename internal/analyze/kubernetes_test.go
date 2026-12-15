package analyze

import "testing"

func TestKubernetesListSkipsUnrelatedImages(t *testing.T) {
	result, err := (kubernetesParser{}).Analyze("items.yaml", []byte(`apiVersion: v1
kind: List
items:
  - apiVersion: custom.example/v1
    kind: Deployment
    spec: {template: {spec: {containers: [{image: wrong}]}}}
  - apiVersion: v1
    kind: Pod
    spec:
      containers: [{image: "${IMAGE}"}]
      ephemeralContainers: [{image: "redis:7@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"}]
`))
	if err != nil || len(result.Dependencies) != 1 || result.Analysis.Extraction != ExtractionPartial {
		t.Fatalf("%+v %v", result, err)
	}
	d := result.Dependencies[0]
	if d.Name != "redis" || d.Version != "7" || d.Attributes["digest"] == "" || d.SourceGroup != "items[1].spec.ephemeralContainers[0].image" {
		t.Fatalf("%+v", d)
	}
}

func TestArgoTemplateImages(t *testing.T) {
	for _, kind := range []string{"Workflow", "WorkflowTemplate", "ClusterWorkflowTemplate"} {
		t.Run(kind, func(t *testing.T) {
			result, err := (kubernetesParser{}).Analyze("workflow.yaml", []byte(`apiVersion: argoproj.io/v1alpha1
kind: `+kind+`
spec:
  templates:
    - container: {image: "redis:7"}
      sidecars: [{image: "proxy:v2"}]
      initContainers: [{image: "init:1"}]
      metadata: {image: wrong}
    - script: {image: "python:3"}
    - container: {image: "{{inputs.parameters.image}}"}
`))
			if err != nil || result.Analysis.Extraction != ExtractionPartial || len(result.Dependencies) != 4 {
				t.Fatalf("%+v %v", result, err)
			}
			want := map[string]string{"redis": "templates[0].container", "proxy": "templates[0].sidecars[0]", "init": "templates[0].initContainers[0]", "python": "templates[1].script"}
			for _, d := range result.Dependencies {
				path, ok := want[d.Name]
				if !ok || d.SourceGroup != "spec."+path+".image" {
					t.Fatalf("%+v", d)
				}
				delete(want, d.Name)
			}
		})
	}
}

func TestArgoIgnoresUnrelatedTemplates(t *testing.T) {
	for _, header := range []string{"other.example/v1alpha1\nkind: Workflow", "argoproj.io/v2\nkind: Workflow", "argoproj.io/v1alpha1\nkind: Task", "argoproj.io/v1alpha1\nkind: CronWorkflow"} {
		result, err := (kubernetesParser{}).Analyze("other.yaml", []byte("apiVersion: "+header+"\nspec: {templates: [{container: {image: wrong}}]}"))
		if err != nil || len(result.Dependencies) != 0 {
			t.Fatalf("%s: %+v %v", header, result, err)
		}
	}
}

func TestKubernetesJSONRequiresWorkloadObject(t *testing.T) {
	const pod = `{"kind":"Pod","apiVersion":"v1","spec":{"containers":[{"image":"redis:7"}]}}`
	for _, content := range []string{
		pod + pod, "[" + pod + "]", `{"example":` + pod + "}",
		`{"kind":"Pod","apiVersion":"other/v1","spec":{"containers":[{"image":"wrong"}]}}`,
		"kind: Pod\napiVersion: v1\nspec: {containers: [{image: wrong}]}",
	} {
		result, err := (kubernetesParser{}).Analyze("fixture.JSON", []byte(content))
		if err != nil || len(result.Dependencies) != 0 {
			t.Fatalf("%s: %+v %v", content, result, err)
		}
	}
}
