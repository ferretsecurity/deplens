package analyze

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

const outsideMarker = "content-from-outside"

// scanRootFixture returns a scan root and a sibling directory outside it.
func scanRootFixture(t *testing.T) (root, outside string) {
	t.Helper()
	base := t.TempDir()
	root, outside = filepath.Join(base, "root"), filepath.Join(base, "outside")
	for _, dir := range []string{root, outside} {
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return root, outside
}

func mustSymlink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
}

func scanSources(t *testing.T, root string) map[string]DependencySourceResult {
	t.Helper()
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	output, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(output), outsideMarker) {
		t.Errorf("scan output holds content from outside the scan root: %s", output)
	}
	sources := make(map[string]DependencySourceResult)
	for _, source := range result.Sources {
		sources[source.Path] = source
	}
	return sources
}

func assertReadFailed(t *testing.T, source DependencySourceResult) {
	t.Helper()
	if source.Analysis != failedAnalysis() || len(source.Diagnostics) != 1 || source.Diagnostics[0].Code != "source-read-failed" {
		t.Errorf("expected one source-read-failed diagnostic, got %#v", source)
	}
}

func assertOnlyDependency(t *testing.T, source DependencySourceResult, name string) {
	t.Helper()
	if source.Analysis.Extraction != ExtractionComplete || len(source.Dependencies) != 1 || source.Dependencies[0].Name != name {
		t.Errorf("expected only dependency %q, got %#v", name, source)
	}
}

func TestScanRefusesFileLinksOutsideRoot(t *testing.T) {
	for _, tc := range []struct{ name, content string }{
		{"requirements.txt", outsideMarker + "==1.0\n"},
		{"go.mod", outsideMarker + "\n"},
		{"pyproject.toml", "[project]\ndependencies = ['" + outsideMarker + "']\n"},
		{"pnpm-workspace.yaml", "packages: ['" + outsideMarker + "']\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, outside := scanRootFixture(t)
			target := filepath.Join(outside, "file")
			mustWriteFile(t, target, tc.content)
			mustSymlink(t, "../../outside/file", filepath.Join(root, "relative", tc.name))
			mustSymlink(t, target, filepath.Join(root, "absolute", tc.name))
			mustWriteFile(t, filepath.Join(root, "requirements-dev.txt"), "requests==2.32.3\n")

			sources := scanSources(t, root)

			assertReadFailed(t, sources["relative/"+tc.name])
			assertReadFailed(t, sources["absolute/"+tc.name])
			assertOnlyDependency(t, sources["requirements-dev.txt"], "requests")
		})
	}
}

func TestScanFollowsFileLinksInsideRoot(t *testing.T) {
	root, _ := scanRootFixture(t)
	target := filepath.Join(root, "shared", "deps")
	mustWriteFile(t, target, "requests==2.32.3\n")
	mustWriteFile(t, filepath.Join(root, "vendor", "deps"), "requests==2.32.3\n")
	mustSymlink(t, "../shared/deps", filepath.Join(root, "relative", "requirements.txt"))
	mustSymlink(t, target, filepath.Join(root, "absolute", "requirements.txt"))
	mustSymlink(t, "../absolute/requirements.txt", filepath.Join(root, "chain", "requirements.txt"))
	mustSymlink(t, "../vendor/deps", filepath.Join(root, "ignored", "requirements.txt"))

	sources := scanSources(t, root)

	for _, dir := range []string{"relative", "absolute", "chain", "ignored"} {
		assertOnlyDependency(t, sources[dir+"/requirements.txt"], "requests")
	}
}

func TestScanRefusesRequirementsIncludesOutsideRoot(t *testing.T) {
	for _, tc := range []struct{ name, include string }{
		{"parent path", "../../outside/file"},
		{"link", "link.txt"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, outside := scanRootFixture(t)
			target := filepath.Join(outside, "file")
			mustWriteFile(t, target, outsideMarker+"==1.0\n")
			mustSymlink(t, target, filepath.Join(root, "app", "link.txt"))
			mustWriteFile(t, filepath.Join(root, "app", "requirements.txt"), "-r "+tc.include+"\nrequests==2.32.3\n")

			source := scanSources(t, root)["app/requirements.txt"]

			if source.Analysis.Extraction != ExtractionPartial || len(source.Dependencies) != 1 || source.Dependencies[0].Name != "requests" {
				t.Errorf("expected partial extraction with only requests, got %#v", source)
			}
			if len(source.Diagnostics) != 1 || source.Diagnostics[0].Code != "included-requirement-unreadable" {
				t.Errorf("expected one included-requirement-unreadable diagnostic, got %#v", source.Diagnostics)
			}
		})
	}
}

func TestScanFollowsRequirementsIncludesInsideRoot(t *testing.T) {
	root, _ := scanRootFixture(t)
	mustWriteFile(t, filepath.Join(root, "shared", "common.txt"), "requests==2.32.3\n")
	mustSymlink(t, "shared", filepath.Join(root, "linked"))
	mustWriteFile(t, filepath.Join(root, "direct", "requirements.txt"), "-r ../shared/common.txt\n")
	mustWriteFile(t, filepath.Join(root, "through-link", "requirements.txt"), "-r ../linked/common.txt\n")

	sources := scanSources(t, root)

	assertOnlyDependency(t, sources["direct/requirements.txt"], "requests")
	assertOnlyDependency(t, sources["through-link/requirements.txt"], "requests")
}

