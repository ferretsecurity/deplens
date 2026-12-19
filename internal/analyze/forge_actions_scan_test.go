package analyze

import (
	"path/filepath"
	"testing"
)

func TestForgeWorkflowOrigins(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "forge-actions"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	forge := sourceForPath(t, result, ".forgejo/workflows/build.yml")
	gitea := sourceForPath(t, result, ".gitea/workflows/release.yaml")
	if forge.Detector != "forgejo-actions-workflow" || gitea.Detector != "gitea-actions-workflow" {
		t.Fatalf("%s %s", forge.Detector, gitea.Detector)
	}
	explicit := dependencyByName(t, forge.Dependencies, "team/tools/build")
	if explicit.Attributes["source_url"] != "https://code.example.org/team/tools" || explicit.Attributes["source_path"] != "build" || explicit.Attributes["source_ref"] != "v2" || explicit.Raw != "https://code.example.org/team/tools/build@v2" {
		t.Errorf("%+v", explicit)
	}
	for _, dep := range []DependencyReference{
		dependencyByName(t, forge.Dependencies, "actions/setup-node"),
		dependencyByName(t, gitea.Dependencies, "actions/checkout"),
		dependencyByName(t, gitea.Dependencies, "team/ci/.gitea/workflows/release.yml"),
	} {
		if dep.PackageType != "generic" || dep.OriginKind != OriginGit || dep.Attributes["source_url"] != "" || dep.Attributes["source_ref"] == "" {
			t.Errorf("%+v", dep)
		}
	}
	if node := dependencyByName(t, forge.Dependencies, "node"); node.VersionConstraint != "22" || node.Scope != ScopeBuild {
		t.Errorf("%+v", node)
	}
	if image := dependencyByName(t, forge.Dependencies, "alpine"); image.PackageType != "docker" {
		t.Errorf("%+v", image)
	}
}

func TestForgeWorkflowBoundaries(t *testing.T) {
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, ".forgejo", "workflows", "empty.yml"), "name: example")
	mustWriteFile(t, filepath.Join(root, ".gitea", "workflows", "other", "example.yml"), "jobs: {build: {steps: []}}")
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil || len(result.Sources) != 0 {
		t.Fatalf("%+v %v", result, err)
	}
}
