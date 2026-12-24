package analyze

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestScanPyprojectDynamicFiles(t *testing.T) {
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "app", "pyproject.toml"), `
[build-system]
requires = ["setuptools>=68"]
[project]
name = "example"
dynamic = ["dependencies", "optional-dependencies"]
[tool.setuptools.dynamic]
dependencies = {file = ["../runtime.deps", "extra.deps"]}
[tool.setuptools.dynamic.optional-dependencies]
test = {file = "test.deps"}
docs = {file = ["docs.deps"]}
`)
	mustWriteFile(t, filepath.Join(root, "runtime.deps"), "# runtime\nrequests[socks]>=2.31; python_version >= '3.10'\n\n")
	mustWriteFile(t, filepath.Join(root, "app", "extra.deps"), "urllib3>=2 # transport\n")
	mustWriteFile(t, filepath.Join(root, "app", "test.deps"), "pytest>=8\n")
	mustWriteFile(t, filepath.Join(root, "app", "docs.deps"), "mkdocs>=1.6\n")

	source := scanPythonSource(t, root, "python-pyproject")
	assertPythonAnalysis(t, source, PresencePresent, ExtractionComplete)
	if got := dependencyNames(source.Dependencies); !slices.Equal(got, []string{"setuptools>=68", "requests[socks]>=2.31; python_version >= '3.10'", "urllib3>=2", "mkdocs>=1.6", "pytest>=8"}) {
		t.Fatalf("unexpected dependencies: %v", got)
	}
	if source.Dependencies[1].Name != "requests" || source.Dependencies[1].SourceGroup != "project.dependencies" || source.Dependencies[3].SourceGroup != "project.optional-dependencies.docs" || source.Dependencies[4].SourceGroup != "project.optional-dependencies.test" {
		t.Fatalf("lost requirement metadata or source groups: %+v", source.Dependencies)
	}
}

func TestScanPyprojectIncompleteDynamic(t *testing.T) {
	for _, test := range []struct {
		name   string
		config string
		file   string
	}{
		{"unbound", "", "requests>=2\n"},
		{"attribute", `[tool.setuptools.dynamic]
dependencies = {attr = "package.dependencies"}`, "requests>=2\n"},
		{"missing file", `[tool.setuptools.dynamic]
dependencies = {file = "missing.deps"}`, "requests>=2\n"},
		{"invalid file type", `[tool.setuptools.dynamic]
dependencies = {file = 42}`, "requests>=2\n"},
		{"invalid list member", `[tool.setuptools.dynamic]
dependencies = {file = ["runtime.deps", 42]}`, "requests>=2\n"},
		{"empty files", `[tool.setuptools.dynamic]
dependencies = {file = []}`, "requests>=2\n"},
		{"conflicting directives", `[tool.setuptools.dynamic]
dependencies = {file = "runtime.deps", attr = "package.dependencies"}`, "requests>=2\n"},
		{"pip include", `[tool.setuptools.dynamic]
dependencies = {file = "runtime.deps"}`, "requests>=2\n-r outside.deps\n"},
		{"pip index", `[tool.setuptools.dynamic]
dependencies = {file = "runtime.deps"}`, "requests>=2\n--index-url https://example.com\n"},
		{"invalid requirement", `[tool.setuptools.dynamic]
dependencies = {file = "runtime.deps"}`, "requests>=2\nnot a requirement\n"},
		{"invalid marker", `[tool.setuptools.dynamic]
dependencies = {file = "runtime.deps"}`, "requests>=2\npytest; invalid_marker == 'x'\n"},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			mustWriteFile(t, filepath.Join(root, "pyproject.toml"), "[build-system]\nrequires = ['setuptools>=68']\n[project]\ndynamic = ['dependencies']\n"+test.config)
			mustWriteFile(t, filepath.Join(root, "runtime.deps"), test.file)
			source := scanPythonSource(t, root, "python-pyproject")
			assertPythonAnalysis(t, source, PresencePresent, ExtractionPartial)
			if len(source.Diagnostics) == 0 || source.Diagnostics[0].Severity != DiagnosticWarning || !strings.Contains(source.Diagnostics[0].Message, "dependencies") {
				t.Fatalf("missing dynamic diagnostic: %+v", source.Diagnostics)
			}
			if source.Dependencies[0].Raw != "setuptools>=68" {
				t.Fatalf("lost static references: %+v", source.Dependencies)
			}
		})
	}
}

