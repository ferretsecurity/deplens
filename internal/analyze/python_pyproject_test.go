package analyze

import (
	"path/filepath"
	"slices"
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
