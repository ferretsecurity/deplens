package analyze

import (
	"path/filepath"
	"testing"
)

func TestGoModParserSetsStructuredFields(t *testing.T) {
	matcher, _ := newGoModMatcher(goModMatcherConfig{})
	result, _ := matcher.Analyze("go.mod", []byte(`module example.com/app

go 1.21

require github.com/BurntSushi/toml v0.3.1
`))
	if len(result.Dependencies) != 2 {
		t.Fatalf("expected 2 deps, got %d", len(result.Dependencies))
	}
	dep := result.Dependencies[0]
	if dep.Raw != "github.com/BurntSushi/toml" {
		t.Errorf("Raw: got %q", dep.Raw)
	}
	if dep.Name != "github.com/BurntSushi/toml" {
		t.Errorf("Name: got %q", dep.Name)
	}
	if dep.Version != "v0.3.1" {
		t.Errorf("Version: got %q", dep.Version)
	}
	if dep.SourceGroup != "" {
		t.Errorf("SourceGroup: expected empty for direct require, got %q", dep.SourceGroup)
	}
}

func TestGoModParserSetsSectionIndirect(t *testing.T) {
	matcher, _ := newGoModMatcher(goModMatcherConfig{})
	result, _ := matcher.Analyze("go.mod", []byte(`module example.com/app

go 1.25

require (
	github.com/google/uuid v1.6.0
	golang.org/x/text v0.25.0 // indirect
)
`))
	if len(result.Dependencies) != 3 {
		t.Fatalf("expected 3 deps, got %d", len(result.Dependencies))
	}
	direct, indirect := result.Dependencies[0], result.Dependencies[1]
	if direct.Name != "github.com/google/uuid" || direct.SourceGroup != "" {
		t.Errorf("direct: got %+v", direct)
	}
	if indirect.Name != "golang.org/x/text" || indirect.SourceGroup != "indirect" {
		t.Errorf("indirect: got %+v", indirect)
	}
}

func TestScanExtractsGoModDependenciesFromFixture(t *testing.T) {
	ruleset := mustLoadDefaultRules(t)

	result, err := Scan(filepath.Join("..", "..", "testdata", "sample-monorepo", "go-service"), nil, ruleset)
	if err != nil {
		t.Fatalf("scan failed: %v", err)
	}

	for _, source := range result.Sources {
		if source.Path != "go.mod" {
			continue
		}
		if source.Detector != DetectorID("go-mod") {
			t.Fatalf("expected go.mod dependency source type %q, got %q", DetectorID("go-mod"), source.Detector)
		}
		if source.Analysis.Presence != PresencePresent {
			t.Fatalf("expected go.mod to report extracted dependencies, got %+v", source)
		}
		if got := dependencyNames(source.Dependencies); len(got) != 2 || got[0] != "github.com/stretchr/testify" {
			t.Fatalf("unexpected go.mod dependencies: %+v", source.Dependencies)
		}
		return
	}

	t.Fatalf("expected go.mod dependency source in result, got %+v", result.Sources)
}

func TestScanExtractsGoModDependenciesFromDedicatedFixture(t *testing.T) {
	ruleset := mustLoadDefaultRules(t)
	root := filepath.Join("..", "..", "testdata", "go", "mod-with-deps")

	result, err := Scan(root, nil, ruleset)
	if err != nil {
		t.Fatalf("scan failed: %v", err)
	}
	if len(result.Sources) != 1 {
		t.Fatalf("expected 1 dependency source, got %+v", result.Sources)
	}

	source := result.Sources[0]
	if source.Detector != DetectorID("go-mod") {
		t.Fatalf("expected go.mod dependency source type %q, got %q", DetectorID("go-mod"), source.Detector)
	}
	if source.Analysis.Presence != PresencePresent {
		t.Fatalf("expected go.mod to report extracted dependencies, got %+v", source)
	}
	if got := dependencyNames(source.Dependencies); len(got) != 3 || got[0] != "github.com/google/uuid" || got[1] != "github.com/spf13/cobra" {
		t.Fatalf("unexpected go.mod dependencies: %+v", source.Dependencies)
	}
}

