package analyze

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestPythonPyprojectAnalyzeDynamicFiles(t *testing.T) {
	for _, test := range []struct {
		name       string
		file       string
		content    string
		want       []string
		presence   DependencyPresence
		extraction ExtractionState
	}{
		{"local", "runtime.deps", "requests>=2\n", []string{"requests>=2"}, PresencePresent, ExtractionComplete},
		{"empty", "runtime.deps", "# no dependencies\n", nil, PresenceAbsent, ExtractionComplete},
		{"missing", "missing.deps", "requests>=2\n", nil, PresenceUnknown, ExtractionFailed},
		{"outside manifest directory", "../outside.deps", "requests>=2\n", nil, PresenceUnknown, ExtractionFailed},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			manifest := filepath.Join(root, "app", "pyproject.toml")
			mustWriteFile(t, filepath.Join(root, "app", "runtime.deps"), test.content)
			mustWriteFile(t, filepath.Join(root, "outside.deps"), "outside-secret-package>=1\n")
			parser, err := newPythonPyprojectParser(pythonPyprojectParserConfig{})
			if err != nil {
				t.Fatal(err)
			}
			result, err := parser.Analyze(manifest, []byte("[project]\ndynamic = ['dependencies']\n[tool.setuptools.dynamic]\ndependencies = {file = '"+test.file+"'}\n"))
			if err != nil {
				t.Fatal(err)
			}
			if !result.Recognized || result.Analysis != (SourceAnalysis{Presence: test.presence, Extraction: test.extraction}) {
				t.Fatalf("unexpected analysis: %+v", result)
			}
			if got := dependencyNames(result.Dependencies); !slices.Equal(got, test.want) {
				t.Fatalf("dependencies = %v, want %v", got, test.want)
			}
			if err := validateSourceAnalyzerResult(result); err != nil {
				t.Fatalf("invalid result: %v", err)
			}
		})
	}
}

func TestPythonPyprojectIgnoresUnrelatedDynamicMetadata(t *testing.T) {
	parser, err := newPythonPyprojectParser(pythonPyprojectParserConfig{})
	if err != nil {
		t.Fatal(err)
	}
	result, err := parser.Analyze("pyproject.toml", []byte("[project]\nname = 'example'\ndynamic = ['version']\n"))
	if err != nil {
		t.Fatal(err)
	}
	if result.Recognized {
		t.Fatalf("unrelated metadata became a dependency declaration: %+v", result)
	}
}

func TestPythonPyprojectIgnoresPoetrySectionsWithoutDeclarations(t *testing.T) {
	parser, err := newPythonPyprojectParser(pythonPyprojectParserConfig{})
	if err != nil {
		t.Fatal(err)
	}
	for _, manifest := range []string{
		"[tool.poetry.dev-dependencies]\n",
		"[tool.poetry.dev-dependencies]\npython = '^3.10'\n",
		"[tool.poetry]\ndev-dependencies = 'pytest==8'\n",
	} {
		result, err := parser.Analyze("pyproject.toml", []byte(manifest))
		if err != nil {
			t.Fatal(err)
		}
		if result.Recognized {
			t.Errorf("recognized a dependency source for %q: %+v", manifest, result)
		}
	}
}

func TestPythonPyprojectPreservesModernStringDependencies(t *testing.T) {
	parser, err := newPythonPyprojectParser(pythonPyprojectParserConfig{})
	if err != nil {
		t.Fatal(err)
	}
	manifest := []byte(`[tool.poetry]
dependencies = 'requests==2'
dev-dependencies = 'pytest==8'
[tool.poetry.group.dev]
dependencies = 'ruff==1'
`)
	result, err := parser.Analyze("pyproject.toml", manifest)
	if err != nil {
		t.Fatal(err)
	}
	want := []DependencyReference{
		{Raw: "requests==2", Name: "requests", VersionConstraint: "==2", SourceGroup: poetryMainGroup},
		{Raw: "ruff==1", Name: "ruff", VersionConstraint: "==1", SourceGroup: "tool.poetry.group.dev.dependencies"},
	}
	if !equalDependencies(result.Dependencies, want) {
		t.Fatalf("dependencies = %+v, want %+v", result.Dependencies, want)
	}
}

