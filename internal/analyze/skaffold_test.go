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

func TestSkaffoldLegacyWorkspaceInputs(t *testing.T) {
	for _, api := range []string{"v2beta29", "v3", "v4beta14"} {
		got, err := (skaffoldParser{}).Analyze("skaffold.yaml", []byte("apiVersion: skaffold/"+api+`
kind: Config
build:
  artifacts:
    - image: base
    - image: app
      requires: [{image: base}]
deploy:
  helm:
    releases:
      - artifactOverrides: {image: app}
        setValues: {image: unrelated}
profiles:
  - test: [{image: app}]
  - test: [{image: unmatched}]
`))
		if err != nil || len(got.Dependencies) != 3 || got.Analysis.Extraction != ExtractionPartial {
			t.Fatalf("%s: %+v %v", api, got, err)
		}
		want := map[string]DependencyScope{"build.artifacts[1].requires[0].image": ScopeBuild, "deploy.helm.releases[0].artifactOverrides.image": ScopeRuntime, "profiles[0].test[0].image": ScopeTest}
		for _, d := range got.Dependencies {
			if d.OriginKind != OriginWorkspace || d.Scope != want[d.SourceGroup] {
				t.Fatalf("%+v", d)
			}
			delete(want, d.SourceGroup)
		}
		if len(want) != 0 {
			t.Fatal(want)
		}
	}
}
