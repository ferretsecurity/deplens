package analyze

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestUVLockParserPreservesPackageResolutionMarkers(t *testing.T) {
	parser, err := newUVLockParser(uvLockMatcherConfig{})
	if err != nil {
		t.Fatal(err)
	}
	result, err := parser.Analyze("uv.lock", []byte(`
version = 1
resolution-markers = ["python_full_version < '3.12'", "python_full_version >= '3.12'"]

[[package]]
name = "forked"
version = "1.0.0"
resolution-markers = ["sys_platform == 'win32'", "sys_platform == 'linux'"]
source = { registry = "https://pypi.org/simple" }

[[package]]
name = "forked"
version = "2.0.0"
resolution-markers = ["sys_platform == 'darwin'"]
source = { registry = "https://pypi.org/simple" }

[[package]]
name = "local-lib"
resolution-markers = ["platform_machine == 'aarch64'"]
source = { path = "../local-lib" }

[[package]]
name = "unmarked"
version = "1.0.0"

[[package]]
name = "empty-markers"
version = "1.0.0"
resolution-markers = []
`))
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(result.Dependencies)
	if err != nil {
		t.Fatal(err)
	}
	type dependencyJSON struct {
		Raw               string          `json:"raw"`
		Version           string          `json:"version"`
		ResolutionMarkers json.RawMessage `json:"resolution_markers"`
	}
	var got []dependencyJSON
	if err := json.Unmarshal(encoded, &got); err != nil {
		t.Fatal(err)
	}
	want := []dependencyJSON{
		{"forked==1.0.0", "1.0.0", json.RawMessage(`["sys_platform == 'win32'","sys_platform == 'linux'"]`)},
		{"forked==2.0.0", "2.0.0", json.RawMessage(`["sys_platform == 'darwin'"]`)},
		{"local-lib", "", json.RawMessage(`["platform_machine == 'aarch64'"]`)},
		{"unmarked==1.0.0", "1.0.0", nil},
		{"empty-markers==1.0.0", "1.0.0", nil},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("unexpected dependencies JSON: %s", encoded)
	}
}

func TestUVLockParserExtractsRegistryAndPathDependencies(t *testing.T) {
	parser, err := newUVLockParser(uvLockMatcherConfig{})
	if err != nil {
		t.Fatalf("newUVLockParser failed: %v", err)
	}

	result, err := parser.Analyze("uv.lock", []byte(`
version = 1

[[package]]
name = "requests"
version = "2.32.3"
source = { registry = "https://pypi.org/simple" }

[[package]]
name = "local-lib"
version = "0.1.0"
source = { path = "../my-lib" }
`))
	if err != nil {
		t.Fatalf("Match failed: %v", err)
	}
	if !result.Recognized {
		t.Fatalf("expected match")
	}
	if want := []string{"requests==2.32.3", "local-lib"}; !slices.Equal(dependencyNames(result.Dependencies), want) {
		t.Fatalf("unexpected dependencies: got %+v want %+v", result.Dependencies, want)
	}
	if result.Analysis.Presence != PresencePresent {
		t.Fatalf("expected presence=present, got %+v", result.Analysis)
	}
}

func TestUVLockParserSetsStructuredFields(t *testing.T) {
	parser, _ := newUVLockParser(uvLockMatcherConfig{})
	result, _ := parser.Analyze("uv.lock", []byte(`
version = 1

[[package]]
name = "requests"
version = "2.32.3"
`))
	if len(result.Dependencies) != 1 {
		t.Fatalf("expected 1 dep, got %d", len(result.Dependencies))
	}
	dep := result.Dependencies[0]
	if dep.Raw != "requests==2.32.3" {
		t.Errorf("Raw: got %q", dep.Raw)
	}
	if dep.Name != "requests" {
		t.Errorf("Name: got %q", dep.Name)
	}
	if dep.Version != "2.32.3" {
		t.Errorf("Version: got %q", dep.Version)
	}
}

