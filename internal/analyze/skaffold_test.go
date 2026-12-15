package analyze

import "testing"

func TestSkaffoldProfileIsolation(t *testing.T) {
	result, err := (skaffoldParser{}).Analyze("config.yaml", []byte(`apiVersion: skaffold/v4beta5
kind: Config
build:
  artifacts: [{image: common}]
profiles:
  - name: local
    build:
      artifacts: [{image: app}]
    verify:
      - container: {image: app}
      - container: {image: common}
  - name: remote
    verify:
      - container: {image: app}
      - container: {image: "${IMAGE}"}
`))
	if err != nil || len(result.Dependencies) != 3 || result.Analysis.Extraction != ExtractionPartial {
		t.Fatalf("%+v %v", result, err)
	}
	for _, d := range result.Dependencies {
		want := OriginWorkspace
		if d.SourceGroup == "profiles[1].verify[0].container.image" {
			want = OriginRegistry
		}
		if d.OriginKind != want {
			t.Fatalf("%+v", d)
		}
	}
}

func TestSkaffoldSkipsOutputsAndOtherKinds(t *testing.T) {
	for _, input := range []string{
		"apiVersion: skaffold/v4beta14\nkind: Config\nbuild: {artifacts: [{image: output}]}",
		"apiVersion: other/v4\nkind: Config\nverify: [{container: {image: wrong}}]",
		"apiVersion: skaffold/v4beta5\nkind: Other\nverify: [{container: {image: wrong}}]",
		"apiVersion: skaffold/v4beta5\nkind: Config\nbuild: {artifacts: [{image: output, requires: [{image: unknown}]}]}",
	} {
		result, err := (skaffoldParser{}).Analyze("config.yaml", []byte(input))
		if err != nil || len(result.Dependencies) != 0 {
			t.Fatalf("%s: %+v %v", input, result, err)
		}
	}
}