func codeownersCheckRun(t *testing.T, root string) CheckRun {
	t.Helper()
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	runs := filterCheckRuns(result.CheckRuns, "dependency-source-codeowners-missing")
	if len(runs) != 1 {
		t.Fatalf("expected one CODEOWNERS check run, got %#v", runs)
	}
	return runs[0]
}

func TestScanRefusesCodeownersDirectoryLinkOutsideRoot(t *testing.T) {
	root, outside := scanRootFixture(t)
	mustWriteFile(t, filepath.Join(outside, "CODEOWNERS"), "* @"+outsideMarker+"\n")
	mustSymlink(t, outside, filepath.Join(root, ".github"))
	mustWriteFile(t, filepath.Join(root, "requirements.txt"), "requests==2.32.3\n")

	run := codeownersCheckRun(t, root)

	if run.Status != CheckFailed || run.ReasonCode != "codeowners-read-failed" {
		t.Errorf("expected codeowners-read-failed, got %#v", run)
	}
}

func TestScanFollowsCodeownersDirectoryLinkInsideRoot(t *testing.T) {
	root, _ := scanRootFixture(t)
	mustWriteFile(t, filepath.Join(root, "meta", "CODEOWNERS"), "* @owner\n")
	mustSymlink(t, "meta", filepath.Join(root, ".github"))
	mustWriteFile(t, filepath.Join(root, "requirements.txt"), "requests==2.32.3\n")

	run := codeownersCheckRun(t, root)

	if run.Status != CheckCompleted {
		t.Errorf("expected a completed check run, got %#v", run)
	}
}

func TestScanThroughLinkedRootFindsSameSources(t *testing.T) {
	root, _ := scanRootFixture(t)
	mustWriteFile(t, filepath.Join(root, "shared", "deps"), "requests==2.32.3\n")
	mustWriteFile(t, filepath.Join(root, "app", "requirements.txt"), "requests==2.32.3\n")
	link := filepath.Join(filepath.Dir(root), "link")
	mustSymlink(t, root, link)

	direct, linked := scanSources(t, root), scanSources(t, link)

	if len(linked) != 1 || !reflect.DeepEqual(linked, direct) {
		t.Errorf("scan through a link: got %#v, want %#v", linked, direct)
	}
}

func TestScanThroughLinkedRootFollowsAbsoluteLinkInside(t *testing.T) {
	root, _ := scanRootFixture(t)
	target := filepath.Join(root, "shared", "deps")
	mustWriteFile(t, target, "requests==2.32.3\n")
	mustSymlink(t, target, filepath.Join(root, "app", "requirements.txt"))
	link := filepath.Join(filepath.Dir(root), "link")
	mustSymlink(t, root, link)

	assertOnlyDependency(t, scanSources(t, link)["app/requirements.txt"], "requests")
}

func TestScanKeepsRootWithIgnoredName(t *testing.T) {
	root, _ := scanRootFixture(t)
	mustWriteFile(t, filepath.Join(root, "requirements.txt"), "requests==2.32.3\n")
	link := filepath.Join(filepath.Dir(root), "link")
	mustSymlink(t, root, link)

	for _, scanned := range []string{root, link} {
		result, err := Scan(scanned, []string{filepath.Base(scanned)}, mustLoadDefaultRules(t))
		if err != nil {
			t.Fatal(err)
		}
		if len(result.Sources) != 1 || result.Root != scanned {
			t.Errorf("scan of %q: got root %q and sources %#v", scanned, result.Root, result.Sources)
		}
	}
}

func TestScanRefusesIncludeFromFileWithBackslashInName(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a backslash separates directories on Windows")
	}
	root, outside := scanRootFixture(t)
	mustWriteFile(t, filepath.Join(outside, "file"), outsideMarker+"==1.0\n")
	mustWriteFile(t, filepath.Join(root, `sub\requirements.txt`), "-r ../outside/file\n")

	source := scanSources(t, root)["sub/requirements.txt"]

	if len(source.Diagnostics) != 1 || source.Diagnostics[0].Code != "included-requirement-unreadable" {
		t.Errorf("expected one included-requirement-unreadable diagnostic, got %#v", source)
	}
}

func TestScanReadFailureMessagesGiveOnlyTheReason(t *testing.T) {
	root, _ := scanRootFixture(t)
	mustWriteFile(t, filepath.Join(root, "requirements.txt"), "-r missing.txt\n")
	broken := filepath.Join(root, "broken", "requirements.txt")
	mustSymlink(t, "nowhere", broken)

	sources := scanSources(t, root)

	for path, want := range map[string]string{
		"requirements.txt":        `could not read included requirements file "missing.txt": no such file or directory`,
		"broken/requirements.txt": fmt.Sprintf("read candidate file %q: no such file or directory", broken),
	} {
		diagnostics := sources[path].Diagnostics
		if len(diagnostics) != 1 || diagnostics[0].Message != want {
			t.Errorf("%s: got %#v, want message %q", path, diagnostics, want)
		}
	}
}
