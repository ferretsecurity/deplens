package analyze

import (
	"path/filepath"
	"testing"
)

func TestHaskellPackageYAMLFixturesExtractDependencies(t *testing.T) {
	tests := []struct {
		name    string
		fixture string
		want    []DependencyReference
	}{
		{
			name:    "top-level and test dependencies",
			fixture: "package-yaml-top-level-and-tests",
			want: []DependencyReference{
				haskellPackageYAMLTestDependency("base", "", "dependencies", ScopeRuntime),
				haskellPackageYAMLTestDependency("custom-set", "", "tests.spec.dependencies", ScopeTest),
				haskellPackageYAMLTestDependency("hspec", "", "tests.spec.dependencies", ScopeTest),
			},
		},
		{
			name:    "top-level executable and test dependencies",
			fixture: "package-yaml-global-and-components",
			want: []DependencyReference{
				haskellPackageYAMLTestDependency("transformers", "", "dependencies", ScopeRuntime),
				haskellPackageYAMLTestDependency("web-haskell", "", "executables.web.dependencies", ScopeRuntime),
				haskellPackageYAMLTestDependency("web-haskell", "", "tests.integration.dependencies", ScopeTest),
			},
		},
		{
			name:    "component-specific dependencies",
			fixture: "package-yaml-component-dependencies",
			want: []DependencyReference{
				haskellPackageYAMLTestDependency("base", "", "executables.app.dependencies", ScopeRuntime),
				haskellPackageYAMLTestDependency("higher-rank", "", "executables.app.dependencies", ScopeRuntime),
				haskellPackageYAMLTestDependency("base", "", "library.dependencies", ScopeRuntime),
				haskellPackageYAMLTestDependency("containers", "", "library.dependencies", ScopeRuntime),
				haskellPackageYAMLTestDependency("base", "", "tests.spec.dependencies", ScopeTest),
				haskellPackageYAMLTestDependency("higher-rank", "", "tests.spec.dependencies", ScopeTest),
				haskellPackageYAMLTestDependency("hspec", "", "tests.spec.dependencies", ScopeTest),
				haskellPackageYAMLTestDependency("template-haskell", "", "tests.spec.dependencies", ScopeTest),
			},
		},
	}

	ruleset := mustLoadDefaultRules(t)
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			result, err := Scan(filepath.Join("..", "..", "testdata", "haskell", tc.fixture), nil, ruleset)
			if err != nil {
				t.Fatalf("Scan: %v", err)
			}
			if len(result.Sources) != 1 {
				t.Fatalf("sources = %+v, want one", result.Sources)
			}
			source := result.Sources[0]
			if source.Detector != "haskell-package-yaml" || source.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete}) {
				t.Fatalf("source = %+v", source)
			}
			if !equalDependencies(source.Dependencies, tc.want) {
				t.Fatalf("dependencies = %#v, want %#v", source.Dependencies, tc.want)
			}
		})
	}
}

func TestHaskellPackageYAMLWithoutDependenciesIsCompleteAndAbsent(t *testing.T) {
	parser, err := newHaskellPackageYAMLParser(haskellPackageYAMLMatcherConfig{})
	if err != nil {
		t.Fatalf("newHaskellPackageYAMLParser: %v", err)
	}
	result, err := parser.Analyze("package.yaml", []byte("name: empty\nversion: 0.1.0\n"))
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	if result.Analysis != (SourceAnalysis{Presence: PresenceAbsent, Extraction: ExtractionComplete}) || len(result.Dependencies) != 0 {
		t.Fatalf("result = %+v", result)
	}
}

func haskellPackageYAMLTestDependency(name, constraint, group string, scope DependencyScope) DependencyReference {
	dependency := DependencyReference{
		PackageType:  "hackage",
		Raw:          name,
		Name:         name,
		SourceGroup:  group,
		OriginKind:   OriginRegistry,
		Relationship: RelationshipDirect,
		Scope:        scope,
	}
	if constraint != "" {
		dependency.Raw += "@" + constraint
		dependency.VersionConstraint = constraint
	}
	return dependency
}

