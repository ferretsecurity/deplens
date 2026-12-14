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
