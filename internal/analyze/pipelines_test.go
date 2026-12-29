package analyze

import "testing"

func TestAzureAgentIsNotAContainer(t *testing.T) {
	got, err := (azurePipelinesParser{}).Analyze("azure-pipelines.yml", []byte(`pool: {image: windows-latest}
resources:
  containers: [{container: builder, image: registry.example.org/build:4}]
jobs:
  - job: a
    container: builder
    pool: {image: linux}
  - job: b
    container: {image: "$(image)"}
  - job: c
    container: node:20
`))
	if err != nil || len(got.Dependencies) != 2 || got.Analysis.Extraction != ExtractionPartial {
		t.Fatal(got, err)
	}
	dependencyByName(t, got.Dependencies, "registry.example.org/build")
	dependencyByName(t, got.Dependencies, "node")
}

func TestBitbucketPipelineContexts(t *testing.T) {
	got, err := (bitbucketPipelinesParser{}).Analyze("bitbucket-pipelines.yml", []byte(`image: {name: node:22}
definitions:
  services:
    db: {image: postgres:17}
pipelines:
  branches:
    main:
      - parallel:
          - step:
              image: "$DYNAMIC"
              script:
                - echo 'pipe: org/generated:1'
                - pipe: docker://org/publish:2
                  variables: {image: ignored:1}
                - pipe: acme/deploy:v1
`))
	if err != nil || len(got.Dependencies) != 4 || got.Analysis.Extraction != ExtractionPartial {
		t.Fatal(got, err)
	}
	if d := dependencyByName(t, got.Dependencies, "acme/deploy"); d.PackageType != "generic" || d.VersionConstraint != "v1" {
		t.Fatal(d)
	}
	if d := dependencyByName(t, got.Dependencies, "org/publish"); d.PackageType != "docker" || d.Version != "2" {
		t.Fatal(d)
	}
}
