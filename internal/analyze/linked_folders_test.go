package analyze

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

const (
	linkedWorkflow = "on: push\njobs:\n  build:\n    runs-on: ubuntu-latest\n    steps:\n      - uses: actions/checkout@v4\n"
	linkedCircleCI = "version: 2.1\njobs:\n  build:\n    docker:\n      - image: cimg/base:2024.01\n"
	linkedReqs     = "requests==2.32.3\n"
)

type foundSource struct{ path, linkPath string }

func foundSources(result ScanResult) []foundSource {
	found := []foundSource{}
	for _, source := range result.Sources {
		found = append(found, foundSource{source.Path, source.LinkPath})
	}
	return found
}

// linkTree creates files and links below root. A link target that starts with
// "/" is turned into an absolute path inside root.
func linkTree(t *testing.T, root string, files, links map[string]string) {
	t.Helper()
	for name, content := range files {
		mustWriteFile(t, filepath.Join(root, filepath.FromSlash(name)), content)
	}
	for name, target := range links {
		if rest, ok := strings.CutPrefix(target, "/"); ok {
			target = filepath.Join(root, rest)
		}
		mustSymlink(t, target, filepath.Join(root, filepath.FromSlash(name)))
	}
}

func TestScanFindsFilesThroughLinkedFolders(t *testing.T) {
	workflow := map[string]string{"ci/github/workflows/a.yml": linkedWorkflow}
	viaGitHub := []foundSource{{"ci/github/workflows/a.yml", ".github/workflows/a.yml"}}
	reqs := map[string]string{"ci/reqs/dev.txt": linkedReqs}
	viaReqs := []foundSource{{"ci/reqs/dev.txt", "requirements/dev.txt"}}
	for _, tc := range []struct {
		name         string
		files, links map[string]string
		skipped      []string
		want         []foundSource
	}{
		{name: "workflows", files: workflow, links: map[string]string{".github": "ci/github"}, want: viaGitHub},
		{name: "requirements folder", files: reqs, links: map[string]string{"requirements": "ci/reqs"}, want: viaReqs},
		{name: "absolute link", files: workflow, links: map[string]string{".github": "/ci/github"}, want: viaGitHub},
		{name: "chained link", files: workflow, links: map[string]string{".github": "alias", "alias": "ci/github"}, want: viaGitHub},
		{name: "nested link", files: workflow, links: map[string]string{"app/.github": "../ci/github"},
			want: []foundSource{{"ci/github/workflows/a.yml", "app/.github/workflows/a.yml"}}},
		{name: "link deeper than the target", files: map[string]string{"ci/circle/config.yml": linkedCircleCI},
			links: map[string]string{"x/.circleci": "../ci/circle"},
			want:  []foundSource{{"ci/circle/config.yml", "x/.circleci/config.yml"}}},
		{name: "link to the root", files: map[string]string{"a.txt": linkedReqs}, links: map[string]string{"x/requirements": ".."},
			want: []foundSource{{"a.txt", "x/requirements/a.txt"}}},
		{name: "already found at the real path", files: map[string]string{"shared/lib/requirements.txt": linkedReqs},
			links: map[string]string{"lib": "shared/lib"}, want: []foundSource{{"shared/lib/requirements.txt", ""}}},
		{name: "loops", files: map[string]string{"api/requirements.txt": linkedReqs, "api/notes.md": "x"},
			links: map[string]string{"api/back": "..", "api/self": ".", "loop": "loop"},
			want:  []foundSource{{"api/requirements.txt", ""}}},
		{name: "link into a skipped folder", files: map[string]string{"vendor/github/workflows/a.yml": linkedWorkflow},
			links: map[string]string{".github": "vendor/github"}, skipped: []string{"vendor"}, want: []foundSource{}},
		{name: "link to a skipped folder", files: map[string]string{"vendor/dev.txt": linkedReqs},
			links: map[string]string{"requirements": "vendor"}, skipped: []string{"vendor"}, want: []foundSource{}},
		{name: "link named like a skipped folder", files: map[string]string{"ci/reqs/dev.txt": linkedReqs, "ci/reqs/requirements.txt": linkedReqs},
			links: map[string]string{"requirements": "ci/reqs"}, skipped: []string{"requirements"},
			want: []foundSource{{"ci/reqs/requirements.txt", ""}}},
		{name: "first of two links", files: reqs, links: map[string]string{"b/requirements": "../ci/reqs", "a/requirements": "../ci/reqs"},
			want: []foundSource{{"ci/reqs/dev.txt", "a/requirements/dev.txt"}}},
		{name: "first link that gives a source", files: workflow, links: map[string]string{"aaa": "ci/github", ".github": "ci/github", "zzz": "ci/github"},
			want: viaGitHub},
		{name: "two links needed", files: map[string]string{"real/flows/a.yml": linkedWorkflow},
			links: map[string]string{"ci/github/workflows": "../../real/flows", ".github": "ci/github"}, want: []foundSource{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, _ := scanRootFixture(t)
			linkTree(t, root, tc.files, tc.links)

			result := scanSkipping(t, root, tc.skipped...)

			if got := foundSources(result); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %#v, want %#v", got, tc.want)
			}
		})
	}
}