func TestUVLockParserEmitsNonSelfPathDependencies(t *testing.T) {
	parser, _ := newUVLockParser(uvLockMatcherConfig{})
	result, _ := parser.Analyze("uv.lock", []byte(`
version = 1

[[package]]
name = "my-lib"
version = "0.1.0"

[package.source]
path = "../my-lib"
`))
	if len(result.Dependencies) != 1 {
		t.Fatalf("expected 1 path dep, got %d", len(result.Dependencies))
	}
	dep := result.Dependencies[0]
	if dep.Raw != "my-lib" {
		t.Errorf("Raw: got %q", dep.Raw)
	}
	if dep.Name != "my-lib" {
		t.Errorf("Name: got %q", dep.Name)
	}
	if dep.OriginKind != "path" {
		t.Errorf("Source: got %q", dep.OriginKind)
	}
	if dep.Version != "" {
		t.Errorf("Version: expected empty, got %q", dep.Version)
	}
}

func TestUVLockParserReturnsConclusiveEmptyForVersionOnlyFiles(t *testing.T) {
	parser, err := newUVLockParser(uvLockMatcherConfig{})
	if err != nil {
		t.Fatalf("newUVLockParser failed: %v", err)
	}

	result, err := parser.Analyze("uv.lock", []byte("version = 1\n"))
	if err != nil {
		t.Fatalf("Match failed: %v", err)
	}
	if !result.Recognized {
		t.Fatalf("expected match")
	}
	if result.Dependencies != nil {
		t.Fatalf("expected no dependencies, got %+v", result.Dependencies)
	}
	if result.Analysis.Presence != PresenceAbsent {
		t.Fatalf("expected presence=absent, got %+v", result.Analysis)
	}
}

func TestUVLockParserRetainsEditableDependenciesAndIgnoresSelfStyleSources(t *testing.T) {
	parser, err := newUVLockParser(uvLockMatcherConfig{})
	if err != nil {
		t.Fatalf("newUVLockParser failed: %v", err)
	}

	result, err := parser.Analyze("uv.lock", []byte(`
version = 1

[[package]]
name = "foo"
version = "0.1.0"
source = { editable = "../packages/foo" }

[[package]]
name = "editable-lib"
version = "0.1.0"
source = { editable = "." }

[[package]]
name = "workspace-lib"
version = "0.2.0"
source = { workspace = true }

[[package]]
name = "requests"
version = "2.32.3"
source = { registry = "https://pypi.org/simple" }
`))
	if err != nil {
		t.Fatalf("Match failed: %v", err)
	}
	if !result.Recognized {
		t.Fatalf("expected match")
	}
	if want := []string{"foo==0.1.0", "requests==2.32.3"}; !slices.Equal(dependencyNames(result.Dependencies), want) {
		t.Fatalf("unexpected dependencies: got %+v want %+v", result.Dependencies, want)
	}
	if result.Analysis.Presence != PresencePresent {
		t.Fatalf("expected presence=present, got %+v", result.Analysis)
	}
}

func TestUVLockParserRetainsUnversionedEditableDependencies(t *testing.T) {
	result, err := (uvLockParser{}).Analyze("uv.lock", []byte(`
version = 1

[[package]]
name = "openviking"
source = { editable = "../../" }

[[package]]
name = "pydantic-core"
source = { editable = "pydantic-core" }
resolution-markers = ["sys_platform == 'linux'"]
`))
	if err != nil {
		t.Fatal(err)
	}
	want := []DependencyReference{
		{Name: "openviking", Raw: "openviking", OriginKind: OriginPath},
		{Name: "pydantic-core", Raw: "pydantic-core", OriginKind: OriginPath, ResolutionMarkers: []string{"sys_platform == 'linux'"}},
	}
	if !reflect.DeepEqual(result.Dependencies, want) {
		t.Fatalf("got %+v, want %+v", result.Dependencies, want)
	}
}

func TestUVLockParserIgnoresSelfStyleEditableEntries(t *testing.T) {
	parser, err := newUVLockParser(uvLockMatcherConfig{})
	if err != nil {
		t.Fatalf("newUVLockParser failed: %v", err)
	}

	result, err := parser.Analyze("uv.lock", []byte(`
version = 1

[[package]]
name = "editable-lib"
version = "0.1.0"
source = { editable = "." }

[[package]]
name = "editable-dot-slash"
version = "0.1.1"
source = { editable = "./" }

[[package]]
name = "requests"
version = "2.32.3"
source = { registry = "https://pypi.org/simple" }
`))
	if err != nil {
		t.Fatalf("Match failed: %v", err)
	}
	if !result.Recognized {
		t.Fatalf("expected match")
	}
	if want := []string{"requests==2.32.3"}; !slices.Equal(dependencyNames(result.Dependencies), want) {
		t.Fatalf("unexpected dependencies: got %+v want %+v", result.Dependencies, want)
	}
	if result.Analysis.Presence != PresencePresent {
		t.Fatalf("expected presence=present, got %+v", result.Analysis)
	}
}