func TestPythonPyprojectMalformedDynamic(t *testing.T) {
	for _, declaration := range []string{
		"[project]\ndynamic = 'dependencies'\n",
		"[project]\ndynamic = [42]\n",
		"[project]\ndynamic = ['dependencies']\ndependencies = ['requests>=2']\n[tool.setuptools.dynamic]\ndependencies = {file = 'runtime.deps'}\n",
	} {
		t.Run(declaration, func(t *testing.T) {
			root := t.TempDir()
			mustWriteFile(t, filepath.Join(root, "runtime.deps"), "pytest>=8\n")
			parser, err := newPythonPyprojectParser(pythonPyprojectParserConfig{})
			if err != nil {
				t.Fatal(err)
			}
			result, err := parser.Analyze(filepath.Join(root, "pyproject.toml"), []byte("[build-system]\nrequires = ['setuptools>=68']\n"+declaration))
			if err != nil {
				t.Fatal(err)
			}
			if !result.Recognized || result.Analysis.Extraction != ExtractionPartial || len(result.Diagnostics) == 0 || result.Dependencies[0].Raw != "setuptools>=68" {
				t.Fatalf("malformed dynamic declaration reported complete or lost static references: %+v", result)
			}
		})
	}
}

func TestPyprojectRuntimeWithDependencies(t *testing.T) {
	p, err := newPythonPyprojectParser(pythonPyprojectParserConfig{})
	if err != nil {
		t.Fatal(err)
	}
	got, err := p.Analyze("pyproject.toml", []byte(`[project]
requires-python = ">=3.10,<3.14"
dependencies = ["requests"]
dynamic = ["optional-dependencies"]
`))
	if err != nil || got.Analysis.Extraction != ExtractionPartial || len(got.Dependencies) != 2 {
		t.Fatalf("%+v %v", got, err)
	}
	d := dependencyByName(t, got.Dependencies, "python")
	if d.Scope != ScopeRuntime || d.SourceGroup != "project.requires-python" || d.Version != "" || d.VersionConstraint != ">=3.10,<3.14" {
		t.Fatalf("%+v", d)
	}
	for _, value := range []string{"true", `"{{version}}"`, `"python==3"`} {
		got, err = p.Analyze("pyproject.toml", []byte("[project]\nrequires-python="+value))
		if err != nil || len(got.Dependencies) > 0 || len(got.Diagnostics) == 0 {
			t.Fatalf("%+v %v", got, err)
		}
	}
}

func TestPoetryInterpreterRequirements(t *testing.T) {
	p, err := newPythonPyprojectParser(pythonPyprojectParserConfig{})
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{"*", "^3.10,<3.13", ">=3.9,<3.9.7 || >3.9.7,<3.14"} {
		got, err := p.Analyze("pyproject.toml", []byte("project.requires-python = '>=3.8'\ntool.poetry.dependencies.python = '"+value+"'"))
		if err != nil || len(got.Dependencies) != 2 {
			t.Fatal(value, got, err)
		}
		if got.Dependencies[0].SourceGroup != "project.requires-python" || got.Dependencies[1].Raw != value || got.Dependencies[1].VersionConstraint != value {
			t.Fatal(got)
		}
	}
	for _, value := range []string{"true", "'{{version}}'", "'3.10 ||'", "{version='3.9'}"} {
		got, err := p.Analyze("pyproject.toml", []byte("[tool.poetry.dependencies]\nrequests='^2'\npython="+value))
		if err != nil || got.Analysis.Extraction != ExtractionPartial || len(got.Dependencies) != 1 || got.Dependencies[0].Name != "requests" || len(got.Diagnostics) == 0 {
			t.Fatal(value, got, err)
		}
	}
}

