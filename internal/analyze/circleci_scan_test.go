package analyze

import "testing"

func TestScanCircleCI(t *testing.T) {
	result, err := Scan("../../testdata/circleci", nil, mustLoadDefaultRules(t))
	if err != nil || len(result.Sources) != 2 {
		t.Fatal(result, err)
	}
	s := sourceForPath(t, result, ".circleci/config.yml")
	if s.Detector != "circleci" || s.Analysis.Extraction != ExtractionComplete || len(s.Dependencies) != 4 {
		t.Fatal(s)
	}
	orb := dependencyByName(t, s.Dependencies, "circleci/node")
	if orb.SourceGroup != "orbs.node" || orb.VersionConstraint != "5.1.0" || orb.Version != "" || orb.PackageType != "generic" {
		t.Fatal(orb)
	}
	img := dependencyByName(t, s.Dependencies, "cimg/base")
	if img.SourceGroup != "executors.tools.docker[0].image" || img.Version != "2024.01" || img.Scope != ScopeBuild || img.Relationship != RelationshipDirect || img.PackageType != "docker" {
		t.Fatal(img)
	}
	nested := sourceForPath(t, result, "nested/.circleci/config.yaml")
	if d := dependencyByName(t, nested.Dependencies, "registry.example.org:5000/org/demo"); d.Version != "1.0" {
		t.Fatal(d)
	}
}
