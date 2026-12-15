package analyze

import "testing"

func TestScanDevContainer(t *testing.T) {
	result, err := Scan("../../testdata/devcontainer", nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, ".devcontainer/devcontainer.json")
	if s.Detector != "devcontainer" || s.Analysis.Extraction != ExtractionComplete || len(s.Dependencies) != 3 {
		t.Fatal(s)
	}
	base := dependencyByName(t, s.Dependencies, "example.org:5000/base")
	feature := dependencyByName(t, s.Dependencies, "ghcr.io/devcontainers/features/node")
	tool := dependencyByName(t, s.Dependencies, "node")
	if base.Version != "3.20" || base.SourceGroup != "image" || base.Scope != ScopeDevelopment || feature.PackageType != "docker" || feature.Version != "1" || feature.SourceGroup != "features" || tool.VersionConstraint != "22.10.0" || tool.PackageType != "generic" || tool.SourceGroup != "features.ghcr.io/devcontainers/features/node:1.version" {
		t.Fatal(s)
	}
	other := sourceForPath(t, result, ".devcontainer.json")
	if len(other.Dependencies) != 1 || other.Dependencies[0].Name != "ghcr.io/example/tools/python" {
		t.Fatal(other)
	}
}
