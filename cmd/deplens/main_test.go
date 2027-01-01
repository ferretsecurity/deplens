package main

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestRunDefaultPathWorks(t *testing.T) {
	tmpDir := t.TempDir()
	sourcePath := filepath.Join(tmpDir, "package.json")
	writeFile(t, sourcePath, "{}")

	oldWD := mustGetwd(t)
	t.Cleanup(func() {
		mustChdir(t, oldWD)
	})
	mustChdir(t, tmpDir)

	var stdout bytes.Buffer
	var stderr bytes.Buffer

	exitCode := run(nil, &stdout, &stderr)
	if exitCode != 0 {
		t.Fatalf("expected exit code 0, got %d, stderr=%q", exitCode, stderr.String())
	}
	if !strings.Contains(stdout.String(), "Found 1 dependency source:") {
		t.Fatalf("expected output to include dependency source summary, got %q", stdout.String())
	}
	if strings.Contains(stdout.String(), "package.json [no dependencies]") {
		t.Fatalf("expected confirmed-empty package.json to be hidden by default, got %q", stdout.String())
	}
}

func TestRunExplicitPathWorks(t *testing.T) {
	tmpDir := t.TempDir()
	projectDir := filepath.Join(tmpDir, "project")
	writeFile(t, filepath.Join(projectDir, "requirements.txt"), "requests==2.0.0")

	var stdout bytes.Buffer
	var stderr bytes.Buffer

	exitCode := run([]string{projectDir}, &stdout, &stderr)
	if exitCode != 0 {
		t.Fatalf("expected exit code 0, got %d, stderr=%q", exitCode, stderr.String())
	}
	if !strings.Contains(stdout.String(), "requirements.txt") {
		t.Fatalf("expected output to include requirements.txt, got %q", stdout.String())
	}
}

func TestRunExplicitPathDetectsRequirementsIn(t *testing.T) {
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	exitCode := run([]string{filepath.Join("..", "..", "testdata", "sample-monorepo")}, &stdout, &stderr)
	if exitCode != 0 {
		t.Fatalf("expected exit code 0, got %d, stderr=%q", exitCode, stderr.String())
	}
	if !strings.Contains(stdout.String(), "requirements.qt6_3.in") {
		t.Fatalf("expected output to include requirements.qt6_3.in, got %q", stdout.String())
	}
}

func TestRunHidesSourcesWithoutDependenciesByDefault(t *testing.T) {
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	exitCode := run([]string{filepath.Join("..", "..", "testdata", "python", "setup-cfg-inline-comma-unsupported")}, &stdout, &stderr)
	if exitCode != 0 {
		t.Fatalf("expected exit code 0, got %d, stderr=%q", exitCode, stderr.String())
	}
	if !strings.Contains(stdout.String(), "Found 1 dependency source:") {
		t.Fatalf("expected summary to include dependency source count, got %q", stdout.String())
	}
	if strings.Contains(stdout.String(), "setup.cfg [no dependencies]") {
		t.Fatalf("expected confirmed-empty manifest to be hidden by default, got %q", stdout.String())
	}
}

func TestRunShowWithoutDependenciesIncludesAbsentSources(t *testing.T) {
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	exitCode := run([]string{"--show-without-dependencies", filepath.Join("..", "..", "testdata", "python", "setup-cfg-inline-comma-unsupported")}, &stdout, &stderr)
	if exitCode != 0 {
		t.Fatalf("expected exit code 0, got %d, stderr=%q", exitCode, stderr.String())
	}
	if !strings.Contains(stdout.String(), "setup.cfg [manifest · no dependency references]") {
		t.Fatalf("expected absent source to be shown with --show-without-dependencies, got %q", stdout.String())
	}
}

