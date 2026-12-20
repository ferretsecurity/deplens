package analyze

import "testing"

func TestCircleCIUnresolvedImages(t *testing.T) {
	result, err := (circleCIParser{}).Analyze("config.yml", []byte(`version: 2.1
orbs:
  local: {jobs: {}}
  unresolved: org/demo@<<pipeline.parameters.version>>
jobs:
  build:
    docker:
      - image: "redis:7@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
      - image: "node:<< parameters.tag >>"
      - image: "$REGISTRY/demo"
      - image: not/a:valid:tag
    steps: [{image: unrelated:1}]
`))
	if err != nil || len(result.Dependencies) != 1 || result.Analysis.Extraction != ExtractionPartial {
		t.Fatal(result, err)
	}
	d := result.Dependencies[0]
	if d.Name != "redis" || d.Version != "7" || d.Attributes["digest"] == "" {
		t.Fatal(d)
	}
}

func TestCircleCIRepeatedMerge(t *testing.T) {
	result, err := (circleCIParser{}).Analyze("config.yml", []byte(`version: 2.1
base: &base {docker: [{image: redis:7}]}
other: &other {docker: [{image: redis:8}]}
steps: &steps {steps: [checkout]}
jobs:
  inherited:
    <<: *base
    <<: *steps
  ambiguous:
    <<: *base
    <<: *other
  explicit:
    <<: *base
    <<: *other
    docker: [{image: node:20}]
`))
	if err != nil || len(result.Dependencies) != 2 || result.Analysis.Extraction != ExtractionPartial {
		t.Fatal(result, err)
	}
	if dependencyByName(t, result.Dependencies, "redis").SourceGroup != "jobs.inherited.docker[0].image" || dependencyByName(t, result.Dependencies, "node").Version != "20" {
		t.Fatal(result)
	}
}

func TestCircleCIFragmentNeedsDependency(t *testing.T) {
	for _, body := range []string{"version: 2.1\norbs: {build: \"org/test@1\"}", "version: 2.1\nmetadata: {image: redis:7}", "jobs: {build: {docker: [{image: 'redis:7'}]}}", "version: 2.1\norbs: {local: {jobs: {}}}"} {
		got, err := (circleCIParser{}).Analyze(".circleci/fragment.yml", []byte(body))
		if err != nil || got.Recognized {
			t.Fatalf("%+v %v", got, err)
		}
	}
}
