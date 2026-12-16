package analyze

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestScanPixiLock(t *testing.T) {
	fixture := filepath.Join("..", "..", "testdata", "python", "pixi-lock")
	content, err := os.ReadFile(filepath.Join(fixture, "pixi.lock"))
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "nested", "pixi.lock"), string(content))
	mustWriteFile(t, filepath.Join(root, "nested", "pixi.lock.bak"), string(content))
	mustWriteFile(t, filepath.Join(root, "foreign", "pixi.lock"), "version: 7\nmetadata: {}\npackage: []\n")
	mustWriteFile(t, filepath.Join(root, "broken", "pixi.lock"), "version: 7\npackages: [\n")
	partial := strings.Replace(string(content), "      - pypi: ./", "      - pypi: https://packages.example/absent-1.0.tar.gz", 1)
	mustWriteFile(t, filepath.Join(root, "partial", "pixi.lock"), partial)

	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Sources) != 3 {
		t.Fatalf("sources = %+v", result.Sources)
	}
	broken := sourceForPath(t, result, "broken/pixi.lock")
	assertPythonAnalysis(t, broken, PresenceUnknown, ExtractionFailed)
	if len(broken.Diagnostics) == 0 {
		t.Fatal("missing parse diagnostic")
	}

	source := sourceForPath(t, result, "nested/pixi.lock")
	if source.Detector != "python-pixi-lock" || source.Form != "lockfile" || !slices.Equal(source.Roles, []SourceRole{"resolution", "integrity"}) {
		t.Fatalf("source metadata = %+v", source)
	}
	assertPythonAnalysis(t, source, PresencePresent, ExtractionComplete)
	want := []DependencyReference{
		{PackageType: "pypi", Raw: "dependency==2.0", Name: "dependency", Version: "2.0"},
		{PackageType: "pypi", Raw: "example-lib==1.0", Name: "example-lib", Version: "1.0"},
		{PackageType: "pypi", Raw: "example-lib==1.1", Name: "example-lib", Version: "1.1"},
	}
	partialSource := sourceForPath(t, result, "partial/pixi.lock")
	assertPythonAnalysis(t, partialSource, PresencePresent, ExtractionPartial)
	if len(partialSource.Diagnostics) != 1 || partialSource.Diagnostics[0].Code != incompleteExtractionCode ||
		!equalDependencies(partialSource.Dependencies, want) {
		t.Fatalf("partial source = %+v, want dependencies %+v and one diagnostic", partialSource, want)
	}
	if !equalDependencies(source.Dependencies, want) {
		t.Fatalf("dependencies = %#v, want %#v", source.Dependencies, want)
	}
}
