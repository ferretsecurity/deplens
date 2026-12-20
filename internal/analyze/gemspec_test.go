package analyze

import (
	"path/filepath"
	"testing"
)

func TestGemspecFixtures(t *testing.T) {
	tests := []struct {
		name        string
		fixture     string
		analysis    SourceAnalysis
		want        []DependencyReference
		diagnostics int
	}{
		{
			name:        "legacy dynamic declarations",
			fixture:     "gemspec-yaml-driven/lang.gemspec",
			analysis:    SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionUnsupported},
			want:        []DependencyReference{},
			diagnostics: 1,
		},
		{
			name:        "YAML-driven declarations",
			fixture:     "gemspec-yaml-loop/example.gemspec",
			analysis:    SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionUnsupported},
			want:        []DependencyReference{},
			diagnostics: 1,
		},
		{
			name:     "static and dynamic declarations",
			fixture:  "gemspec-mixed/example.gemspec",
			analysis: SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionPartial},
			want: []DependencyReference{
				{PackageType: "gem", Raw: "shared-library", Name: "shared-library", SourceGroup: "dependencies", OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeRuntime},
			},
			diagnostics: 1,
		},
		{
			name:     "file-derived versions",
			fixture:  "gemspec-file-derived-version/example.gemspec",
			analysis: SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionPartial},
			want: []DependencyReference{
				{PackageType: "gem", Raw: "framework-core", Name: "framework-core", SourceGroup: "dependencies", OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeRuntime},
				{PackageType: "gem", Raw: "request-router@>= 1.8.5", Name: "request-router", VersionConstraint: ">= 1.8.5", VERS: "vers:gem/>=1.8.5", SourceGroup: "dependencies", OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeRuntime},
			},
			diagnostics: 1,
		},
		{
			name:     "environment-derived versions",
			fixture:  "gemspec-environment-derived-version/example.gemspec",
			analysis: SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionPartial},
			want: []DependencyReference{
				{PackageType: "gem", Raw: "http-client", Name: "http-client", SourceGroup: "dependencies", OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeRuntime},
			},
			diagnostics: 1,
		},
		{
			name:        "metadata only",
			fixture:     "gemspec-metadata-only/flags2env.gemspec",
			analysis:    SourceAnalysis{Presence: PresenceAbsent, Extraction: ExtractionComplete},
			want:        []DependencyReference{},
			diagnostics: 0,
		},
		{
			name:     "runtime and development dependencies",
			fixture:  "gemspec-runtime-and-development/solana-pay-kit.gemspec",
			analysis: SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete},
			want: []DependencyReference{
				{PackageType: "gem", Raw: "rack@~> 3.1", Name: "rack", VersionConstraint: "~> 3.1", VERS: "vers:gem/>=3.1|<4", SourceGroup: "dependencies", OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeRuntime},
				{PackageType: "gem", Raw: "rake@~> 13.2", Name: "rake", VersionConstraint: "~> 13.2", VERS: "vers:gem/>=13.2|<14", SourceGroup: "development_dependencies", OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeDevelopment},
			},
			diagnostics: 0,
		},
	}

	ruleset := mustLoadDefaultRules(t)
	root := filepath.Join("..", "..", "testdata", "ruby")
	result, err := Scan(root, nil, ruleset)
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			source := sourceForPath(t, result, test.fixture)
			if source.Detector != "ruby-gemspec" || source.Analysis != test.analysis {
				t.Fatalf("source = %+v", source)
			}
			if !equalDependencies(source.Dependencies, test.want) {
				t.Fatalf("dependencies = %#v, want %#v", source.Dependencies, test.want)
			}
			if len(source.Diagnostics) != test.diagnostics {
				t.Fatalf("diagnostics = %+v, want %d", source.Diagnostics, test.diagnostics)
			}
			if test.diagnostics > 0 && source.Diagnostics[0].Code != incompleteExtractionCode {
				t.Fatalf("incomplete extraction diagnostics = %+v", source.Diagnostics)
			}
		})
	}
}

func TestGemspecOpaqueExpressions(t *testing.T) {
	for _, expression := range []string{
		"`echo foo/*\ns.add_dependency 'fake'\n`",
		"%W[/*file [nested]\ns.add_dependency 'fake'\n]",
		"%x{echo /*\ns.add_dependency 'fake'\n}",
		"<<~'TEXT'\ns.add_dependency 'fake'\nTEXT",
		"nil\n=begin\ns.add_dependency 'fake'\n=end",
	} {
		source := "s.files = " + expression + "\ns.add_dependency %q<real>\ns.add_dependency %q<prefix> + suffix"
		result, err := (gemspecParser{}).Analyze("example.gemspec", []byte(source))
		if err != nil || result.Analysis.Extraction != ExtractionPartial || len(result.Dependencies) != 1 || result.Dependencies[0].Name != "real" {
			t.Fatalf("%q: %+v, %v", expression, result, err)
		}
	}
}

func TestGemspecUnclosedLiteral(t *testing.T) {
	for _, source := range []string{"s.files = `bad", "s.files = %w[bad", "s.description = <<~TEXT\nbad", "=begin\nbad"} {
		if _, err := (gemspecParser{}).Analyze("example.gemspec", []byte(source)); err == nil {
			t.Errorf("accepted %q", source)
		}
	}
}

func TestScanGemspecGlobs(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "ruby", "gemspec-globs"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "example.gemspec")
	if s.Analysis.Extraction != ExtractionComplete || len(s.Dependencies) != 2 {
		t.Fatalf("unexpected source %+v", s)
	}
	rack := dependencyByName(t, s.Dependencies, "rack")
	rake := dependencyByName(t, s.Dependencies, "rake")
	if rack.Scope != ScopeRuntime || rack.VersionConstraint != "~> 3" || rake.Scope != ScopeDevelopment || rake.VersionConstraint != ">= 13" {
		t.Fatalf("unexpected dependencies %+v", s.Dependencies)
	}
}
