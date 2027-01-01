package analyze

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

const generationBundle = `resources:
  jobs:
    j:
      tasks:
        - task_key: t
          libraries:
            - pypi: {package: "example==1.0"}
            - maven: {coordinates: "org.example:app:1.0"}
`

// generatedFiles maps each format to the path of its generated file, relative
// to the folder of a source named databricks.yml.
var generatedFiles = map[GenerationFormat]string{
	GenerationPythonRequirements: "databricks.yml-base-j-t.generated-requirements.txt",
	GenerationMavenPOM:           "databricks.yml-base-j-t.generated-maven/pom.xml",
}

const escapeError = "path escapes from parent"

func scanAndGenerate(t *testing.T, root string, format GenerationFormat, overwrite bool) (ScanResult, error) {
	t.Helper()
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	err = Generate(&result, format, overwrite)
	return result, err
}

func skipWithoutBackslashNames(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("a backslash separates directories on Windows")
	}
}

func assertEscapeRefused(t *testing.T, err error) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), escapeError) {
		t.Errorf("expected an error with %q, got %v", escapeError, err)
	}
}

func assertEmptyDir(t *testing.T, dir string) {
	t.Helper()
	if names := dirNames(t, dir); len(names) != 0 {
		t.Errorf("expected %s to be empty, got %v", dir, names)
	}
}

func dirNames(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

func TestGenerateRefusesLinkOutsideRoot(t *testing.T) {
	skipWithoutBackslashNames(t)
	for format := range generatedFiles {
		for _, overwrite := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/overwrite=%t", format, overwrite), func(t *testing.T) {
				root, outside := scanRootFixture(t)
				mustSymlink(t, "../outside", filepath.Join(root, "dirout"))
				mustWriteFile(t, filepath.Join(root, `dirout\databricks.yml`), generationBundle)
				mustWriteFile(t, filepath.Join(root, "setup.cfg"), "[options]\ninstall_requires = requests\n")

				result, err := scanAndGenerate(t, root, format, overwrite)

				assertEscapeRefused(t, err)
				assertEmptyDir(t, outside)
				want := []string{}
				if format == GenerationPythonRequirements {
					want = []string{"setup.cfg-options.install_requires.generated-requirements.txt"}
				}
				if result.Generation == nil || !slices.Equal(result.Generation.Paths, want) {
					t.Errorf("expected generated paths %v, got %#v", want, result.Generation)
				}
			})
		}
	}
}

func TestGenerateKeepsExistingFileOutsideRoot(t *testing.T) {
	skipWithoutBackslashNames(t)
	for format, file := range generatedFiles {
		for _, overwrite := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/overwrite=%t", format, overwrite), func(t *testing.T) {
				root, outside := scanRootFixture(t)
				existing := filepath.Join(outside, filepath.FromSlash(file))
				mustWriteFile(t, existing, "keep")
				mustSymlink(t, "../outside", filepath.Join(root, "dirout"))
				mustWriteFile(t, filepath.Join(root, `dirout\databricks.yml`), generationBundle)

				_, err := scanAndGenerate(t, root, format, overwrite)

				assertEscapeRefused(t, err)
				if err != nil && strings.Contains(err.Error(), "already exists") {
					t.Errorf("error tells that the outside file exists: %v", err)
				}
				content, err := os.ReadFile(existing)
				if err != nil {
					t.Fatal(err)
				}
				if string(content) != "keep" {
					t.Errorf("outside file changed: %q", content)
				}
			})
		}
	}
}

func TestGenerateRefusesPathsThatLeaveRoot(t *testing.T) {
	skipWithoutBackslashNames(t)
	for format := range generatedFiles {
		for _, name := range []string{`..\databricks.yml`, `\databricks.yml`} {
			t.Run(fmt.Sprintf("%s/%s", format, name), func(t *testing.T) {
				root, _ := scanRootFixture(t)
				mustWriteFile(t, filepath.Join(root, name), generationBundle)

				result, err := scanAndGenerate(t, root, format, false)

				assertEscapeRefused(t, err)
				if result.Generation == nil || len(result.Generation.Paths) != 0 {
					t.Errorf("expected no generated paths, got %#v", result.Generation)
				}
				if names := dirNames(t, filepath.Dir(root)); !slices.Equal(names, []string{"outside", "root"}) {
					t.Errorf("expected only outside and root beside the scan root, got %v", names)
				}
			})
		}
	}
}

