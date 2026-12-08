package analyze

import (
	"path/filepath"
	"slices"
	"testing"
)

func TestScanPylockPackageVersions(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "python", "pylock"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Sources) != 1 {
		t.Fatalf("sources = %+v", result.Sources)
	}
	source := result.Sources[0]
	if source.Detector != "python-pylock" || source.Form != "lockfile" || !slices.Equal(source.Roles, []SourceRole{"resolution", "integrity"}) {
		t.Fatalf("source metadata = %+v", source)
	}
	assertPythonAnalysis(t, source, PresencePresent, ExtractionComplete)
	want := []DependencyReference{
		{PackageType: "pypi", Raw: "requests", Name: "requests", Version: "2.32.3", SourceGroup: "packages.name"},
		{PackageType: "pypi", Raw: "urllib3", Name: "urllib3", Version: "2.3.0", SourceGroup: "packages.name"},
		{PackageType: "pypi", Raw: "urllib3", Name: "urllib3", Version: "2.2.3", SourceGroup: "packages.name"},
		{PackageType: "pypi", Raw: "local-project", Name: "local-project", SourceGroup: "packages.name"},
	}
	if !equalDependencies(source.Dependencies, want) {
		t.Fatalf("dependencies = %#v, want %#v", source.Dependencies, want)
	}
}

func TestScanPylockMixedEntries(t *testing.T) {
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "pylock.toml"), `[[packages]]
name = 7
[[packages]]
name = "local"
version = 1
[[packages]]
name = "pinned"
version = "1.0"
`)
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	source := sourceForPath(t, result, "pylock.toml")
	want := []DependencyReference{
		{PackageType: "pypi", Raw: "local", Name: "local", SourceGroup: "packages.name"},
		{PackageType: "pypi", Raw: "pinned", Name: "pinned", Version: "1.0", SourceGroup: "packages.name"},
	}
	if !equalDependencies(source.Dependencies, want) {
		t.Fatalf("dependencies = %#v, want %#v", source.Dependencies, want)
	}
}

func TestScanPylockFilenames(t *testing.T) {
	ruleset := mustLoadDefaultRules(t)
	for _, name := range []string{"pylock.toml", "pylock.docs.toml", "pylock.ci-test.toml", "pylock..toml", "pylock.a.b.toml", "Pylock.toml", "pylock.docs.TOML", "other.toml", "pylock.toml.bak"} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			mustWriteFile(t, filepath.Join(root, "nested", name), "[[packages]]\nname = 'example'\n")
			result, err := Scan(root, nil, ruleset)
			if err != nil {
				t.Fatal(err)
			}
			want := name == "pylock.toml" || name == "pylock.docs.toml" || name == "pylock.ci-test.toml"
			if (len(result.Sources) == 1) != want {
				t.Fatalf("sources = %+v, want match %v", result.Sources, want)
			}
		})
	}
}

func TestScanPylockEmptyAndInvalid(t *testing.T) {
	for _, test := range []struct {
		name    string
		content string
		failed  bool
	}{
		{"empty", "lock-version = '1.0'\npackages = []\n", false},
		{"metadata only", "[tool.example]\nname = 'not-a-package'\n", false},
		{"invalid TOML", "[[packages]\n", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			mustWriteFile(t, filepath.Join(root, "pylock.toml"), test.content)
			result, err := Scan(root, nil, mustLoadDefaultRules(t))
			if err != nil {
				t.Fatal(err)
			}
			if !test.failed {
				if len(result.Sources) != 0 {
					t.Fatalf("sources = %+v", result.Sources)
				}
				return
			}
			source := sourceForPath(t, result, "pylock.toml")
			assertPythonAnalysis(t, source, PresenceUnknown, ExtractionFailed)
			if len(source.Diagnostics) == 0 {
				t.Fatal("missing parse diagnostic")
			}
		})
	}
}
