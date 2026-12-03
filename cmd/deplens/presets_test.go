package main

import (
	"bytes"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/ferretsecurity/deplens/internal/analyze"
)

func TestRunPresetsRepresentativeSources(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "package.json"), `{"dependencies":{"a":"1"}}`)
	writeFile(t, filepath.Join(dir, "pyproject.toml"), "[project]\nname='app'\ndependencies=['a']\n")
	writeFile(t, filepath.Join(dir, "index.html"), `<script src="https://example.com/a.js"></script>`)
	for _, name := range []string{"snyk", "socket"} {
		result := runComposedJSON(t, "--exclude-preset", name, dir)
		var ids []string
		for _, source := range result.Sources {
			ids = append(ids, string(source.Detector))
		}
		slices.Sort(ids)
		expected := []string{"html-external-scripts"}
		if name == "snyk" {
			expected = append(expected, "python-pyproject")
		}
		if !slices.Equal(ids, expected) {
			t.Fatalf("%s: %v", name, ids)
		}
		assertDisabledCheck(t, result, "javascript-npm-lockfile-missing", "js")
	}
}

func TestRunNativePresetsRepresentativeSources(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"package.json":          `{"dependencies":{"a":"1"}}`,
		"package-lock.json":     `{"lockfileVersion":3,"packages":{"node_modules/a":{"version":"1.0.0"}}}`,
		"go.mod":                "module example.com/app\n\ngo 1.22\n\nrequire example.com/dep v1.0.0\n",
		"pyproject.toml":        "[project]\nname='app'\ndependencies=['a']\n",
		"setup.py":              "from setuptools import setup\nsetup(install_requires=['a==1.0.0'])\n",
		"requirements-dev.in":   "requests==2.32.3\n",
		"requirements/team.txt": "requests==2.32.3\n",
		"constraints.txt":       "requests==2.32.3\n",
		"environment.yaml":      "dependencies:\n  - numpy=1.26.4\n",
		".terraform.lock.hcl":   "provider \"registry.terraform.io/hashicorp/aws\" {\n version = \"5.0.0\"\n}\n",
		"action.yaml":           "runs:\n  using: composite\n  steps:\n    - uses: actions/checkout@v4\n",
		"index.html":            `<script src="https://example.com/a.js"></script>`,
	}
	for path, content := range files {
		writeFile(t, filepath.Join(dir, path), content)
	}
	baseline := runComposedJSON(t, dir)
	if len(baseline.Sources) != len(files) {
		t.Fatalf("fixture sources: %+v", baseline.Sources)
	}
	for _, tc := range []struct {
		name string
		want []string
	}{
		{"syft", []string{"github-actions-action", "html-external-scripts", "js", "python-conda-environment", "python-constraints", "python-pyproject", "python-requirements", "python-requirements-dir"}},
		{"trivy", []string{"github-actions-action", "html-external-scripts", "js", "python-pyproject", "python-setup-py", "terraform-lock"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result := runComposedJSON(t, "--exclude-preset", tc.name, dir)
			var ids []string
			for _, source := range result.Sources {
				ids = append(ids, string(source.Detector))
			}
			slices.Sort(ids)
			if !slices.Equal(ids, tc.want) {
				t.Fatalf("detectors: %v, want %v", ids, tc.want)
			}
			assertDisabledCheck(t, result, "go-sum-missing", "go-mod")
		})
	}
}