func TestPyprojectRequiresPythonVersionSpecifiers(t *testing.T) {
	parser, err := newPythonPyprojectParser(pythonPyprojectParserConfig{})
	if err != nil {
		t.Fatal(err)
	}
	for _, constraint := range []string{
		">=3.10,<3.14", "~=3.10", "~=3.10.0rc1", ">=3.14.0.dev1",
		"==3.10.*", "!=3.11.*", "==1!3.10.*", "~=1!3.10",
		"==3.10+vendor.1", "!=3.10+vendor.1", "===legacy",
		" >= 3.10 , < 4 ",
	} {
		t.Run(constraint, func(t *testing.T) {
			result, err := parser.Analyze("pyproject.toml", []byte("[project]\nrequires-python = '"+constraint+"'\n"))
			if err != nil {
				t.Fatal(err)
			}
			if result.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete}) || len(result.Dependencies) != 1 || len(result.Diagnostics) != 0 {
				t.Fatalf("valid specifier rejected: %+v", result)
			}
			dependency := result.Dependencies[0]
			if dependency.Name != "python" || dependency.Scope != ScopeRuntime || dependency.SourceGroup != "project.requires-python" || dependency.VersionConstraint != strings.TrimSpace(constraint) {
				t.Fatalf("unexpected interpreter requirement: %+v", dependency)
			}
		})
	}
	for _, constraint := range []string{
		">=banana", "~=3", ">=3.10.*", "~=3.10.*", "==3.10rc1.*",
		"!=3.10.dev1.*", ">=3.10+vendor.1", "~=3.10+vendor.1",
		"~=3rc1.post1", ">=3.10,banana", ">=3.10; python_version < 4", "",
	} {
		for _, hasDependency := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/with_dependency=%t", constraint, hasDependency), func(t *testing.T) {
				manifest := "[project]\nrequires-python = '" + constraint + "'\n"
				want := SourceAnalysis{Presence: PresenceUnknown, Extraction: ExtractionFailed}
				if hasDependency {
					manifest += "dependencies = ['requests']\n"
					want = SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionPartial}
				}
				result, err := parser.Analyze("pyproject.toml", []byte(manifest))
				if err != nil {
					t.Fatal(err)
				}
				if result.Analysis != want || len(result.Diagnostics) == 0 {
					t.Fatalf("invalid specifier reported complete: %+v", result)
				}
				for _, dependency := range result.Dependencies {
					if dependency.Name != "requests" {
						t.Fatalf("invalid interpreter requirement extracted: %+v", dependency)
					}
				}
				if hasDependency && len(result.Dependencies) != 1 {
					t.Fatalf("valid dependency lost: %+v", result)
				}
			})
		}
	}
}

func TestPyprojectDevelopmentRequirements(t *testing.T) {
	parser, err := newPythonPyprojectParser(pythonPyprojectParserConfig{})
	if err != nil {
		t.Fatal(err)
	}
	result, err := parser.Analyze("pyproject.toml", []byte(`
[tool.uv]
dev-dependencies = ["pytest>=8", 1, "{env:UNKNOWN}"]
[tool.hatch.envs.test]
dependencies = "bad"
scripts = ["ignore"]
[tool.other]
dependencies = ["unrelated"]
`))
	if err != nil {
		t.Fatal(err)
	}
	if result.Analysis.Extraction != ExtractionPartial || !slices.Equal(dependencyNames(result.Dependencies), []string{"pytest>=8"}) {
		t.Fatalf("unexpected result: %+v", result)
	}
}

