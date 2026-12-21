package analyze

import (
	"path/filepath"
	"testing"
)

func TestElixirMixFixturesExtractDependencies(t *testing.T) {
	tests := []struct {
		name    string
		fixture string
		want    []DependencyReference
	}{
		{
			name:    "registry dependencies",
			fixture: "mix-registry-dependencies",
			want: []DependencyReference{
				{PackageType: "hex", Raw: "benchee@~> 1.2", Name: "benchee", VersionConstraint: "~> 1.2", SourceGroup: "deps", OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeDevelopment},
				{PackageType: "hex", Raw: "credo@~> 1.7", Name: "credo", VersionConstraint: "~> 1.7", SourceGroup: "deps", OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeTest},
				{PackageType: "hex", Raw: "dialyxir@~> 1.4", Name: "dialyxir", VersionConstraint: "~> 1.4", SourceGroup: "deps", OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeDevelopment},
				{PackageType: "hex", Raw: "ex_doc@~> 0.34", Name: "ex_doc", VersionConstraint: "~> 0.34", SourceGroup: "deps", OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeDevelopment},
				{PackageType: "hex", Raw: "hammer@~> 7.0", Name: "hammer", VersionConstraint: "~> 7.0", SourceGroup: "deps", OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeRuntime},
				{PackageType: "hex", Raw: "redix@~> 1.5", Name: "redix", VersionConstraint: "~> 1.5", SourceGroup: "deps", OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeRuntime},
			},
		},
		{
			name:    "empty function call",
			fixture: "mix-empty-function-call",
			want:    []DependencyReference{},
		},
		{
			name:    "empty atom reference",
			fixture: "mix-empty-atom-reference",
			want:    []DependencyReference{},
		},
	}

	ruleset := mustLoadDefaultRules(t)
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			result, err := Scan(filepath.Join("..", "..", "testdata", "elixir", test.fixture), nil, ruleset)
			if err != nil {
				t.Fatalf("Scan: %v", err)
			}
			source := sourceForPath(t, result, "mix.exs")
			wantAnalysis := SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete}
			if len(test.want) == 0 {
				wantAnalysis.Presence = PresenceAbsent
			}
			if source.Detector != "elixir-mix" || source.Analysis != wantAnalysis {
				t.Fatalf("source = %+v", source)
			}
			if !equalDependencies(source.Dependencies, test.want) {
				t.Fatalf("dependencies = %#v, want %#v", source.Dependencies, test.want)
			}
		})
	}
}

func TestElixirMixRequiresMixProject(t *testing.T) {
	parser, err := newElixirMixParser(elixirMixMatcherConfig{})
	if err != nil {
		t.Fatalf("newElixirMixParser: %v", err)
	}
	result, err := parser.Analyze("mix.exs", []byte("defp deps do\n  [{:not_a_project, \"1.0\"}]\nend\n"))
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	if result.Recognized {
		t.Fatalf("result = %+v", result)
	}
}

func TestElixirMixSourceOptions(t *testing.T) {
	for _, test := range []struct {
		declaration string
		origin      OriginKind
		attributes  map[string]string
		scope       DependencyScope
	}{
		{`{:plug, git: "https://example.org/plug.git", branch: "main", only: :test}`, OriginGit, map[string]string{"source_url": "https://example.org/plug.git", "source_ref": "main", "source_ref_kind": "branch"}, ScopeTest},
		{`{:plug, "~> 1.0", [git: "https://example.org/plug.git", tag: "v1"]}`, OriginGit, map[string]string{"source_url": "https://example.org/plug.git", "source_ref": "v1", "source_ref_kind": "tag"}, ScopeRuntime},
		{`{:plug, [path: "../plug", only: :dev]}`, OriginPath, map[string]string{"path": "../plug"}, ScopeDevelopment},
		{`{:plug, path: "../plug"}`, OriginPath, map[string]string{"path": "../plug"}, ScopeRuntime},
		{`{:plug, "~> 1.0", other: [path: "../unrelated"]}`, OriginRegistry, nil, ScopeRuntime},
	} {
		t.Run(test.declaration, func(t *testing.T) {
			result, err := (elixirMixParser{}).Analyze("mix.exs", []byte("use Mix.Project\ndefp deps do\n["+test.declaration+"]\nend"))
			if err != nil {
				t.Fatal(err)
			}
			if len(result.Dependencies) != 1 {
				t.Fatalf("result = %+v", result)
			}
			got := result.Dependencies[0]
			want := got
			want.OriginKind, want.Attributes, want.Scope = test.origin, test.attributes, test.scope
			if !equalDependencies([]DependencyReference{got}, []DependencyReference{want}) {
				t.Fatalf("dependency = %#v, want %#v", got, want)
			}
		})
	}
}