func TestScanPyprojectDynamicOnly(t *testing.T) {
	for _, field := range []string{"dependencies", "optional-dependencies"} {
		t.Run(field, func(t *testing.T) {
			root := t.TempDir()
			mustWriteFile(t, filepath.Join(root, "pyproject.toml"), "[project]\nname = 'example'\ndynamic = ['"+field+"']\n")
			source := scanPythonSource(t, root, "python-pyproject")
			assertPythonAnalysis(t, source, PresenceUnknown, ExtractionFailed)
			if len(source.Diagnostics) == 0 || !strings.Contains(source.Diagnostics[0].Message, field) {
				t.Fatalf("missing unresolved field: %+v", source)
			}
		})
	}
}

func TestScanPyprojectOptionalDynamicPartial(t *testing.T) {
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "pyproject.toml"), `
[project]
dynamic = ["optional-dependencies"]
dependencies = ["requests>=2"]
[tool.setuptools.dynamic.optional-dependencies]
test = {file = "test.deps"}
docs = {attr = "package.docs"}
`)
	mustWriteFile(t, filepath.Join(root, "test.deps"), "pytest>=8\n")
	source := scanPythonSource(t, root, "python-pyproject")
	assertPythonAnalysis(t, source, PresencePresent, ExtractionPartial)
	if got := dependencyNames(source.Dependencies); !slices.Equal(got, []string{"requests>=2", "pytest>=8"}) {
		t.Fatalf("lost usable declarations: %v", got)
	}
	if !strings.Contains(source.Diagnostics[0].Message, "docs") {
		t.Fatalf("missing extra name: %+v", source.Diagnostics)
	}
}

func TestScanPyprojectDynamicFileContainment(t *testing.T) {
	for _, kind := range []string{"traversal", "absolute", "symlink file", "symlink directory", "directory"} {
		t.Run(kind, func(t *testing.T) {
			parent := t.TempDir()
			root := filepath.Join(parent, "scan")
			outside := filepath.Join(parent, "outside.deps")
			mustWriteFile(t, outside, "outside-secret-package>=1\n")
			file := "../outside.deps"
			switch kind {
			case "absolute":
				file = outside
			case "symlink file":
				file = "linked.deps"
				if err := os.MkdirAll(root, 0755); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(outside, filepath.Join(root, file)); err != nil {
					t.Fatal(err)
				}
			case "symlink directory":
				file = "linked/outside.deps"
				if err := os.MkdirAll(root, 0755); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(parent, filepath.Join(root, "linked")); err != nil {
					t.Fatal(err)
				}
			case "directory":
				file = "dir.deps"
				if err := os.MkdirAll(filepath.Join(root, file), 0755); err != nil {
					t.Fatal(err)
				}
			}
			mustWriteFile(t, filepath.Join(root, "pyproject.toml"), "[project]\ndependencies = ['requests>=2']\ndynamic = ['optional-dependencies']\n[tool.setuptools.dynamic.optional-dependencies]\ntest = {file = '"+file+"'}\n")
			source := scanPythonSource(t, root, "python-pyproject")
			assertPythonAnalysis(t, source, PresencePresent, ExtractionPartial)
			if got := dependencyNames(source.Dependencies); !slices.Equal(got, []string{"requests>=2"}) {
				t.Fatalf("read an excluded file: %v", got)
			}
		})
	}
}

func scanPythonSource(t *testing.T, root string, detector DetectorID) DependencySourceResult {
	t.Helper()
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, source := range result.Sources {
		if source.Detector == detector {
			return source
		}
	}
	t.Fatalf("missing detector %q: %+v", detector, result.Sources)
	return DependencySourceResult{}
}

func assertPythonAnalysis(t *testing.T, source DependencySourceResult, presence DependencyPresence, extraction ExtractionState) {
	t.Helper()
	want := SourceAnalysis{Presence: presence, Extraction: extraction}
	if source.Analysis != want {
		t.Fatalf("analysis = %+v, want %+v; source: %+v", source.Analysis, want, source)
	}
}

func TestScanPyprojectDynamicFixture(t *testing.T) {
	source := scanPythonSource(t, filepath.Join("..", "..", "testdata", "python", "pyproject-dynamic-files"), "python-pyproject")
	assertPythonAnalysis(t, source, PresencePresent, ExtractionComplete)
	if got := dependencyNames(source.Dependencies); !slices.Equal(got, []string{"setuptools>=68", "requests>=2.31; python_version >= '3.10'", "pytest>=8"}) {
		t.Fatalf("unexpected dependencies: %v", got)
	}
}

