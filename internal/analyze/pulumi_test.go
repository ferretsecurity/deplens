package analyze

import "testing"

func TestPulumiRuntime(t *testing.T) {
	for _, input := range []string{"name: project", "runtime: yaml", "name: demo\nruntime: {options: {}}"} {
		got, err := (pulumiParser{}).Analyze("Pulumi.yaml", []byte(input))
		if err != nil || got.Recognized {
			t.Fatalf("%s: %+v %v", input, got, err)
		}
	}
	got, err := (pulumiParser{}).Analyze("Pulumi.yaml", []byte("name: demo\nruntime: {name: go}"))
	if err != nil || !got.Recognized || got.Analysis != identifiedAnalysis() {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestPulumiExplicitProvider(t *testing.T) {
	got, err := (pulumiParser{}).Analyze("Pulumi.yaml", []byte(`name: project
runtime: yaml
resources:
  awsProvider:
    type: pulumi:providers:aws
    options: {version: "${version}"}
  other:
    type: pulumi:pulumi:StackReference
`))
	if err != nil || len(got.Dependencies) != 1 || got.Dependencies[0].Name != "aws" || got.Dependencies[0].Version != "" || got.Analysis.Extraction != ExtractionPartial {
		t.Fatalf("%+v %v", got, err)
	}
}
