package analyze

import (
	"path/filepath"
	"testing"
)

func TestScanXcodeGen(t *testing.T) {
	rules := mustLoadDefaultRules(t)
	result, err := Scan("../../testdata/xcodegen", nil, rules)
	if err != nil || len(result.Sources) != 1 {
		t.Fatal(result, err)
	}
	s := sourceForPath(t, result, "project.yml")
	if s.Detector != "xcodegen" || s.Analysis.Extraction != ExtractionComplete || len(s.Dependencies) != 2 {
		t.Fatal(s)
	}
	d := dependencyByName(t, s.Dependencies, "RemoteKit")
	if d.VersionConstraint != "6.0" || d.Attributes["source_url"] != "https://github.com/example/remote.git" || d.OriginKind != OriginGit || d.PackageType != "swift" || d.SourceGroup != "packages" || d.Scope != ScopeRuntime || d.Relationship != RelationshipDirect {
		t.Fatal(d)
	}
	local := dependencyByName(t, s.Dependencies, "LocalKit")
	if local.Attributes["source_path"] != "../LocalKit" || local.OriginKind != OriginPath || local.VersionConstraint != "" {
		t.Fatal(local)
	}
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "other", "project.yml"), "- unrelated")
	const body = "name: Demo\npackages: {Kit: {path: ../Kit}}\n"
	mustWriteFile(t, filepath.Join(root, "project.yml"), body)
	mustWriteFile(t, filepath.Join(root, "other.yml"), body+"targets: {}")
	mustWriteFile(t, filepath.Join(root, "app", "project.yaml"), body+"targets: {}")
	got, err := Scan(root, nil, rules)
	if err != nil || len(got.Sources) != 1 || got.Sources[0].Path != "app/project.yaml" {
		t.Fatal(got, err)
	}
}
