package analyze

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

const skippedReason = "file is in a skipped folder"

func scanSkipping(t *testing.T, root string, skipped ...string) ScanResult {
	t.Helper()
	result, err := Scan(root, skipped, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func assertDiagnostic(t *testing.T, source DependencySourceResult, code, message string) {
	t.Helper()
	for _, diagnostic := range source.Diagnostics {
		if diagnostic.Code == code && strings.Contains(diagnostic.Message, message) {
			return
		}
	}
	t.Errorf("expected %s diagnostic with %q, got %#v", code, message, source)
}

func TestScanRefusesFileLinksIntoSkippedFolders(t *testing.T) {
	for _, tc := range []struct{ name, link, target, content, skipped string }{
		{"relative link into .git", "app/requirements.txt", ".git/config", "requests==2.32.3\n", ".git"},
		{"nested skipped folder", "app/requirements.txt", "lib/vendor/x/deps", "requests==2.32.3\n", "vendor"},
		{"pyproject", "app/pyproject.toml", "vendor/p.toml", "[project]\ndependencies = ['requests']\n", "vendor"},
		{"name from the skip list", "app/requirements.txt", "third_party/deps", "requests==2.32.3\n", "third_party"},
		{"selector-only rule with content", "app/pnpm-workspace.yaml", "vendor/w.yaml", "packages: ['a']\n", "vendor"},
	} {
		for _, absolute := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s absolute=%t", tc.name, absolute), func(t *testing.T) {
				root, _ := scanRootFixture(t)
				target := filepath.Join(root, filepath.FromSlash(tc.target))
				mustWriteFile(t, target, tc.content)
				link := filepath.Join(root, filepath.FromSlash(tc.link))
				if !absolute {
					var err error
					if target, err = filepath.Rel(filepath.Dir(link), target); err != nil {
						t.Fatal(err)
					}
				}
				mustSymlink(t, target, link)

				source := sourceForPath(t, scanSkipping(t, root, tc.skipped), tc.link)

				assertReadFailed(t, source)
				assertDiagnostic(t, source, "source-read-failed", skippedReason)
			})
		}
	}
}

func TestScanRefusesRequirementsIncludesInSkippedFolders(t *testing.T) {
	for _, tc := range []struct{ name, include string }{
		{"direct", "../vendor/x/deps.txt"},
		{"file link", "link.txt"},
		{"folder link", "../folder/deps.txt"},
		{"nested chain", "../shared/first.txt"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, _ := scanRootFixture(t)
			mustWriteFile(t, filepath.Join(root, "vendor", "x", "deps.txt"), "flask==3.0.0\n")
			mustWriteFile(t, filepath.Join(root, "shared", "first.txt"), "-r ../vendor/x/deps.txt\n")
			mustSymlink(t, "../vendor/x/deps.txt", filepath.Join(root, "app", "link.txt"))
			mustSymlink(t, "vendor/x", filepath.Join(root, "folder"))
			mustWriteFile(t, filepath.Join(root, "app", "requirements.txt"), "-r "+tc.include+"\nrequests==2.32.3\n")

			source := sourceForPath(t, scanSkipping(t, root, "vendor"), "app/requirements.txt")

			if source.Analysis.Extraction != ExtractionPartial || len(source.Dependencies) != 1 || source.Dependencies[0].Name != "requests" {
				t.Errorf("expected partial extraction with only requests, got %#v", source)
			}
			assertDiagnostic(t, source, "included-requirement-unreadable", skippedReason)
		})
	}
}

func TestScanReadsPathsThatHaveNoSkippedParentFolder(t *testing.T) {
	for _, tc := range []struct {
		name, include string
		skipped       []string
		setup         func(t *testing.T, root string)
	}{
		{"link named like a skipped folder", "../vendor/deps.txt", []string{"vendor"}, func(t *testing.T, root string) {
			mustWriteFile(t, filepath.Join(root, "libs", "deps.txt"), "requests==2.32.3\n")
			mustSymlink(t, "libs", filepath.Join(root, "vendor"))
		}},
		{"file named like a skipped folder", "../libs/vendor", []string{"vendor"}, func(t *testing.T, root string) {
			mustWriteFile(t, filepath.Join(root, "libs", "vendor"), "requests==2.32.3\n")
		}},
		{"no skip list", "../.git/vendor/deps.txt", nil, func(t *testing.T, root string) {
			mustWriteFile(t, filepath.Join(root, ".git", "vendor", "deps.txt"), "requests==2.32.3\n")
		}},
		{"scan root named like a skipped folder", "../libs/deps.txt", []string{"root"}, func(t *testing.T, root string) {
			mustWriteFile(t, filepath.Join(root, "libs", "deps.txt"), "requests==2.32.3\n")
		}},
		{"name missing from the skip list", "../vendor/deps.txt", []string{".git"}, func(t *testing.T, root string) {
			mustWriteFile(t, filepath.Join(root, "vendor", "deps.txt"), "requests==2.32.3\n")
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, _ := scanRootFixture(t)
			tc.setup(t, root)
			mustWriteFile(t, filepath.Join(root, "app", "requirements.txt"), "-r "+tc.include+"\n")

			assertOnlyDependency(t, sourceForPath(t, scanSkipping(t, root, tc.skipped...), "app/requirements.txt"), "requests")
		})
	}
}