func TestGenerateThroughLinkedRoot(t *testing.T) {
	for format, file := range generatedFiles {
		t.Run(string(format), func(t *testing.T) {
			root, _ := scanRootFixture(t)
			mustWriteFile(t, filepath.Join(root, "databricks.yml"), generationBundle)
			link := filepath.Join(filepath.Dir(root), "link")
			mustSymlink(t, root, link)

			for _, overwrite := range []bool{false, true} {
				if _, err := scanAndGenerate(t, link, format, overwrite); err != nil {
					t.Fatalf("overwrite=%t: %v", overwrite, err)
				}
			}

			if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(file))); err != nil {
				t.Error(err)
			}
		})
	}
}

func TestGenerateFollowsRelativeLinkInsideRoot(t *testing.T) {
	skipWithoutBackslashNames(t)
	for format, file := range generatedFiles {
		t.Run(string(format), func(t *testing.T) {
			root, _ := scanRootFixture(t)
			if err := os.Mkdir(filepath.Join(root, "sub"), 0o755); err != nil {
				t.Fatal(err)
			}
			mustSymlink(t, "sub", filepath.Join(root, "dirout"))
			mustWriteFile(t, filepath.Join(root, `dirout\databricks.yml`), generationBundle)

			if _, err := scanAndGenerate(t, root, format, false); err != nil {
				t.Fatal(err)
			}

			if _, err := os.Stat(filepath.Join(root, "sub", filepath.FromSlash(file))); err != nil {
				t.Error(err)
			}
		})
	}
}

func TestGenerateOverwriteReplacesFileCleanly(t *testing.T) {
	for format, file := range generatedFiles {
		t.Run(string(format), func(t *testing.T) {
			root, _ := scanRootFixture(t)
			mustWriteFile(t, filepath.Join(root, "databricks.yml"), generationBundle)
			generated := filepath.Join(root, filepath.FromSlash(file))
			mustWriteFile(t, generated, "old")
			if err := os.Chmod(generated, 0o600); err != nil {
				t.Fatal(err)
			}

			if _, err := scanAndGenerate(t, root, format, true); err != nil {
				t.Fatal(err)
			}

			content, err := os.ReadFile(generated)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(content), "example") || strings.Contains(string(content), "old") {
				t.Errorf("expected new content, got %q", content)
			}
			info, err := os.Stat(generated)
			if err != nil {
				t.Fatal(err)
			}
			if runtime.GOOS != "windows" && info.Mode().Perm() != 0o644 {
				t.Errorf("expected mode 0644, got %o", info.Mode().Perm())
			}
			for _, name := range dirNames(t, filepath.Dir(generated)) {
				if strings.HasPrefix(name, ".deplens-generated-") {
					t.Errorf("temporary file left behind: %s", name)
				}
			}
		})
	}
}

func TestWriteGeneratedFileRefusesLinkOutsideRoot(t *testing.T) {
	for format, file := range generatedFiles {
		for _, overwrite := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/overwrite=%t", format, overwrite), func(t *testing.T) {
				dir, outside := scanRootFixture(t)
				root, err := os.OpenRoot(dir)
				if err != nil {
					t.Fatal(err)
				}
				defer root.Close()
				mustSymlink(t, "../outside", filepath.Join(dir, "dirout"))
				plan := generationPlan{
					destination: filepath.Join("dirout", filepath.FromSlash(file)),
					relative:    "dirout/" + file,
					content:     []byte("x"),
				}
				if format == GenerationMavenPOM {
					plan.directory = path.Dir(plan.relative)
				}

				err = writeGeneratedFile(root, plan, overwrite)

				assertEscapeRefused(t, err)
				assertEmptyDir(t, outside)
			})
		}
	}
}