func TestUVLockParserIncludesResolvedEditableRootTargets(t *testing.T) {
	const root = `
[[package]]
name = "demo-root"
version = "1.2.0.dev0"
source = { editable = "." }
resolution-markers = ["sys_platform == 'linux'"]
`
	const parent = `
[[package]]
name = "consumer"
version = "2.0.0"
source = { registry = "https://pypi.org/simple" }
`
	const registryVariant = `
[[package]]
name = "demo-root"
version = "2.0.0"
source = { registry = "https://pypi.org/simple" }
`
	const virtualVariant = `
[[package]]
name = "demo-root"
version = "1.2.0.dev0"
source = { virtual = "packages/demo" }
`
	const nameOnlyEdge = `dependencies = [{ name = "demo-root" }]` + "\n"
	const matchingEdge = `dependencies = [{ name = "demo-root", version = "1.2.0.dev0", source = { editable = "." } }]` + "\n"

	t.Run("unnamed parent", func(t *testing.T) {
		content := "version = 1\n" + root + "\n[[package]]\n" + nameOnlyEdge
		result, err := (uvLockParser{}).Analyze("uv.lock", []byte(content))
		if err != nil {
			t.Fatal(err)
		}
		if !result.Recognized || result.Analysis.Extraction != ExtractionUnsupported || len(result.Dependencies) != 0 {
			t.Fatalf("expected an incomplete package without a resolved root dependency, got %+v", result)
		}
		if len(result.Projects) != 1 || result.Projects[0].Name != "demo-root" {
			t.Fatalf("expected the editable project, got %+v", result.Projects)
		}
	})

	cases := []struct {
		name     string
		packages string
		want     bool
	}{
		{"unique name in workspace root", "[manifest]\nmembers = [\"demo-root\", \"consumer\"]\n" + root + parent + nameOnlyEdge, true},
		{"dot-slash editable path", strings.Replace(root, `editable = "."`, `editable = "./"`, 1) + parent + nameOnlyEdge, true},
		{"normalized name and optional marker", root + parent + `
[package.optional-dependencies]
test = [{ name = "Demo._Root", extra = ["test"], marker = "sys_platform == 'linux'" }]
`, true},
		{"development dependency", root + parent + `
[package.dev-dependencies]
test = [{ name = "demo-root" }]
`, true},
		{"dependency group", root + parent + `
[[package.dependency-groups.test]]
name = "demo-root"
`, true},
		{"matching version", root + parent + `dependencies = [{ name = "demo-root", version = "1.2.0.dev0" }]`, true},
		{"matching source", root + parent + `dependencies = [{ name = "demo-root", source = { editable = "." } }]`, true},
		{"matching source and version", root + parent + matchingEdge, true},
		{"selector does not override ambiguous name", root + virtualVariant + registryVariant + parent + matchingEdge, false},
		{"ambiguous name", root + registryVariant + parent + nameOnlyEdge, false},
		{"ambiguous version includes filtered variant", root + virtualVariant + parent + `dependencies = [{ name = "demo-root", version = "1.2.0.dev0" }]`, false},
		{"duplicate matching records", root + root + parent + matchingEdge, false},
		{"wrong source", root + parent + `dependencies = [{ name = "demo-root", source = { registry = "https://pypi.org/simple" } }]`, false},
		{"wrong editable source path", root + parent + `dependencies = [{ name = "demo-root", source = { editable = "other" } }]`, false},
		{"unknown source selector", root + parent + `dependencies = [{ name = "demo-root", source = { editable = ".", other = "value" } }]`, false},
		{"wrong version", root + parent + `dependencies = [{ name = "demo-root", version = "2.0.0", source = { editable = "." } }]`, false},
		{"empty explicit version", root + parent + `dependencies = [{ name = "demo-root", version = "" }]`, false},
		{"empty explicit source", root + parent + `dependencies = [{ name = "demo-root", source = {} }]`, false},
		{"self edge", root + matchingEdge + parent, false},
		{"metadata declaration", root + parent + `
[package.metadata]
requires-dist = [{ name = "demo-root", specifier = "==1.2.0.dev0" }]
`, false},
		{"manifest declaration", "[manifest]\nrequirements = [{ name = \"demo-root\" }]\n" + root + parent, false},
		{"malformed edges", root + parent + `
dependencies = [
  "demo-root",
  { name = "demo-root", version = [] },
  { name = "demo-root", source = [] },
  { name = "demo-root", marker = [] },
  { name = "demo-root", extra = [1] },
  { name = "demo-root", specifier = "==1.2.0.dev0" },
]
`, false},
		{"valid sibling of malformed edge", root + parent + `dependencies = ["demo-root", { name = "demo-root" }]`, true},
		{"malformed optional group", root + parent + "[package.optional-dependencies]\ntest = 5\n", false},
		{"unversioned root", "\n[[package]]\nname = \"demo-root\"\nsource = { editable = \".\" }\n" + parent + nameOnlyEdge, false},
		{"workspace root", "\n[[package]]\nname = \"demo-root\"\nversion = \"1.2.0.dev0\"\nsource = { editable = \".\", workspace = true }\n" + parent + nameOnlyEdge, false},
		{"mixed root source", strings.Replace(root, `editable = "."`, `editable = ".", registry = "https://pypi.org/simple"`, 1) + parent + nameOnlyEdge, false},
		{"virtual project", virtualVariant + parent + nameOnlyEdge, false},
	}
	want := DependencyReference{
		Name: "demo-root", Version: "1.2.0.dev0", Raw: "demo-root==1.2.0.dev0", OriginKind: OriginPath,
		ResolutionMarkers: []string{"sys_platform == 'linux'"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result, err := (uvLockParser{}).Analyze("uv.lock", []byte("version = 1\n"+tc.packages))
			if err != nil {
				t.Fatal(err)
			}
			if !result.Recognized || result.Analysis.Extraction != ExtractionComplete {
				t.Fatalf("expected recognized and complete extraction, got %+v", result)
			}
			if strings.Contains(tc.packages, parent) && !slices.ContainsFunc(result.Dependencies, func(dep DependencyReference) bool {
				return dep.Name == "consumer" && dep.Version == "2.0.0" && dep.OriginKind == OriginRegistry
			}) {
				t.Fatalf("missing previously reported dependency: %+v", result.Dependencies)
			}
			var roots []DependencyReference
			for _, dep := range result.Dependencies {
				if dep.Name == want.Name && dep.OriginKind == OriginPath {
					roots = append(roots, dep)
				}
			}
			if tc.want {
				if len(roots) != 1 || roots[0].Version != want.Version || roots[0].Raw != want.Raw ||
					!slices.Equal(roots[0].ResolutionMarkers, want.ResolutionMarkers) {
					t.Fatalf("got roots %+v, want %+v", roots, want)
				}
			} else if len(roots) != 0 {
				t.Fatalf("got unexpected roots %+v", roots)
			}
		})
	}
}

