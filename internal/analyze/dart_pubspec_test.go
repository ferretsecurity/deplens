package analyze

import (
	"path/filepath"
	"testing"
)

func TestDartPubspecFixturesExtractDependencyReferences(t *testing.T) {
	tests := []struct {
		name    string
		fixture string
		want    []DependencyReference
	}{
		{
			name:    "Flutter SDK and registry dependencies",
			fixture: "pubspec-flutter-sdk-and-registry",
			want: []DependencyReference{
				{PackageType: "pub", Raw: "flutter@sdk:flutter", Name: "flutter", SourceGroup: "dependencies", Relationship: RelationshipDirect, Scope: ScopeRuntime, Attributes: map[string]string{"sdk": "flutter"}},
				{PackageType: "pub", Raw: "route_helper@^1.2.3", Name: "route_helper", VersionConstraint: "^1.2.3", SourceGroup: "dependencies", OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeRuntime},
				{PackageType: "pub", Raw: "flutter_test@sdk:flutter", Name: "flutter_test", SourceGroup: "dev_dependencies", Relationship: RelationshipDirect, Scope: ScopeDevelopment, Attributes: map[string]string{"sdk": "flutter"}},
				{PackageType: "pub", Raw: "lint_rules@^2.0.0", Name: "lint_rules", VersionConstraint: "^2.0.0", SourceGroup: "dev_dependencies", OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeDevelopment},
			},
		},
		{
			name:    "registry dependency groups",
			fixture: "pubspec-registry-groups",
			want: []DependencyReference{
				{PackageType: "pub", Raw: "runtime_alpha@^1.0.0", Name: "runtime_alpha", VersionConstraint: "^1.0.0", SourceGroup: "dependencies", OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeRuntime},
				{PackageType: "pub", Raw: "runtime_beta@^2.0.0", Name: "runtime_beta", VersionConstraint: "^2.0.0", SourceGroup: "dependencies", OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeRuntime},
				{PackageType: "pub", Raw: "test_helper@^3.0.0", Name: "test_helper", VersionConstraint: "^3.0.0", SourceGroup: "dev_dependencies", OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeDevelopment},
			},
		},
		{
			name:    "Flutter SDK and local path dependencies",
			fixture: "pubspec-flutter-sdk-and-path",
			want: []DependencyReference{
				{PackageType: "pub", Raw: "flutter@sdk:flutter", Name: "flutter", SourceGroup: "dependencies", Relationship: RelationshipDirect, Scope: ScopeRuntime, Attributes: map[string]string{"sdk": "flutter"}},
				{PackageType: "pub", Raw: "local_plugin@../plugin", Name: "local_plugin", SourceGroup: "dependencies", OriginKind: OriginPath, Relationship: RelationshipDirect, Scope: ScopeRuntime, Attributes: map[string]string{"path": "../plugin"}},
				{PackageType: "pub", Raw: "flutter_test@sdk:flutter", Name: "flutter_test", SourceGroup: "dev_dependencies", Relationship: RelationshipDirect, Scope: ScopeDevelopment, Attributes: map[string]string{"sdk": "flutter"}},
			},
		},
	}

	ruleset := mustLoadDefaultRules(t)
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			result, err := Scan(filepath.Join("..", "..", "testdata", "dart", tc.fixture), nil, ruleset)
			if err != nil {
				t.Fatalf("Scan: %v", err)
			}
			source := sourceForPath(t, result, "pubspec.yaml")
			if source.Detector != "dart-pubspec" || source.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete}) {
				t.Fatalf("source = %+v", source)
			}
			if !equalDependencies(source.Dependencies, tc.want) {
				t.Fatalf("dependencies = %#v, want %#v", source.Dependencies, tc.want)
			}
		})
	}
}

func TestDartPubspecWithoutDependenciesIsCompleteAndAbsent(t *testing.T) {
	parser, err := newDartPubspecParser(dartPubspecMatcherConfig{})
	if err != nil {
		t.Fatalf("newDartPubspecParser: %v", err)
	}
	result, err := parser.Analyze("pubspec.yaml", []byte("name: app\ndescription: No dependencies\n"))
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	if result.Analysis != (SourceAnalysis{Presence: PresenceAbsent, Extraction: ExtractionComplete}) || len(result.Dependencies) != 0 {
		t.Fatalf("result = %+v", result)
	}
}