func TestScanKeepsExistingReasonsWithSkippedFolders(t *testing.T) {
	root, outside := scanRootFixture(t)
	mustWriteFile(t, filepath.Join(outside, "vendor", "deps.txt"), outsideMarker+"==1.0\n")
	mustWriteFile(t, filepath.Join(root, "app", "requirements.txt"),
		"-r ../vendor/missing.txt\n-r ../../outside/vendor/deps.txt\n")

	source := sourceForPath(t, scanSkipping(t, root, "vendor"), "app/requirements.txt")

	assertDiagnostic(t, source, "included-requirement-unreadable", `"../vendor/missing.txt": no such file or directory`)
	assertDiagnostic(t, source, "included-requirement-unreadable", `"../../outside/vendor/deps.txt": file is outside the scan root or does not exist`)
}

func TestScanRefusesSetuptoolsFilesInSkippedFolders(t *testing.T) {
	for _, file := range []string{"../vendor/deps.txt", "link.txt", "folder/deps.txt"} {
		t.Run(file, func(t *testing.T) {
			root, _ := scanRootFixture(t)
			mustWriteFile(t, filepath.Join(root, "vendor", "deps.txt"), "requests==2.32.3\n")
			mustSymlink(t, "../vendor/deps.txt", filepath.Join(root, "app", "link.txt"))
			mustSymlink(t, "../vendor", filepath.Join(root, "app", "folder"))
			mustWriteFile(t, filepath.Join(root, "app", "pyproject.toml"),
				"[project]\nname = 'a'\ndynamic = ['dependencies']\n[tool.setuptools.dynamic]\ndependencies = {file = '"+file+"'}\n")

			source := sourceForPath(t, scanSkipping(t, root, "vendor"), "app/pyproject.toml")

			if len(source.Dependencies) != 0 {
				t.Errorf("expected no dependencies, got %#v", source.Dependencies)
			}
			assertDiagnostic(t, source, "python-pyproject-incomplete", skippedReason)
		})
	}
}

func TestScanRefusesGradleCatalogInSkippedFolder(t *testing.T) {
	root, _ := scanRootFixture(t)
	mustWriteFile(t, filepath.Join(root, "vendor", "libs.versions.toml"), "[libraries]\ncore = 'com.example:core:1.0'\n")
	mustSymlink(t, "../vendor/libs.versions.toml", filepath.Join(root, "gradle", "libs.versions.toml"))
	mustWriteFile(t, filepath.Join(root, "build.gradle"), "dependencies { implementation(libs.core) }\n")

	source := sourceForPath(t, scanSkipping(t, root, "vendor"), "build.gradle")

	if len(source.Dependencies) != 0 {
		t.Errorf("expected no dependencies, got %#v", source.Dependencies)
	}
	assertDiagnostic(t, source, "dependency-extraction-incomplete", skippedReason)
}

func TestScanRefusesHelmRequirementsInSkippedFolder(t *testing.T) {
	root, _ := scanRootFixture(t)
	mustWriteFile(t, filepath.Join(root, "vendor", "r.yaml"), "dependencies:\n  - {name: redis, version: '1.0.0', repository: 'https://example.com'}\n")
	mustSymlink(t, "../vendor/r.yaml", filepath.Join(root, "chart", "requirements.yaml"))
	mustWriteFile(t, filepath.Join(root, "chart", "Chart.yaml"), "apiVersion: v1\nname: demo\nversion: 1.0.0\n")

	source := sourceForPath(t, scanSkipping(t, root, "vendor"), "chart/Chart.yaml")

	assertDiagnostic(t, source, "source-analysis-failed", skippedReason)
}

func TestScanIgnoresSkaffoldModulesInSkippedFolders(t *testing.T) {
	for _, module := range []string{"../vendor/skaffold.yaml", "link.yaml", "folder"} {
		t.Run(module, func(t *testing.T) {
			root, _ := scanRootFixture(t)
			mustWriteFile(t, filepath.Join(root, "vendor", "skaffold.yaml"), "apiVersion: skaffold/v4\nkind: Config\nbuild: {artifacts: [{image: base}]}\n")
			mustSymlink(t, "../vendor/skaffold.yaml", filepath.Join(root, "app", "link.yaml"))
			mustSymlink(t, "../vendor", filepath.Join(root, "app", "folder"))
			mustWriteFile(t, filepath.Join(root, "app", "skaffold.yaml"),
				"apiVersion: skaffold/v4\nkind: Config\nrequires:\n  - path: "+module+"\nbuild: {artifacts: [{image: app, requires: [{image: base}]}]}\n")

			source := sourceForPath(t, scanSkipping(t, root, "vendor"), "app/skaffold.yaml")

			if len(source.Dependencies) != 0 {
				t.Errorf("expected the module to be ignored, got %#v", source)
			}
		})
	}
}

func TestScanReadsCodeownersInSkippedFolder(t *testing.T) {
	for _, folder := range []string{"docs", ".github"} {
		t.Run(folder, func(t *testing.T) {
			root, _ := scanRootFixture(t)
			mustWriteFile(t, filepath.Join(root, folder, "CODEOWNERS"), "* @owner\n")
			mustWriteFile(t, filepath.Join(root, "requirements.txt"), "requests==2.32.3\n")

			result := scanSkipping(t, root, folder)

			runs := filterCheckRuns(result.CheckRuns, "dependency-source-codeowners-missing")
			if len(runs) != 1 || runs[0].Status != CheckCompleted || len(result.Findings) != 0 {
				t.Errorf("expected a completed check with no finding, got %#v %#v", runs, result.Findings)
			}
		})
	}
}
