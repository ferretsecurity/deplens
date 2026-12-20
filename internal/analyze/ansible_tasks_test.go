package analyze

import "testing"

func TestAnsibleImageFields(t *testing.T) {
	got, err := (ansibleTasksParser{}).Analyze("tasks/main.yml", []byte(`- block:
    - docker_container:
        image: "{{image}}"
  rescue:
    - community.docker.docker_swarm_service:
        image: example/recovery:v2
  always:
    - execution_environment:
        image: example/runner:3
- debug:
    image: unrelated
- vars:
    docker_container:
      image: unrelated
`))
	if err != nil || len(got.Dependencies) != 2 || got.Analysis.Extraction != ExtractionPartial {
		t.Fatal(got, err)
	}
	if d := dependencyByName(t, got.Dependencies, "example/recovery"); d.SourceGroup != "tasks[0].rescue[0].community.docker.docker_swarm_service.image" || d.Version != "v2" {
		t.Fatal(d)
	}
	if d := dependencyByName(t, got.Dependencies, "example/runner"); d.Version != "3" {
		t.Fatal(d)
	}
}

func TestAnsibleDynamicImage(t *testing.T) {
	got, err := (ansibleTasksParser{}).Analyze("tasks/main.yml", []byte("- docker_swarm_service: {image: '{{ image }}'}"))
	if err != nil || !got.Recognized || len(got.Dependencies) != 0 || got.Analysis.Extraction != ExtractionUnsupported {
		t.Fatal(got, err)
	}
}