func TestScanPyprojectLegacyPoetryPins(t *testing.T) {
	root := filepath.Join("..", "..", "testdata", "python", "pyproject-poetry-dev")
	source := scanPythonSource(t, root, "python-pyproject")
	assertPythonAnalysis(t, source, PresencePresent, ExtractionComplete)
	if len(source.Dependencies) != 3 {
		t.Fatalf("dependencies = %+v, want three pins", source.Dependencies)
	}
	for i, pin := range []struct{ name, version string }{
		{"flake8", "3.9.2"}, {"pylint", "2.8.2"}, {"types-requests", "2.27.7"},
	} {
		want := DependencyReference{
			PackageType:       "pypi",
			Raw:               pin.name + " = \"==" + pin.version + "\"",
			Name:              pin.name,
			VersionConstraint: "==" + pin.version,
			VERS:              "vers:pypi/" + pin.version,
			SourceGroup:       "tool.poetry.dev-dependencies",
			OriginKind:        OriginRegistry,
			Relationship:      RelationshipDirect,
			Scope:             ScopeDevelopment,
		}
		if got := source.Dependencies[i]; !equalDependencies([]DependencyReference{got}, []DependencyReference{want}) {
			t.Errorf("dependency = %+v, want %+v", got, want)
		}
	}
}

func TestScanPyprojectPoetryDeclarations(t *testing.T) {
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "pyproject.toml"), `
[project]
dependencies = ["torch>=2.1"]
[tool.other.dependencies]
unrelated = "2.11.0"
[tool.poetry.dependencies]
python = ">=3.10,<4.0"
torch = "2.11.0"
"torch = invalid" = "99.0"
transformers = ">=4.40.0"
flash-attn = { version = ">=2.8.3", optional = true }
[tool.poetry.group."docs.extra"]
optional = true
[tool.poetry.group."docs.extra".dependencies]
sphinx = { version = "^7.0", python = ">=3.10", platform = "linux" }
[tool.poetry.group.dev.dependencies]
python = "^3.11"
ruff = { version = ">=0.5,<1", source = "tools", markers = "sys_platform == 'linux'" }
[tool.poetry.dev-dependencies]
python = "^3.9"
archive = { url = "https://example.test/lib.whl", version = "2.0", markers = "os_name == 'posix'" }
checkout = { git = "git@example.test:org/repo.git", tag = "v2" }
"checkout = invalid" = "99.0"
conflict = { path = "../local", git = "https://example.test/lib.git", version = "2.0" }
local = { path = "../my package" }
malformed = { url = "not-a-url", version = "2.0" }
non-string = { path = false, version = "2.0" }
refs = { git = "https://example.test/lib.git", branch = "main", rev = "abc" }
ruff = "==0.4.0"
split = [{ version = "==1", python = "<3.10" }, { version = "==2", python = ">=3.10" }]
`)
	source := scanPythonSource(t, root, "python-pyproject")
	assertPythonAnalysis(t, source, PresencePresent, ExtractionComplete)
	const main = "tool.poetry.dependencies"
	const dev = "tool.poetry.dev-dependencies"
	want := []DependencyReference{
		{Raw: "torch>=2.1", Name: "torch", VersionConstraint: ">=2.1", VERS: "vers:pypi/>=2.1", SourceGroup: "project.dependencies"},
		{Raw: `flash-attn = { optional = true, version = ">=2.8.3" }`, Name: "flash-attn", VersionConstraint: ">=2.8.3", VERS: "vers:pypi/>=2.8.3", SourceGroup: main, Scope: ScopeOptional, OriginKind: OriginRegistry},
		{Raw: `torch = "2.11.0"`, Name: "torch", VersionConstraint: "2.11.0", VERS: "vers:pypi/2.11.0", SourceGroup: main, Scope: ScopeRuntime, OriginKind: OriginRegistry},
		{Raw: `torch = invalid = "99.0"`, SourceGroup: main},
		{Raw: `transformers = ">=4.40.0"`, Name: "transformers", VersionConstraint: ">=4.40.0", VERS: "vers:pypi/>=4.40.0", SourceGroup: main, Scope: ScopeRuntime, OriginKind: OriginRegistry},
		{Raw: `ruff = { markers = "sys_platform == 'linux'", source = "tools", version = ">=0.5,<1" }`, Name: "ruff", VersionConstraint: ">=0.5,<1", VERS: "vers:pypi/>=0.5|<1", SourceGroup: "tool.poetry.group.dev.dependencies", Scope: ScopeDevelopment, OriginKind: OriginRegistry, Attributes: map[string]string{"registry": "tools", "marker": "sys_platform == 'linux'"}},
		{Raw: `sphinx = { platform = "linux", python = ">=3.10", version = "^7.0" }`, Name: "sphinx", VersionConstraint: "^7.0", SourceGroup: "tool.poetry.group.docs.extra.dependencies", Scope: ScopeOptional, OriginKind: OriginRegistry, Attributes: map[string]string{"python": ">=3.10", "platform": "linux"}},
		{Raw: `archive = { markers = "os_name == 'posix'", url = "https://example.test/lib.whl", version = "2.0" }`, Name: "archive", SourceGroup: dev, Scope: ScopeDevelopment, OriginKind: OriginURL, Attributes: map[string]string{"source_url": "https://example.test/lib.whl", "marker": "os_name == 'posix'"}},
		{Raw: `checkout = { git = "git@example.test:org/repo.git", tag = "v2" }`, Name: "checkout", SourceGroup: dev, Scope: ScopeDevelopment, OriginKind: OriginGit, Attributes: map[string]string{"source_url": "git@example.test:org/repo.git", "source_ref": "v2", "source_ref_kind": "tag"}},
		{Raw: `checkout = invalid = "99.0"`, SourceGroup: dev},
		{Raw: `conflict = { git = "https://example.test/lib.git", path = "../local", version = "2.0" }`, SourceGroup: dev},
		{Raw: `local = { path = "../my package" }`, Name: "local", SourceGroup: dev, Scope: ScopeDevelopment, OriginKind: OriginPath, Attributes: map[string]string{"source_path": "../my package"}},
		{Raw: `malformed = { url = "not-a-url", version = "2.0" }`, SourceGroup: dev},
		{Raw: `non-string = { path = false, version = "2.0" }`, SourceGroup: dev},
		{Raw: `refs = { branch = "main", git = "https://example.test/lib.git", rev = "abc" }`, SourceGroup: dev},
		{Raw: `ruff = "==0.4.0"`, Name: "ruff", VersionConstraint: "==0.4.0", VERS: "vers:pypi/0.4.0", SourceGroup: dev, Scope: ScopeDevelopment, OriginKind: OriginRegistry},
		{Raw: `split = [{ python = "<3.10", version = "==1" }, { python = ">=3.10", version = "==2" }]`, SourceGroup: dev},
	}
	for i := range want {
		want[i].PackageType = "pypi"
		if want[i].Scope != "" {
			want[i].Relationship = RelationshipDirect
		}
	}
	want = append(want, DependencyReference{PackageType: "generic", Raw: ">=3.10,<4.0", Name: "python", VersionConstraint: ">=3.10,<4.0", SourceGroup: "tool.poetry.dependencies.python", Scope: ScopeRuntime, Relationship: RelationshipDirect})
	if !equalDependencies(source.Dependencies, want) {
		t.Fatalf("dependencies = %+v\nwant %+v", source.Dependencies, want)
	}
}