func TestUVLockParserReturnsConclusiveEmptyAfterFilteringIgnoredEntries(t *testing.T) {
	parser, err := newUVLockParser(uvLockMatcherConfig{})
	if err != nil {
		t.Fatalf("newUVLockParser failed: %v", err)
	}

	result, err := parser.Analyze("uv.lock", []byte(`
version = 1

[[package]]
name = "editable-lib"
version = "0.1.0"
source = { editable = "." }

[[package]]
name = "workspace-lib"
version = "0.2.0"
source = { workspace = true }

[[package]]
name = "virtual-lib"
version = "0.3.0"
source = { virtual = "." }
`))
	if err != nil {
		t.Fatalf("Match failed: %v", err)
	}
	if !result.Recognized {
		t.Fatalf("expected match")
	}
	if result.Dependencies != nil {
		t.Fatalf("expected no dependencies, got %+v", result.Dependencies)
	}
	if result.Analysis.Presence != PresenceAbsent {
		t.Fatalf("expected presence=absent, got %+v", result.Analysis)
	}
}

func TestUVLockParserIgnoresVirtualSelfEntries(t *testing.T) {
	parser, err := newUVLockParser(uvLockMatcherConfig{})
	if err != nil {
		t.Fatalf("newUVLockParser failed: %v", err)
	}

	result, err := parser.Analyze("uv.lock", []byte(`
version = 1

[[package]]
name = "virtual-lib"
version = "0.1.0"
source = { virtual = "." }

[[package]]
name = "requests"
version = "2.32.3"
source = { registry = "https://pypi.org/simple" }
`))
	if err != nil {
		t.Fatalf("Match failed: %v", err)
	}
	if !result.Recognized {
		t.Fatalf("expected match")
	}
	if want := []string{"requests==2.32.3"}; !slices.Equal(dependencyNames(result.Dependencies), want) {
		t.Fatalf("unexpected dependencies: got %+v want %+v", result.Dependencies, want)
	}
	if result.Analysis.Presence != PresencePresent {
		t.Fatalf("expected presence=present, got %+v", result.Analysis)
	}
}