func TestElixirMixInlineProjectDependencies(t *testing.T) {
	for _, body := range []string{
		`def project do
[app: :app, deps: [{:plug, "~> 1.0"}, {:ex_doc, "~> 0.34", only: :dev}], aliases: [deps: [{:ignored, "1"}]]]
end`,
		`def project(), do: [app: :app, deps: [{:plug, "~> 1.0"}, {:ex_doc, "~> 0.34", only: :dev}]]`,
	} {
		result, err := (elixirMixParser{}).Analyze("mix.exs", []byte("use Mix.Project\n"+body+"\ndef other do\n[deps: [{:unrelated, \"1\"}]]\nend"))
		if err != nil {
			t.Fatal(err)
		}
		want := []DependencyReference{
			{Raw: "ex_doc@~> 0.34", Name: "ex_doc", VersionConstraint: "~> 0.34", SourceGroup: "deps", OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeDevelopment},
			{Raw: "plug@~> 1.0", Name: "plug", VersionConstraint: "~> 1.0", SourceGroup: "deps", OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeRuntime},
		}
		if !equalDependencies(result.Dependencies, want) {
			t.Fatalf("dependencies = %#v, want %#v", result.Dependencies, want)
		}
	}
}

func TestElixirMixDoesNotReadOtherDepsKeywords(t *testing.T) {
	result, err := (elixirMixParser{}).Analyze("mix.exs", []byte(`use Mix.Project
 def project do
 [aliases: [deps: [{:ignored, "1"}]]]
 end
 def other, do: [deps: [{:unrelated, "1"}]]
`))
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Dependencies) != 0 {
		t.Fatalf("dependencies = %#v", result.Dependencies)
	}
}

func TestElixirMixGitHubUmbrellaAndHexAlias(t *testing.T) {
	result, err := (elixirMixParser{}).Analyze("mix.exs", []byte(`use Mix.Project
 def project do
 [deps: [
 {:plug, github: "elixir-plug/plug", tag: "v1.16.0"},
 {:sibling, in_umbrella: true},
 {:my_app, "~> 1.0", hex: :actual_package}
 ]]
 end`))
	if err != nil {
		t.Fatal(err)
	}
	want := []DependencyReference{
		{Raw: "my_app@~> 1.0", Name: "actual_package", VersionConstraint: "~> 1.0", SourceGroup: "deps", OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeRuntime},
		{Raw: "plug", Name: "plug", SourceGroup: "deps", OriginKind: OriginGit, Relationship: RelationshipDirect, Scope: ScopeRuntime, Attributes: map[string]string{"source_url": "https://github.com/elixir-plug/plug.git", "source_ref": "v1.16.0", "source_ref_kind": "tag"}},
		{Raw: "sibling", Name: "sibling", SourceGroup: "deps", OriginKind: OriginPath, Relationship: RelationshipDirect, Scope: ScopeRuntime, Attributes: map[string]string{"path": "../sibling"}},
	}
	if !equalDependencies(result.Dependencies, want) {
		t.Fatalf("dependencies = %#v, want %#v", result.Dependencies, want)
	}
}