func TestScanSetupPyPartialFixture(t *testing.T) {
	source := scanPythonSource(t, filepath.Join("..", "..", "testdata", "python", "setup-py-partial"), "python-setup-py")
	assertPythonAnalysis(t, source, PresencePresent, ExtractionPartial)
	if got := dependencyNames(source.Dependencies); !slices.Equal(got, []string{"pytest>=8"}) || len(source.Diagnostics) == 0 || !strings.Contains(source.Diagnostics[0].Message, "install_requires") {
		t.Fatalf("lost literal extra or unresolved keyword: %+v", source)
	}
}

func TestPyprojectRuntimeOnly(t *testing.T) {
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "pyproject.toml"), "[project]\nrequires-python = '>=3.12'\n")
	got, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, got, "pyproject.toml")
	if s.Analysis.Extraction != ExtractionComplete || len(s.Dependencies) != 1 || s.Dependencies[0].PackageType != "generic" || s.Dependencies[0].Name != "python" {
		t.Fatalf("%+v", s)
	}
}

func TestScanSetupPySequenceBindings(t *testing.T) {
	s := scanPythonSource(t, "../../testdata/python/setup-collections", "python-setup-py")
	assertPythonAnalysis(t, s, PresencePresent, ExtractionComplete)
	if !slices.Equal(dependencyNames(s.Dependencies), []string{"requests>=2", "urllib3==2.0.0", "pytest"}) {
		t.Fatal(s)
	}
}