func TestHaskellPackageYAMLConditionalAndMappingDependencies(t *testing.T) {
	tests := []struct {
		name, content string
		want          []DependencyReference
	}{
		{"mapping", `name: demo
dependencies:
  base: ">= 4.10.1.0"
  containers: ">= 0.5"
`, []DependencyReference{
			haskellPackageYAMLTestDependency("base", ">= 4.10.1.0", "dependencies", ScopeRuntime),
			haskellPackageYAMLTestDependency("containers", ">= 0.5", "dependencies", ScopeRuntime),
		}},
		{"list conditional", `name: demo
library:
  dependencies: [base]
  when:
  - condition: os(windows)
    dependencies: [Win32]
`, []DependencyReference{
			haskellPackageYAMLTestDependency("base", "", "library.dependencies", ScopeRuntime),
			haskellPackageYAMLConditionalTestDependency("Win32", "library.when.dependencies", ScopeRuntime, "os(windows)"),
		}},
		{"nested then else", `name: demo
tests:
  spec:
    when:
      condition: os(windows)
      then:
        dependencies: {Win32: ">= 2"}
        when:
          condition: flag(debug)
          dependencies: [debug]
      else:
        dependencies: unix
`, []DependencyReference{
			func() DependencyReference {
				d := haskellPackageYAMLConditionalTestDependency("Win32", "tests.spec.when.then.dependencies", ScopeTest, "os(windows)")
				d.Raw = "Win32@>= 2"
				d.VersionConstraint = ">= 2"
				return d
			}(),
			haskellPackageYAMLConditionalTestDependency("debug", "tests.spec.when.then.when.dependencies", ScopeTest, "(os(windows)) && (flag(debug))"),
			haskellPackageYAMLConditionalTestDependency("unix", "tests.spec.when.else.dependencies", ScopeTest, "!(os(windows))"),
		}},
		{"dependency aliases", `name: demo
shared: &deps [base]
library:
  dependencies: *deps
`, []DependencyReference{haskellPackageYAMLTestDependency("base", "", "library.dependencies", ScopeRuntime)}},
		{"non dependency conditional", "name: demo\nwhen:\n  condition: os(windows)\n  ghc-options: -Wall\n", []DependencyReference{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := (haskellPackageYAMLParser{}).Analyze("package.yaml", []byte(tt.content))
			if err != nil {
				t.Fatal(err)
			}
			for i := range tt.want {
				tt.want[i].PackageType = ""
			}
			sortDependencyReferences(tt.want)
			presence := PresencePresent
			if len(tt.want) == 0 {
				presence = PresenceAbsent
			}
			if result.Analysis != (SourceAnalysis{Presence: presence, Extraction: ExtractionComplete}) || !equalDependencies(result.Dependencies, tt.want) {
				t.Fatalf("result = %+v, want %#v", result, tt.want)
			}
		})
	}
}

func haskellPackageYAMLConditionalTestDependency(name, group string, scope DependencyScope, condition string) DependencyReference {
	d := haskellPackageYAMLTestDependency(name, "", group, scope)
	d.Attributes = map[string]string{"condition": condition}
	return d
}

func TestHaskellPackageYAMLUnsupportedDeclarationsKeepKnownDependencies(t *testing.T) {
	for _, content := range []string{
		"name: demo\ndependencies:\n  base: '>= 4'\n  other: {git: https://example.com/other}\n",
		"name: demo\ndependencies: [base]\nwhen:\n  dependencies: [Win32]\n",
	} {
		result, err := (haskellPackageYAMLParser{}).Analyze("package.yaml", []byte(content))
		if err != nil {
			t.Fatal(err)
		}
		if result.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionPartial}) || len(result.Dependencies) != 1 || result.Dependencies[0].Name != "base" || len(result.Diagnostics) == 0 {
			t.Fatalf("result = %+v", result)
		}
	}
}
