package analyze

import (
	"os"
	"path/filepath"
	"testing"
)

func TestGithubActionsLockFixture(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "github-actions", "lockfile"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	source := sourceForPath(t, result, ".github/workflows/actions.lock")
	if source.Detector != "github-actions-lock" || source.Form != FormLockfile || source.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete}) {
		t.Fatalf("source = %+v", source)
	}
	want := []DependencyReference{
		{PackageType: "github", Raw: "acme/tool@release@main", Name: "acme/tool", Version: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef", SourceGroup: "dependencies", OriginKind: OriginGit, Scope: ScopeRuntime, Attributes: map[string]string{"source_ref": "release@main", "source_url": "https://acme.ghe.com/acme/tool"}},
		{PackageType: "github", Raw: "actions/checkout@11d5960a326750d5838078e36cf38b85af677262", Name: "actions/checkout", Version: "11d5960a326750d5838078e36cf38b85af677262", SourceGroup: "dependencies", OriginKind: OriginGit, Scope: ScopeRuntime, Attributes: map[string]string{"source_ref": "v4"}},
		{PackageType: "github", Raw: "actions/checkout@v4", Name: "actions/checkout", Version: "11d5960a326750d5838078e36cf38b85af677262", SourceGroup: "dependencies", OriginKind: OriginGit, Scope: ScopeRuntime, Attributes: map[string]string{"source_ref": "v4"}},
		{PackageType: "github", Raw: "actions/setup-node@v4", Name: "actions/setup-node", Version: "49933ea5288caeca8642d1e84afbd3f7d6820020", SourceGroup: "dependencies", OriginKind: OriginGit, Scope: ScopeRuntime, Attributes: map[string]string{"source_ref": "v4"}},
	}
	if !equalDependencies(source.Dependencies, want) {
		t.Fatalf("dependencies = %#v, want %#v", source.Dependencies, want)
	}
}

func TestGithubActionsLockPathSelection(t *testing.T) {
	root := t.TempDir()
	for _, path := range []string{"actions.lock", "other/actions.lock", ".github/actions.lock", ".github/workflows/actions.lock", "nested/.github/workflows/actions.lock"} {
		fullPath := filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(fullPath, []byte("version: v0.0.3\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Sources) != 2 {
		t.Fatalf("sources = %+v", result.Sources)
	}
	for _, path := range []string{".github/workflows/actions.lock", "nested/.github/workflows/actions.lock"} {
		if source := sourceForPath(t, result, path); source.Detector != "github-actions-lock" {
			t.Fatalf("source = %+v", source)
		}
	}
}
