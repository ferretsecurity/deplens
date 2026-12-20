package analyze

import (
	"path/filepath"
	"testing"
)

func TestScanAnsibleTaskImages(t *testing.T) {
	rules := mustLoadDefaultRules(t)
	result, err := Scan("../../testdata/ansible", nil, rules)
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "tasks/containers.yml")
	if s.Detector != "ansible-tasks" || s.Analysis.Extraction != ExtractionComplete || len(s.Dependencies) != 2 {
		t.Fatal(s)
	}
	d := dependencyByName(t, s.Dependencies, "redis")
	if d.Version != "7" || d.PackageType != "docker" || d.SourceGroup != "tasks[0].community.docker.docker_container.image" || d.Scope != ScopeRuntime || d.Relationship != RelationshipDirect {
		t.Fatal(d)
	}
	if d := dependencyByName(t, s.Dependencies, "quay.io/example/runner"); d.SourceGroup != "tasks[1].block[0].awx.awx.execution_environment.image" {
		t.Fatal(d)
	}
	root := t.TempDir()
	const body = "- docker_container: {image: redis:7}"
	mustWriteFile(t, filepath.Join(root, "main.yaml"), body)
	mustWriteFile(t, filepath.Join(root, "roles", "db", "tasks", "install", "main.yaml"), body)
	mustWriteFile(t, filepath.Join(root, "tasks", "other.yml"), "steps: [{image: wrong}]")
	got, err := Scan(root, nil, rules)
	if err != nil || len(got.Sources) != 1 || got.Sources[0].Path != "roles/db/tasks/install/main.yaml" {
		t.Fatal(got, err)
	}
}
