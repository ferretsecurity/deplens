package analyze

import "testing"

func TestKustomizeImageChanges(t *testing.T) {
	got, err := (kustomizeParser{}).Analyze("Kustomization", []byte(`kind: Component
apiVersion: kustomize.config.k8s.io/v1alpha1
images:
 - name: redis
   newTag: "7"
 - name: nginx
   newTag: "${TAG}"
 - newName: unknown
`))
	if err != nil || got.Analysis.Extraction != ExtractionPartial || len(got.Diagnostics) != 2 || len(got.Dependencies) != 1 {
		t.Fatalf("%+v %v", got, err)
	}
	d := got.Dependencies[0]
	if d.Name != "redis" || d.Version != "7" || d.SourceGroup != "images[0]" {
		t.Fatalf("%+v", d)
	}
}

func TestKustomizeSkipsUnrelatedFiles(t *testing.T) {
	for _, input := range []string{"resources: [base]", "kind: ConfigMap\nimages: [{name: redis}]", "apiVersion: other/v1\nimages: [{name: redis}]"} {
		got, err := (kustomizeParser{}).Analyze("kustomization.yaml", []byte(input))
		if err != nil || got.Recognized {
			t.Fatalf("%s: %+v %v", input, got, err)
		}
	}
}
