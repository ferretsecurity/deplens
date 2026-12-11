package analyze

import (
	"encoding/json"
	"reflect"
	"slices"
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
