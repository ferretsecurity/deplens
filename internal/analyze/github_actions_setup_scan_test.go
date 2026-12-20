package analyze

import (
	"path/filepath"
	"testing"
)

func TestScanGitHubSetupToolVersions(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "github-setup"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, ".github/workflows/build.yml")
	if len(s.Dependencies) != 4 {
		t.Fatalf("%+v", s)
	}
	node := dependencyByName(t, s.Dependencies, "node")
	if node.VersionConstraint != "22.x" || node.PackageType != "generic" || node.SourceGroup != "jobs.build.steps[0].with.node-version" {
		t.Fatalf("%+v", node)
	}
	pnpm := dependencyByName(t, s.Dependencies, "pnpm")
	action := dependencyByName(t, s.Dependencies, "pnpm/action-setup")
	if pnpm.VersionConstraint != "10.15.0" || action.VersionConstraint != "v4" || action.PackageType != "github" {
		t.Fatalf("%+v %+v", pnpm, action)
	}
}