func TestScanGoModLanguageRequirementWithoutModules(t *testing.T) {
	ruleset := mustLoadDefaultRules(t)
	root := filepath.Join("..", "..", "testdata", "go", "mod-no-require")
	result, err := Scan(root, nil, ruleset)
	if err != nil {
		t.Fatalf("scan failed: %v", err)
	}
	if len(result.Sources) != 1 {
		t.Fatalf("expected 1 dependency source, got %+v", result.Sources)
	}

	source := result.Sources[0]
	if source.Detector != DetectorID("go-mod") {
		t.Fatalf("expected go.mod dependency source type %q, got %q", DetectorID("go-mod"), source.Detector)
	}
	if source.Analysis.Presence != PresencePresent || len(source.Dependencies) != 1 {
		t.Fatalf("expected just the Go requirement, got %+v", source)
	}
	d := source.Dependencies[0]
	if d.Name != "go" || d.Version != "" || d.VersionConstraint != ">= 1.25.0" || d.PackageType != "generic" || d.Scope != ScopeBuild {
		t.Fatalf("%+v", d)
	}
	if len(findingsForCheck(result.Findings, "go-sum-missing")) != 0 {
		t.Fatal("language requirement triggered a checksum finding")
	}
}

func TestScanExtractsAllGoModRequirements(t *testing.T) {
	ruleset := mustLoadDefaultRules(t)
	root := filepath.Join("..", "..", "testdata", "go", "mod-direct-only")
	result, err := Scan(root, nil, ruleset)
	if err != nil {
		t.Fatalf("scan failed: %v", err)
	}
	if len(result.Sources) != 1 {
		t.Fatalf("expected 1 dependency source, got %+v", result.Sources)
	}

	source := result.Sources[0]
	if source.Analysis.Presence != PresencePresent {
		t.Fatalf("expected go.mod to report extracted dependencies, got %+v", source)
	}
	want := []DependencyReference{
		{PackageType: PackageType("golang"), Raw: "github.com/google/uuid", Name: "github.com/google/uuid", Version: "v1.6.0", Attributes: map[string]string{"replacement_path": "../uuid"}},
		{PackageType: PackageType("golang"), Raw: "golang.org/x/text", Name: "golang.org/x/text", Version: "v0.25.0", SourceGroup: "indirect"},
		{PackageType: "generic", Name: "go", Raw: "go 1.25.0", VersionConstraint: ">= 1.25.0", SourceGroup: "go", Scope: ScopeBuild, Relationship: RelationshipDirect},
	}
	if !equalDependencies(source.Dependencies, want) {
		t.Fatalf("unexpected go.mod dependencies: got %+v want %+v", source.Dependencies, want)
	}
}

func TestGoModReplacementTargets(t *testing.T) {
	content := []byte(`module example.org/app
require (
    example.org/a v1.2.0 // indirect
    example.org/b v1.2.0
    example.org/c v1.2.0
    example.org/d v1.2.0
)
replace (
    example.org/a v1.2.0 => example.org/fork v1.3.0
    example.org/a => ../fallback
    example.org/b => ../local
    example.org/c v1.0.0 => ../unused
    example.org/d => example.org/d v1.1.0
    example.org/unused => example.org/unused-fork v1.0.0
)
`)
	result, err := (goModMatcher{}).Analyze("go.mod", content)
	if err != nil {
		t.Fatal(err)
	}
	want := []DependencyReference{
		{Raw: "example.org/a", Name: "example.org/a", Version: "v1.2.0", SourceGroup: "indirect", Attributes: map[string]string{"replacement_name": "example.org/fork", "replacement_version": "v1.3.0"}},
		{Raw: "example.org/b", Name: "example.org/b", Version: "v1.2.0", Attributes: map[string]string{"replacement_path": "../local"}},
		{Raw: "example.org/c", Name: "example.org/c", Version: "v1.2.0"},
		{Raw: "example.org/d", Name: "example.org/d", Version: "v1.2.0", Attributes: map[string]string{"replacement_name": "example.org/d", "replacement_version": "v1.1.0"}},
	}
	if !equalDependencies(result.Dependencies, want) {
		t.Fatalf("got %+v, want %+v", result.Dependencies, want)
	}
}