func TestUVLockParserReturnsNoMatchWithoutTopLevelVersion(t *testing.T) {
	parser, err := newUVLockParser(uvLockMatcherConfig{})
	if err != nil {
		t.Fatalf("newUVLockParser failed: %v", err)
	}

	result, err := parser.Analyze("uv.lock", []byte(`
[[package]]
name = "requests"
version = "2.32.3"
source = { registry = "https://pypi.org/simple" }
`))
	if err != nil {
		t.Fatalf("Match failed: %v", err)
	}
	if result.Recognized {
		t.Fatalf("expected no match, got %+v", result)
	}
	if result.Dependencies != nil {
		t.Fatalf("expected no dependencies, got %+v", result.Dependencies)
	}
	if result.Analysis.Presence != "" && result.Analysis.Presence != PresenceUnknown {
		t.Fatalf("expected unknown presence, got %+v", result.Analysis)
	}
}

func TestUVLockParserRejectsInvalidTOML(t *testing.T) {
	parser, err := newUVLockParser(uvLockMatcherConfig{})
	if err != nil {
		t.Fatalf("newUVLockParser failed: %v", err)
	}

	_, err = parser.Analyze("uv.lock", []byte("version = 1\n[[package]]\nname = \"requests\"\nversion = "))
	if err == nil {
		t.Fatalf("expected parse error")
	}
}

func TestUVLockParserPreservesNonregistryOrigins(t *testing.T) {
	parser, _ := newUVLockParser(uvLockMatcherConfig{})
	result, err := parser.Analyze("uv.lock", []byte(`
version = 1
[[package]]
name = "from-git"
version = "1.0.0"
source = { git = "https://example.com/repo.git?rev=main#abcdef" }
[[package]]
name = "from-url"
version = "1.0.0"
source = { url = "https://example.com/wheel.whl" }
[[package]]
name = "from-editable"
version = "1.0.0"
source = { editable = "../local" }
[[package]]
name = "from-registry"
version = "1.0.0"
source = { registry = "https://pypi.org/simple" }
`))
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Dependencies) != 4 {
		t.Fatalf("dependencies: %+v", result.Dependencies)
	}
	for i, want := range []OriginKind{OriginGit, OriginURL, OriginPath, OriginRegistry} {
		if got := result.Dependencies[i].OriginKind; got != want {
			t.Errorf("%s origin: got %q want %q", result.Dependencies[i].Name, got, want)
		}
	}
}

func TestUVLockProjectIdentitiesAndReferencedRoot(t *testing.T) {
	result, err := (uvLockParser{}).Analyze("uv.lock", []byte(`
version = 1
[[package]]
name = "app"
version = "1.0.0"
source = { editable = "./" }
[[package]]
name = "consumer"
version = "2.0"
source = { virtual = "tools/consumer" }
dependencies = [{ name = "app" }]
[[package]]
name = "unversioned"
source = { editable = "." }
[[package]]
name = "lib"
version = "3.0"
source = { editable = "../lib" }
`))
	if err != nil {
		t.Fatal(err)
	}
	want := []ProjectIdentity{
		{Name: "app", Version: "1.0.0", Kind: "editable", Path: "./"},
		{Name: "consumer", Version: "2.0", Kind: "virtual", Path: "tools/consumer"},
	}
	if !slices.Equal(result.Projects, want) || !slices.Equal(dependencyNames(result.Dependencies), []string{"app==1.0.0", "lib==3.0"}) {
		t.Fatalf("unexpected result: %+v", result)
	}
}