func TestRunJSONOutput(t *testing.T) {
	tmpDir := t.TempDir()
	writeFile(t, filepath.Join(tmpDir, "pom.xml"), "<project/>")

	var stdout bytes.Buffer
	var stderr bytes.Buffer

	exitCode := run([]string{"--json", tmpDir}, &stdout, &stderr)
	if exitCode != 0 {
		t.Fatalf("expected exit code 0, got %d, stderr=%q", exitCode, stderr.String())
	}

	var payload struct {
		SchemaVersion int    `json:"schema_version"`
		Root          string `json:"root"`
		Sources       []struct {
			Detector string `json:"detector"`
			Path     string `json:"path"`
		} `json:"sources"`
		CheckRuns []struct {
			CheckID string `json:"check_id"`
			Status  string `json:"status"`
		} `json:"check_runs"`
		Findings []struct {
			CheckID   string            `json:"check_id"`
			Locations []map[string]any  `json:"locations"`
			Evidence  map[string]string `json:"evidence"`
		} `json:"findings"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &payload); err != nil {
		t.Fatalf("expected valid JSON output: %v", err)
	}
	if len(payload.Sources) != 1 || payload.Sources[0].Detector != "java" {
		t.Fatalf("unexpected sources payload: %+v", payload.Sources)
	}
	if payload.SchemaVersion != 1 || payload.CheckRuns == nil || payload.Findings == nil {
		t.Fatalf("unexpected result contract: %+v", payload)
	}
	if len(payload.CheckRuns) != 1 || payload.CheckRuns[0].CheckID != "dependency-source-codeowners-missing" || payload.CheckRuns[0].Status != "completed" {
		t.Fatalf("unexpected CODEOWNERS check run: %+v", payload.CheckRuns)
	}
	if len(payload.Findings) != 1 || payload.Findings[0].CheckID != "dependency-source-codeowners-missing" ||
		payload.Findings[0].Evidence["reason"] != "codeowners-file-missing" {
		t.Fatalf("unexpected CODEOWNERS finding: %+v", payload.Findings)
	}
}

func TestRunReportsFindingWithoutFailingScan(t *testing.T) {
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	fixture := filepath.Join("..", "..", "testdata", "findings", "npm-missing")

	exitCode := run([]string{fixture}, &stdout, &stderr)
	if exitCode != 0 {
		t.Fatalf("expected findings to preserve exit code 0, got %d, stderr=%q", exitCode, stderr.String())
	}
	for _, expected := range []string{"Found 2 policy findings:", "dependency-source-codeowners-missing", "javascript-npm-lockfile-missing", "package-lock.json or npm-shrinkwrap.json"} {
		if !strings.Contains(stdout.String(), expected) {
			t.Fatalf("expected output to contain %q, got %q", expected, stdout.String())
		}
	}
}

func TestParseArgsShowWithoutDependenciesFlag(t *testing.T) {
	cfg, _, err := parseArgs([]string{"--show-without-dependencies"})
	if err != nil {
		t.Fatalf("parseArgs returned error: %v", err)
	}
	if !cfg.showWithoutDependencies {
		t.Fatalf("expected showWithoutDependencies to be true")
	}
}

func TestParseArgsRejectsRemovedShowEmptyFlag(t *testing.T) {
	_, _, err := parseArgs([]string{"--show-empty"})
	if err == nil || !strings.Contains(err.Error(), "flag provided but not defined") {
		t.Fatalf("expected removed flag to be rejected, got %v", err)
	}
}

func TestParseArgsDefaults(t *testing.T) {
	cfg, _, err := parseArgs(nil)
	if err != nil {
		t.Fatalf("parseArgs returned error: %v", err)
	}
	if cfg.path != "." {
		t.Fatalf("expected default path '.', got %q", cfg.path)
	}
	if cfg.json {
		t.Fatalf("expected json to default to false")
	}
	if cfg.showWithoutDependencies {
		t.Fatalf("expected showWithoutDependencies to default to false")
	}
	if cfg.rulesPath != "" {
		t.Fatalf("expected rulesPath to default to empty, got %q", cfg.rulesPath)
	}
	if !slices.Equal(cfg.ignoreDirs, defaultIgnoreDirs) {
		t.Fatalf("expected default ignore dirs %+v, got %+v", defaultIgnoreDirs, cfg.ignoreDirs)
	}
}

func TestParseArgsSupportsIgnoreRulesJSONAndPath(t *testing.T) {
	cfg, _, err := parseArgs([]string{"--json", "--rules", "custom-rules.yaml", "--ignore", "dist, build , vendor", "fixtures"})
	if err != nil {
		t.Fatalf("parseArgs returned error: %v", err)
	}
	if !cfg.json {
		t.Fatalf("expected json to be true")
	}
	if cfg.rulesPath != "custom-rules.yaml" {
		t.Fatalf("expected rulesPath to be custom-rules.yaml, got %q", cfg.rulesPath)
	}
	if cfg.path != "fixtures" {
		t.Fatalf("expected path to be fixtures, got %q", cfg.path)
	}
	wantIgnoreDirs := []string{"dist", "build", "vendor"}
	if !slices.Equal(cfg.ignoreDirs, wantIgnoreDirs) {
		t.Fatalf("expected ignore dirs %+v, got %+v", wantIgnoreDirs, cfg.ignoreDirs)
	}
}

func TestParseArgsRejectsTooManyPathArguments(t *testing.T) {
	_, _, err := parseArgs([]string{"first", "second"})
	if err == nil {
		t.Fatalf("expected parseArgs to reject multiple path arguments")
	}
	if err.Error() != "expected at most one path argument" {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestRunHelpPrintsUsageToStdout(t *testing.T) {
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	exitCode := run([]string{"-h"}, &stdout, &stderr)
	if exitCode != 0 {
		t.Fatalf("expected exit code 0, got %d, stderr=%q", exitCode, stderr.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("expected no stderr output, got %q", stderr.String())
	}
	output := stdout.String()
	if !strings.Contains(output, "Usage: deplens [flags] [path]") {
		t.Fatalf("expected usage line in stdout, got %q", output)
	}
	if !strings.Contains(output, "-show-without-dependencies") {
		t.Fatalf("expected help output to list flags, got %q", output)
	}
}

func TestRunVersionPrintsVersionInsteadOfScanning(t *testing.T) {
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	exitCode := run([]string{"--version"}, &stdout, &stderr)
	if exitCode != 0 {
		t.Fatalf("expected exit code 0, got %d, stderr=%q", exitCode, stderr.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("expected no stderr output, got %q", stderr.String())
	}
	// Test binaries carry no release version, so "(devel)" is valid here.
	if !regexp.MustCompile(`^deplens (v\d+\.\d+\.\d+\S*|\(devel\))\n$`).MatchString(stdout.String()) {
		t.Fatalf("expected only the version line in stdout, got %q", stdout.String())
	}
}

func TestRunInvalidFlagPrintsErrorAndUsageToStderr(t *testing.T) {
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	exitCode := run([]string{"--bogus"}, &stdout, &stderr)
	if exitCode == 0 {
		t.Fatalf("expected non-zero exit code")
	}
	if stdout.Len() != 0 {
		t.Fatalf("expected no stdout output, got %q", stdout.String())
	}
	output := stderr.String()
	if !strings.Contains(output, "error: flag provided but not defined: -bogus") {
		t.Fatalf("expected flag error in stderr, got %q", output)
	}
	if !strings.Contains(output, "Usage: deplens [flags] [path]") {
		t.Fatalf("expected usage line in stderr, got %q", output)
	}
}

func TestRunDetectsTerraformGluePythonSource(t *testing.T) {
	tmpDir := t.TempDir()
	writeFile(t, filepath.Join(tmpDir, "job.tf"), `
resource "aws_glue_job" "python_shell_example" {
  default_arguments = {
    "--job-language" = "python"
    "--additional-python-modules" = "scikit-learn==1.4.1.post1,pandas==2.2.1"
  }
}
`)

	var stdout bytes.Buffer
	var stderr bytes.Buffer

	exitCode := run([]string{tmpDir}, &stdout, &stderr)
	if exitCode != 0 {
		t.Fatalf("expected exit code 0, got %d, stderr=%q", exitCode, stderr.String())
	}
	if !strings.Contains(stdout.String(), "Found 2 dependency sources:") ||
		!strings.Contains(stdout.String(), "job.tf [source-code · 2 dependencies]") {
		t.Fatalf("expected output to include terraform glue source, got %q", stdout.String())
	}
}

func TestRunDetectsHTMLExternalScripts(t *testing.T) {
	tmpDir := t.TempDir()
	writeFile(t, filepath.Join(tmpDir, "index.html"), `
<script src="https://cdn.jsdelivr.net/npm/dompurify@3.0.8/dist/purify.min.js"></script>
`)

	var stdout bytes.Buffer
	var stderr bytes.Buffer

	exitCode := run([]string{tmpDir}, &stdout, &stderr)
	if exitCode != 0 {
		t.Fatalf("expected exit code 0, got %d, stderr=%q", exitCode, stderr.String())
	}
	if !strings.Contains(stdout.String(), "index.html [markup · 1 dependency]") ||
		!strings.Contains(stdout.String(), "https://cdn.jsdelivr.net/npm/dompurify@3.0.8/dist/purify.min.js") {
		t.Fatalf("expected output to include html external script dependency, got %q", stdout.String())
	}
}

func TestRunRendersComposerLockSections(t *testing.T) {
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	exitCode := run([]string{filepath.Join("..", "..", "testdata", "php", "composer-lock-packages-dev")}, &stdout, &stderr)
	if exitCode != 0 {
		t.Fatalf("expected exit code 0, got %d, stderr=%q", exitCode, stderr.String())
	}
	output := stdout.String()
	if !strings.Contains(output, "composer.lock [lockfile · 2 dependencies]") {
		t.Fatalf("expected output to include composer.lock summary, got %q", output)
	}
	if !strings.Contains(output, "  packages:\n    - monolog/monolog@3.6.0") {
		t.Fatalf("expected output to include packages section, got %q", output)
	}
	if !strings.Contains(output, "  packages-dev:\n    - phpunit/phpunit@11.5.3") {
		t.Fatalf("expected output to include packages-dev section, got %q", output)
	}
}

func TestRunInvalidPathReturnsNonZero(t *testing.T) {
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	exitCode := run([]string{"/definitely/missing/path"}, &stdout, &stderr)
	if exitCode == 0 {
		t.Fatalf("expected non-zero exit code")
	}
	if stderr.Len() == 0 {
		t.Fatalf("expected error output")
	}
}

func TestRunNonDirectoryPathReturnsNonZero(t *testing.T) {
	tmpDir := t.TempDir()
	filePath := filepath.Join(tmpDir, "package.json")
	writeFile(t, filePath, "{}")

	var stdout bytes.Buffer
	var stderr bytes.Buffer

	exitCode := run([]string{filePath}, &stdout, &stderr)
	if exitCode == 0 {
		t.Fatalf("expected non-zero exit code")
	}
	if !strings.Contains(stderr.String(), "path is not a directory") {
		t.Fatalf("expected non-directory error, got %q", stderr.String())
	}
}

func TestRunIgnoreSkipsConfiguredDirectories(t *testing.T) {
	tmpDir := t.TempDir()
	writeFile(t, filepath.Join(tmpDir, "app", "requirements.txt"), "requests==2.0.0\n")
	writeFile(t, filepath.Join(tmpDir, "build", "requirements.txt"), "urllib3==2.0.0\n")

	var stdout bytes.Buffer
	var stderr bytes.Buffer

	exitCode := run([]string{"--ignore", "build", tmpDir}, &stdout, &stderr)
	if exitCode != 0 {
		t.Fatalf("expected exit code 0, got %d, stderr=%q", exitCode, stderr.String())
	}
	if !strings.Contains(stdout.String(), "app/requirements.txt") {
		t.Fatalf("expected non-ignored manifest to be reported, got %q", stdout.String())
	}
	if strings.Contains(stdout.String(), "build/requirements.txt") {
		t.Fatalf("expected ignored manifest to be skipped, got %q", stdout.String())
	}
}

func TestRunEmptyDirectoryReturnsSuccess(t *testing.T) {
	tmpDir := t.TempDir()

	var stdout bytes.Buffer
	var stderr bytes.Buffer

	exitCode := run([]string{tmpDir}, &stdout, &stderr)
	if exitCode != 0 {
		t.Fatalf("expected exit code 0, got %d, stderr=%q", exitCode, stderr.String())
	}
	if !strings.Contains(stdout.String(), "No dependency sources found.") {
		t.Fatalf("expected empty state output, got %q", stdout.String())
	}
}

func TestRunWithCustomRulesFile(t *testing.T) {
	tmpDir := t.TempDir()
	projectDir := filepath.Join(tmpDir, "project")
	writeFile(t, filepath.Join(projectDir, "deps.gradle"), "")
	rulesPath := filepath.Join(tmpDir, "rules.yaml")
	writeFile(t, rulesPath, "rules:\n  - id: gradle\n    form: build-definition\n    roles: [declaration, constraint]\n    filename-regex: '^deps\\.gradle$'\n")

	var stdout bytes.Buffer
	var stderr bytes.Buffer

	exitCode := run([]string{"--rules", rulesPath, projectDir}, &stdout, &stderr)
	if exitCode != 0 {
		t.Fatalf("expected exit code 0, got %d, stderr=%q", exitCode, stderr.String())
	}
	if !strings.Contains(stdout.String(), "gradle") {
		t.Fatalf("expected output to include gradle, got %q", stdout.String())
	}
}

func TestRunMissingRulesFileReturnsNonZero(t *testing.T) {
	tmpDir := t.TempDir()

	var stdout bytes.Buffer
	var stderr bytes.Buffer

	exitCode := run([]string{"--rules", filepath.Join(tmpDir, "missing.yaml"), tmpDir}, &stdout, &stderr)
	if exitCode == 0 {
		t.Fatalf("expected non-zero exit code")
	}
	if !strings.Contains(stderr.String(), "read rules file") {
		t.Fatalf("expected rules file error, got %q", stderr.String())
	}
}