func TestScanPoetryInterpreterOnly(t *testing.T) {
	s := scanPythonSource(t, "../../testdata/python/poetry-runtime", "python-pyproject")
	assertPythonAnalysis(t, s, PresencePresent, ExtractionComplete)
	if len(s.Dependencies) != 1 {
		t.Fatal(s)
	}
	d := s.Dependencies[0]
	if d.Name != "python" || d.PackageType != "generic" || d.VersionConstraint != "~2.7 || ^3.4" || d.SourceGroup != "tool.poetry.dependencies.python" || d.Version != "" || d.VERS != "" {
		t.Fatal(d)
	}
}

func TestScanPyprojectToolGroups(t *testing.T) {
	source := scanPythonSource(t, "../../testdata/python-tool-groups", "python-pyproject")
	assertPythonAnalysis(t, source, PresencePresent, ExtractionComplete)
	groups := map[string]string{
		"pytest":  "tool.uv.dev-dependencies",
		"sphinx":  "tool.pdm.dev-dependencies.docs",
		"httpx":   "tool.hatch.envs.test.dependencies",
		"example": "tool.hatch.envs.test.extra-dependencies",
	}
	for _, dep := range source.Dependencies {
		if group, ok := groups[dep.Name]; !ok || dep.SourceGroup != group || dep.Scope != ScopeDevelopment || dep.Relationship != RelationshipDirect || dep.PackageType != "pypi" {
			t.Fatalf("unexpected dependency: %+v", dep)
		}
		delete(groups, dep.Name)
		if dep.Name == "pytest" && dep.VersionConstraint != ">=8" || dep.Name == "httpx" && dep.Attributes["marker"] == "" || dep.Name == "example" && dep.Raw != "example @ {root:uri}/../example" {
			t.Fatalf("lost requirement metadata: %+v", dep)
		}
	}
	if len(groups) > 0 {
		t.Fatalf("missing dependencies: %v", groups)
	}
}

func TestScanPyprojectDevelopmentLockfile(t *testing.T) {
	for manifest, want := range map[string]int{
		"tool.uv.dev-dependencies = ['pytest>=banana']":                     0,
		"tool.uv.dev-dependencies = [42]":                                   0,
		"tool.uv.dev-dependencies = ['not a requirement']":                  0,
		"tool.uv.dev-dependencies = [42, 'pytest']":                         1,
		"tool.uv.dev-dependencies = [42]\nproject.dependencies = ['click']": 1,
		"tool.uv.dev-dependencies = ['requests (>=2.0)']":                   1,
		"tool.uv.dev-dependencies = ['requests [security]>=2.0']":           1,
		"tool.uv.dev-dependencies = ['requests>=2.0,']":                     1,
		"tool.uv.dev-dependencies = ['requests (>=banana)']":                0,
		"tool.uv.dev-dependencies = ['requests>=2.0,,']":                    0,
		"tool.uv.dev-dependencies = ['pytest']":                             1,
		"tool.uv.managed = false\ntool.uv.dev-dependencies = ['pytest']":    0,
		"tool.hatch.envs.test.dependencies = ['pytest']":                    0,
		"tool.pdm.dev-dependencies.test = ['pytest']":                       0,
	} {
		root := t.TempDir()
		mustWriteFile(t, filepath.Join(root, "pyproject.toml"), manifest)
		result, err := Scan(root, nil, mustLoadDefaultRules(t))
		if err != nil {
			t.Fatal(err)
		}
		if got := len(findingsForCheck(result.Findings, "python-uv-lockfile-missing")); got != want {
			t.Errorf("%s: got %d findings, want %d", manifest, got, want)
		}
	}
}

func TestScanSetupBuildAndTestRequirements(t *testing.T) {
	s := scanPythonSource(t, "../../testdata/python/setup-build-test", "python-setup-py")
	assertPythonAnalysis(t, s, PresencePresent, ExtractionComplete)
	if len(s.Dependencies) != 4 {
		t.Fatal(s)
	}
	counts := map[DependencyScope]int{}
	for _, d := range s.Dependencies {
		if d.Relationship != RelationshipDirect || d.PackageType != "pypi" || d.Name == "" || d.VersionConstraint == "" {
			t.Fatal(d)
		}
		if d.SourceGroup != map[DependencyScope]string{ScopeBuild: "setup_requires", ScopeTest: "tests_require"}[d.Scope] {
			t.Fatal(d)
		}
		counts[d.Scope]++
	}
	if counts[ScopeBuild] != 2 || counts[ScopeTest] != 2 {
		t.Fatal(counts)
	}
}