func TestGoToolchainSuggestion(t *testing.T) {
	for _, tool := range []string{"go1.23.4", "default"} {
		got, err := (goModMatcher{}).Analyze("go.mod", []byte("module example.org/app\n\ntoolchain "+tool+"\n"))
		if err != nil {
			t.Fatal(err)
		}
		if tool == "default" {
			if got.Analysis.Presence != PresenceAbsent || len(got.Dependencies) != 0 {
				t.Fatalf("%+v", got)
			}
			continue
		}
		if len(got.Dependencies) != 1 {
			t.Fatalf("%+v", got)
		}
		d := got.Dependencies[0]
		if d.Name != "go" || d.SourceGroup != "toolchain" || d.Version != "1.23.4" || d.Raw != "toolchain go1.23.4" || d.Scope != ScopeBuild {
			t.Fatalf("%+v", d)
		}
	}
}

func TestGoModHeaderRecovery(t *testing.T) {
	for _, text := range []string{
		"module {{project}}/app\ngo 1.22\ntoolchain go1.22.3\nrequire example.org/lib {{version}}",
		"// comment\nmodule example.org/app\ngo 1.22 // minimum\ntoolchain go1.22.3\nrequire example.org/lib v9.0.0",
	} {
		result, err := (goModMatcher{}).Analyze("go.mod", []byte(text))
		if err != nil || result.Analysis.Extraction != ExtractionPartial || len(result.Diagnostics) != 1 || len(result.Dependencies) != 2 {
			t.Fatalf("unexpected recovery %+v %v", result, err)
		}
		lang, tool := result.Dependencies[0], result.Dependencies[1]
		if lang.Name != "go" || lang.SourceGroup != "go" || lang.VersionConstraint != ">= 1.22" || lang.Version != "" || tool.SourceGroup != "toolchain" || tool.Version != "1.22.3" {
			t.Fatalf("unexpected metadata %+v", result.Dependencies)
		}
	}
}

func TestGoModRejectsAmbiguousHeaders(t *testing.T) {
	for _, text := range []string{
		"module (\ngo 1.21\n)",
		"module app\nrequire (\ngo 1.21\n)",
		"module app\n// go 1.21\ninvalid",
		"module app\ngo 1.21\nrequire bad\ngo 1.22",
		"module app\ngo 1.21\ngo 1.21",
		"module app\ngo $VERSION\ninvalid",
		"module app\ntoolchain default\ninvalid",
		"module app\ntoolchain go1.21.1\ntoolchain go1.22.1",
		"module app\ngo 1.22 extra\ninvalid",
	} {
		if result, err := (goModMatcher{}).Analyze("go.mod", []byte(text)); err == nil {
			t.Errorf("accepted %q: %+v", text, result)
		}
	}
}

func TestScanPartialGoModHeader(t *testing.T) {
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "go.mod"), "module ${PROJECT}\ngo 1.20\nrequire example.org/lib v1.0.0\n")
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "go.mod")
	if s.Analysis.Extraction != ExtractionPartial || len(s.Diagnostics) != 1 || len(s.Dependencies) != 2 || dependencyByName(t, s.Dependencies, "go").Scope != ScopeBuild || dependencyByName(t, s.Dependencies, "example.org/lib").Version != "v1.0.0" {
		t.Fatalf("unexpected source %+v", s)
	}
}

func TestTemplatedGoModuleRequiresValidBody(t *testing.T) {
	const header = "// comment\nmodule github.com/{{project | snake_case}}\n"
	const req = "require example.org/lib v1.0.0 // indirect\nreplace example.org/lib => ../lib\n"
	got, err := (goModMatcher{}).Analyze("go.mod", []byte(header+req))
	if err != nil || got.Analysis.Extraction != ExtractionPartial || len(got.Dependencies) != 1 {
		t.Fatal(got, err)
	}
	d := got.Dependencies[0]
	if d.Name != "example.org/lib" || d.SourceGroup != "indirect" || d.Attributes["replacement_path"] != "../lib" {
		t.Fatal(d)
	}
	for _, body := range []string{"module example.org/other\n" + req, req + "garbage\n", req + "require (\n"} {
		if r, err := (goModMatcher{}).Analyze("go.mod", []byte(header+body)); err == nil || len(r.Dependencies) != 0 {
			t.Error(r, err)
		}
	}
}