func TestPyprojectDependencyGroupIncludes(t *testing.T) {
	parser, err := newPythonPyprojectParser(pythonPyprojectParserConfig{})
	if err != nil {
		t.Fatal(err)
	}
	result, err := parser.Analyze("pyproject.toml", []byte(`[dependency-groups]
Coverage_Tools = ["coverage[toml]"]
test = ["pytest>7", {include-group = "coverage-tools"}, "pytest<9"]
all = [{include-group = "TEST"}, {include-group = "test"}]
`))
	if err != nil {
		t.Fatal(err)
	}
	if result.Analysis.Extraction != ExtractionComplete || len(result.Dependencies) != 10 {
		t.Fatalf("unexpected result: %+v", result)
	}
	var got []string
	for _, d := range result.Dependencies {
		got = append(got, d.SourceGroup+":"+d.Raw+":"+d.Attributes["included_from"])
	}
	want := []string{
		"dependency-groups.Coverage_Tools:coverage[toml]:",
		"dependency-groups.all:pytest>7:test", "dependency-groups.all:coverage[toml]:Coverage_Tools", "dependency-groups.all:pytest<9:test",
		"dependency-groups.all:pytest>7:test", "dependency-groups.all:coverage[toml]:Coverage_Tools", "dependency-groups.all:pytest<9:test",
		"dependency-groups.test:pytest>7:", "dependency-groups.test:coverage[toml]:Coverage_Tools", "dependency-groups.test:pytest<9:",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if result.Dependencies[0].Attributes["included_from"] != "" || result.Dependencies[2].Attributes["extras"] != "toml" {
		t.Fatalf("lost original attributes: %+v", result.Dependencies)
	}
}

func TestPyprojectInvalidDependencyGroupIncludes(t *testing.T) {
	parser, err := newPythonPyprojectParser(pythonPyprojectParserConfig{})
	if err != nil {
		t.Fatal(err)
	}
	for _, declaration := range []string{
		`test = ["pytest", {include-group = "missing"}]`,
		`test = ["pytest", {include-group = "test"}]`,
		"test = [\"pytest\", {include-group = \"other\"}]\nother = [{include-group = \"test\"}]",
		`test = ["pytest", {include-group = 1}]`,
		`test = ["pytest", {include-group = "test", extra = true}]`,
		"test = [\"pytest\", {include-group = \"some-group\"}]\nsome_group = [\"a\"]\nsome-group = [\"b\"]",
	} {
		t.Run(declaration, func(t *testing.T) {
			result, err := parser.Analyze("pyproject.toml", []byte("[dependency-groups]\n"+declaration))
			if err != nil {
				t.Fatal(err)
			}
			if result.Analysis.Extraction != ExtractionPartial || len(result.Diagnostics) == 0 {
				t.Fatalf("invalid include reported complete: %+v", result)
			}
			if err := validateSourceAnalyzerResult(result); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestPyprojectDependencyGroupExpansionLimit(t *testing.T) {
	parser, err := newPythonPyprojectParser(pythonPyprojectParserConfig{})
	if err != nil {
		t.Fatal(err)
	}
	for _, leaf := range []string{`["pytest"]`, `[]`, `[{include-group = "missing"}]`} {
		t.Run(leaf, func(t *testing.T) {
			var manifest strings.Builder
			fmt.Fprintf(&manifest, "[dependency-groups]\ng0 = %s\n", leaf)
			for i := 1; i < 16; i++ {
				fmt.Fprintf(&manifest, "g%d = [{include-group = 'g%d'}, {include-group = 'g%d'}]\n", i, i-1, i-1)
			}
			manifest.WriteString("z = ['direct-package']\n")
			result, err := parser.Analyze("pyproject.toml", []byte(manifest.String()))
			if err != nil {
				t.Fatal(err)
			}
			found := false
			for _, d := range result.Diagnostics {
				found = found || strings.Contains(d.Message, "expansion limit")
			}
			if !slices.ContainsFunc(result.Dependencies, func(d DependencyReference) bool { return d.Name == "direct-package" }) {
				t.Fatal("expansion limit dropped a directly declared requirement")
			}
			if !found || len(result.Dependencies) > 10000 {
				t.Fatalf("expansion was not bounded: %d dependencies, %d diagnostics", len(result.Dependencies), len(result.Diagnostics))
			}
			if err := validateSourceAnalyzerResult(result); err != nil {
				t.Fatal(err)
			}
		})
	}
}
