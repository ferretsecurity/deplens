package analyze

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestScanPlainPythonPinLists(t *testing.T) {
	root := t.TempDir()
	fixture := filepath.Join("..", "..", "testdata", "python", "requirements-pin-lists")
	for _, path := range []string{"backend/requirements.prod.lock", "deploy/requirements_dev"} {
		mustCopyFile(t, filepath.Join(fixture, path), filepath.Join(root, path))
	}
	mustWriteFile(t, filepath.Join(root, "requirements"), "demo==1\n")
	mustWriteFile(t, filepath.Join(root, "requirements.txt"), "demo>=1\n")
	mustWriteFile(t, filepath.Join(root, "compiled", "requirements.lock"), pipCompileBanner+"\ndemo==1\n")
	for _, name := range []string{
		"constraints.lock", "myrequirements.lock", "requirements.py", "requirements_prod.md",
		"requirements.dev", "requirementsdev", "requirements.lock.backup", "deps.lock",
	} {
		mustWriteFile(t, filepath.Join(root, name), "demo==1\n")
	}
	mustWriteFile(t, filepath.Join(root, "docs", "requirements.lock"), "# Example\n    demo==1\n")
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]struct {
		id    DetectorID
		form  SourceForm
		roles []SourceRole
		count int
	}{
		"backend/requirements.prod.lock": {"python-requirements-pin-lock", FormLockfile, []SourceRole{RoleResolution}, 2},
		"compiled/requirements.lock":     {"python-compiled-requirements-lock", FormLockfile, []SourceRole{RoleResolution, RoleIntegrity}, 1},
		"deploy/requirements_dev":        {"python-requirements-pin-list", FormRequirements, []SourceRole{RoleDeclaration, RoleConstraint}, 1},
		"requirements":                   {"python-requirements-pin-list", FormRequirements, []SourceRole{RoleDeclaration, RoleConstraint}, 1},
		"requirements.txt":               {"python-requirements", FormRequirements, []SourceRole{RoleDeclaration, RoleConstraint}, 1},
	}
	if len(result.Sources) != len(want) {
		t.Fatalf("unexpected sources: %+v", result.Sources)
	}
	for _, source := range result.Sources {
		expect := want[source.Path]
		if source.Detector != expect.id || source.Form != expect.form || source.Analysis != completeAnalysis(source.Dependencies) ||
			!slices.Equal(source.Roles, expect.roles) || len(source.Dependencies) != expect.count {
			t.Fatalf("unexpected source: %+v", source)
		}
		for _, dep := range source.Dependencies {
			if dep.PackageType != "pypi" || dep.VERS == "" || dep.OriginKind != OriginRegistry {
				t.Fatalf("unexpected dependency at %s: %+v", source.Path, dep)
			}
		}
	}
}

func TestScanPlainPythonPinListsRequireReadableFiles(t *testing.T) {
	root := t.TempDir()
	if err := os.Symlink(filepath.Join(root, "missing"), filepath.Join(root, "requirements_missing")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil || len(result.Sources) != 0 {
		t.Fatalf("got %+v, %v", result.Sources, err)
	}
}