func TestScanAnalyzesLinkedFileAtItsRealPath(t *testing.T) {
	root, _ := scanRootFixture(t)
	linkTree(t, root, map[string]string{"ci/reqs/dev.txt": "-r ../base.txt\n", "ci/base.txt": linkedReqs},
		map[string]string{"app/x/requirements": "../../ci/reqs"})

	source := sourceForPath(t, scanSkipping(t, root), "ci/reqs/dev.txt")

	assertOnlyDependency(t, source, "requests")
}

func TestScanDoesNotFollowFolderLinksOutsideRoot(t *testing.T) {
	root, outside := scanRootFixture(t)
	mustWriteFile(t, filepath.Join(outside, "dev.txt"), outsideMarker+"==1.0\n")
	mustSymlink(t, outside, filepath.Join(root, "requirements"))
	mustSymlink(t, "../outside", filepath.Join(root, "relative", "requirements"))

	if sources := scanSources(t, root); len(sources) != 0 {
		t.Errorf("expected no sources, got %#v", sources)
	}
}

func TestScanRefusesOutsideFileLinkInLinkedFolder(t *testing.T) {
	root, outside := scanRootFixture(t)
	mustWriteFile(t, filepath.Join(outside, "file"), outsideMarker+"==1.0\n")
	linkTree(t, root, nil, map[string]string{"ci/reqs/dev.txt": "../../../outside/file", "requirements": "ci/reqs"})

	source := scanSources(t, root)["ci/reqs/dev.txt"]

	assertReadFailed(t, source)
	if source.LinkPath != "requirements/dev.txt" {
		t.Errorf("unexpected link path %q", source.LinkPath)
	}
}

func TestScanDoesNotTreatBackslashesInLinkedFoldersAsSeparators(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a backslash separates directories on Windows")
	}
	root, _ := scanRootFixture(t)
	linkTree(t, root, map[string]string{"ci/reqs/keep": "x", `ci\reqs\dev.txt`: linkedReqs, "other/dev.txt": linkedReqs},
		map[string]string{"requirements": "ci/reqs", `x\requirements`: "other"})

	if found := foundSources(scanSkipping(t, root)); len(found) != 0 {
		t.Errorf("expected no sources, got %#v", found)
	}
}

func TestScanLinkedSourceIsCoveredByRealPathCodeowners(t *testing.T) {
	root, _ := scanRootFixture(t)
	linkTree(t, root, map[string]string{"ci/github/workflows/a.yml": linkedWorkflow, "CODEOWNERS": "/ci/ @owner\n"},
		map[string]string{".github": "ci/github"})

	result := scanSkipping(t, root)

	runs := filterCheckRuns(result.CheckRuns, "dependency-source-codeowners-missing")
	if len(result.Sources) != 1 || len(runs) != 1 || runs[0].Status != CheckCompleted || len(findingsForCheck(result.Findings, "dependency-source-codeowners-missing")) != 0 {
		t.Errorf("expected one covered source, got %#v %#v %#v", result.Sources, runs, result.Findings)
	}
}

func TestScanThroughLinkedRootFollowsLinkedFolders(t *testing.T) {
	root, _ := scanRootFixture(t)
	linkTree(t, root, map[string]string{"ci/reqs/dev.txt": linkedReqs}, map[string]string{"requirements": "/ci/reqs"})
	link := filepath.Join(filepath.Dir(root), "link")
	mustSymlink(t, root, link)

	got := foundSources(scanSkipping(t, link))

	if want := []foundSource{{"ci/reqs/dev.txt", "requirements/dev.txt"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %#v, want %#v", got, want)
	}
}

// No built-in rule has both a path-glob and generate, so this needs a custom rule.
func TestScanGeneratesBesideTheRealFileOfALinkedSource(t *testing.T) {
	root, _ := scanRootFixture(t)
	linkTree(t, root, map[string]string{"ci/shared/deps.cfg": "[options]\ninstall_requires =\n    requests==2.32.3\n"},
		map[string]string{".config": "ci/shared"})
	rules := filepath.Join(t.TempDir(), "rules.yaml")
	mustWriteFile(t, rules, `rules:
  - id: linked-cfg
    generate: [python-requirements]
    form: manifest
    roles: [declaration]
    package-type: pypi
    path-glob: '**/.config/*.cfg'
    analyzer:
      type: ini
      queries:
        - section: options
          key: install_requires
`)
	ruleset, err := ComposeRules("", []string{rules})
	if err != nil {
		t.Fatal(err)
	}
	result, err := Scan(root, nil, ruleset)
	if err != nil {
		t.Fatal(err)
	}
	if err := GeneratePythonRequirements(&result, false); err != nil {
		t.Fatal(err)
	}
	want := []string{"ci/shared/deps.cfg-options.install_requires.generated-requirements.txt"}
	if !reflect.DeepEqual(result.Generation.Paths, want) {
		t.Fatalf("got %#v", result.Generation)
	}
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(want[0]))); err != nil {
		t.Error(err)
	}
}