func TestRunPresetsCompleteComposition(t *testing.T) {
	dir := t.TempDir()
	project := filepath.Join(dir, "project")
	for _, file := range []string{"a.input", "b.input", "covered.input", "removed.input"} {
		writeFile(t, filepath.Join(project, file), "data")
	}
	base := filepath.Join(dir, "base.yaml")
	first := filepath.Join(dir, "first.yaml")
	second := filepath.Join(dir, "second.yaml")
	writeFile(t, base, "rules:\n"+extensionDetector("go-mod", "^covered\\.input$")+extensionDetector("first", "^a\\.input$")+"checks:\n"+extensionCheck("z-affected")+extensionCheck("disabled"))
	writeFile(t, first, "rules:\n"+extensionDetector("second", "^b\\.input$")+extensionDetector("removed", "^removed\\.input$")+"checks:\n"+extensionCheck("a-affected"))
	writeFile(t, second, "rules:\n"+extensionDetector("later", "^[ab]\\.input$")+"checks:\n  - id: ownership\n    summary: Ownership\n    severity: medium\n    evaluator: {type: dependency-source-codeowners}\n    remediation: Add owners.\n")
	flags := []string{"--rules", base, "--extend-rules", first, "--extend-rules", second}
	exclusions := []string{"--exclude-preset", "snyk", "--exclude-preset", "socket", "--exclude-preset", "syft", "--exclude-preset", "trivy", "--exclude-preset", "syft", "--exclude-preset", "snyk", "--disable-rule", "go-mod", "--disable-rule", "removed", "--disable-rule", "removed", "--disable-check", "disabled", "--disable-check", "disabled"}
	var previous analyze.ScanResult
	for i, args := range [][]string{append(slices.Clone(flags), exclusions...), append(slices.Clone(exclusions), flags...)} {
		args = append(args, project)
		result := runComposedJSON(t, args...)
		if len(result.Sources) != 2 || result.Sources[0].Detector != "first" || result.Sources[1].Detector != "second" {
			t.Fatalf("sources: %+v", result.Sources)
		}
		assertDisabledCheck(t, result, "a-affected", "go-mod")
		assertDisabledCheck(t, result, "z-affected", "go-mod")
		if !slices.IsSortedFunc(result.CheckRuns, func(a, b analyze.CheckRun) int { return strings.Compare(string(a.CheckID), string(b.CheckID)) }) {
			t.Fatalf("unstable check ordering: %+v", result.CheckRuns)
		}
		for _, r := range result.CheckRuns {
			if r.CheckID == "disabled" {
				t.Fatal(r)
			}
		}
		if len(result.Findings) != 2 {
			t.Fatalf("unrelated ownership findings: %+v", result.Findings)
		}
		for _, f := range result.Findings {
			if f.CheckID != "ownership" {
				t.Fatal(f)
			}
		}
		if i > 0 && !reflect.DeepEqual(previous, result) {
			t.Fatal("flag order changed output")
		}
		previous = result
		var out, stderr bytes.Buffer
		if code := run(args, &out, &stderr); code != 0 {
			t.Fatalf("%d: %s", code, &stderr)
		}
		for _, text := range []string{"a.input", "b.input", "[skipped] a-affected", "[skipped] z-affected", "ownership", "prerequisite detectors disabled: go-mod"} {
			if !strings.Contains(out.String(), text) {
				t.Fatalf("missing %s in %s", text, &out)
			}
		}
		for _, text := range []string{"covered.input", "removed.input", "[skipped] disabled"} {
			if strings.Contains(out.String(), text) {
				t.Fatalf("unexpected %s in %s", text, &out)
			}
		}
	}
}

func TestRunPresetValidationAndHelp(t *testing.T) {
	for _, name := range []string{"Snyk", "Syft", "Trivy", "socket,snyk", "syft,trivy", "*", "", "unknown"} {
		var out, stderr bytes.Buffer
		if code := run([]string{"--exclude-preset", name, "/missing/scan/path"}, &out, &stderr); code == 0 || !strings.Contains(stderr.String(), "unknown coverage preset") || out.Len() != 0 {
			t.Fatalf("%q: %d %s", name, code, &stderr)
		}
	}
	var out, stderr bytes.Buffer
	if code := run([]string{"--help"}, &out, &stderr); code != 0 {
		t.Fatal(code)
	}
	for _, flag := range []string{"extend-rules", "disable-rule", "exclude-preset", "disable-check", "snyk", "socket", "syft", "trivy"} {
		if !strings.Contains(out.String(), flag) {
			t.Fatalf("missing %s", flag)
		}
	}
}