func TestDartSDKConstraints(t *testing.T) {
	for _, constraint := range []string{"3.4.1", "^3.13.0-0", ">=2.0.0-dev.68.0 <3.0.0", ">= 3.2.1", ">3.0.0 <=4.0.0+build.2"} {
		got, err := (dartPubspecParser{}).Analyze("pubspec.yaml", []byte("environment:\n  sdk: '"+constraint+"'\n"))
		if err != nil || len(got.Dependencies) != 1 || got.Dependencies[0].VersionConstraint != constraint {
			t.Fatal(constraint, got, err)
		}
	}
	for _, src := range []string{"sdk: 3.4.0", "environment: {flutter: ^3.4.0}", "environment: {sdk: [3.4.0]}", "environment: {sdk: '3.4'}", "environment: {sdk: '${VERSION}'}", "environment: {sdk: '^3.4.0 garbage'}", "metadata: {environment: {sdk: ^3.4.0}}"} {
		got, err := (dartPubspecParser{}).Analyze("pubspec.yaml", []byte(src))
		if err != nil || len(got.Dependencies) != 0 {
			t.Fatal(src, got, err)
		}
	}
}

func TestDartPubspecSourceVersionConstraints(t *testing.T) {
	for _, tc := range []struct{ declaration, version, pattern string }{
		{`{hosted: https://example.org, version: ^1.4.0}`, "^1.4.0", ""},
		{`{hosted: {url: https://example.org, name: actual}, version: ^1.4.0}`, "^1.4.0", ""},
		{`{git: {url: https://example.org/repo.git, tag_pattern: 'v{{version}}'}, version: ^2.0.1}`, "^2.0.1", "v{{version}}"},
		{`{git: {url: https://example.org/repo.git, ref: main}}`, "", ""},
	} {
		got, err := (dartPubspecParser{}).Analyze("pubspec.yaml", []byte("dependencies:\n  pkg: "+tc.declaration))
		if err != nil || len(got.Dependencies) != 1 || got.Analysis.Extraction != ExtractionComplete {
			t.Fatalf("%s: %+v %v", tc.declaration, got, err)
		}
		dep := got.Dependencies[0]
		if dep.VersionConstraint != tc.version || dep.Attributes["tag_pattern"] != tc.pattern {
			t.Fatalf("%s: %+v", tc.declaration, dep)
		}
	}
}

func TestDartPubspecInvalidSourceVersion(t *testing.T) {
	got, err := (dartPubspecParser{}).Analyze("pubspec.yaml", []byte(`dependencies: {pkg: {hosted: https://example.org, version: [1,2]}}`))
	if err != nil || got.Analysis.Extraction == ExtractionComplete || len(got.Dependencies) != 0 {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestDartPubspecDefaultHostedDeclarations(t *testing.T) {
	for _, tc := range []struct {
		name, declaration, constraint string
	}{
		{"empty", "", ""},
		{"null", "null", ""},
		{"empty string", `''`, ""},
		{"empty object", `{}`, ""},
		{"version only", `{version: ^1.9.0}`, "^1.9.0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result, err := (dartPubspecParser{}).Analyze("pubspec.yaml", []byte("dependencies:\n  pkg: "+tc.declaration+"\n"))
			if err != nil {
				t.Fatal(err)
			}
			if result.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete}) || len(result.Dependencies) != 1 {
				t.Fatalf("result = %+v", result)
			}
			wantRaw := "pkg"
			if tc.constraint != "" {
				wantRaw += "@" + tc.constraint
			}
			dependency := result.Dependencies[0]
			if dependency.Name != "pkg" || dependency.Raw != wantRaw || dependency.OriginKind != OriginRegistry || dependency.VersionConstraint != tc.constraint {
				t.Fatalf("dependency = %+v", dependency)
			}
		})
	}
}
