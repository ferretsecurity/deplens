package analyze

import (
	"reflect"
	"strings"
	"testing"
)

func TestPackageJSONExtractsGroupsAliasesAndOrigins(t *testing.T) {
	parser, err := newPackageJSONParser(packageJSONMatcherConfig{})
	if err != nil {
		t.Fatalf("newPackageJSONParser failed: %v", err)
	}
	result, err := parser.Analyze("package.json", []byte(`{
  "packageManager": "pnpm@10.12.0",
  "workspaces": ["apps/*", "packages/*"],
  "dependencies": {
    "@acme/ui": "workspace:^",
    "local-plugin": "file:../local-plugin",
    "react": "^19.0.0",
    "server": "npm:@acme/server@^3.2.0",
    "theme": "https://packages.example.com/theme.tgz",
    "toolkit": "github:acme/toolkit#v2.4.0"
  },
  "devDependencies": {"react": "^18.0.0", "typescript": "~5.8.0"},
  "peerDependencies": {"loose-peer": "^1.0.0", "react-dom": "^19.0.0"},
  "peerDependenciesMeta": {"loose-peer": "invalid", "react-dom": {"optional": true}},
  "optionalDependencies": {"fsevents": "^2.3.3"}
}`))
	if err != nil {
		t.Fatalf("Analyze failed: %v", err)
	}
	if result.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete}) {
		t.Fatalf("unexpected analysis: %+v", result.Analysis)
	}

	want := []DependencyReference{
		{Raw: "@acme/ui@workspace:^", Name: "@acme/ui", VersionConstraint: "^", SourceGroup: "dependencies", OriginKind: OriginWorkspace, Relationship: RelationshipDirect, Scope: ScopeRuntime},
		{Raw: "local-plugin@file:../local-plugin", Name: "local-plugin", SourceGroup: "dependencies", OriginKind: OriginPath, Relationship: RelationshipDirect, Scope: ScopeRuntime, Attributes: map[string]string{"path": "../local-plugin", "protocol": "file"}},
		{Raw: "react@^19.0.0", Name: "react", VersionConstraint: "^19.0.0", SourceGroup: "dependencies", OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeRuntime},
		{Raw: "server@npm:@acme/server@^3.2.0", Name: "@acme/server", VersionConstraint: "^3.2.0", SourceGroup: "dependencies", OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeRuntime, Attributes: map[string]string{"declared_name": "server"}},
		{Raw: "theme@https://packages.example.com/theme.tgz", Name: "theme", SourceGroup: "dependencies", OriginKind: OriginURL, Relationship: RelationshipDirect, Scope: ScopeRuntime, Attributes: map[string]string{"source_url": "https://packages.example.com/theme.tgz"}},
		{Raw: "toolkit@github:acme/toolkit#v2.4.0", Name: "toolkit", SourceGroup: "dependencies", OriginKind: OriginGit, Relationship: RelationshipDirect, Scope: ScopeRuntime, Attributes: map[string]string{"source_ref": "v2.4.0", "source_url": "github:acme/toolkit"}},
		{Raw: "react@^18.0.0", Name: "react", VersionConstraint: "^18.0.0", SourceGroup: "devDependencies", OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeDevelopment},
		{Raw: "typescript@~5.8.0", Name: "typescript", VersionConstraint: "~5.8.0", SourceGroup: "devDependencies", OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeDevelopment},
		{Raw: "loose-peer@^1.0.0", Name: "loose-peer", VersionConstraint: "^1.0.0", SourceGroup: "peerDependencies", OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeRuntime},
		{Raw: "react-dom@^19.0.0", Name: "react-dom", VersionConstraint: "^19.0.0", SourceGroup: "peerDependencies", OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeOptional},
		{Raw: "fsevents@^2.3.3", Name: "fsevents", VersionConstraint: "^2.3.3", SourceGroup: "optionalDependencies", OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeOptional},
		{Raw: "pnpm@10.12.0", Name: "pnpm", PackageType: "generic", VersionConstraint: "10.12.0", SourceGroup: "packageManager", Scope: ScopeBuild, Relationship: RelationshipDirect},
	}
	if !reflect.DeepEqual(result.Dependencies, want) {
		t.Fatalf("dependencies mismatch:\n got: %#v\nwant: %#v", result.Dependencies, want)
	}
}

func TestPackageJSONReportsPartialExtraction(t *testing.T) {
	parser, _ := newPackageJSONParser(packageJSONMatcherConfig{})
	result, err := parser.Analyze("package.json", []byte(`{
  "dependencies": {
    "react": "^19.0.0",
    "broken": {"version": "1.0.0"}
  },
  "devDependencies": "typescript"
}`))
	if err != nil {
		t.Fatalf("Analyze failed: %v", err)
	}
	if result.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionPartial}) {
		t.Fatalf("unexpected analysis: %+v", result.Analysis)
	}
	if len(result.Dependencies) != 1 || result.Dependencies[0].Raw != "react@^19.0.0" {
		t.Fatalf("unexpected dependencies: %+v", result.Dependencies)
	}
	gotMessages := []string{result.Diagnostics[0].Message, result.Diagnostics[1].Message}
	wantMessages := []string{
		"dependencies.broken: expected a string dependency specifier",
		"devDependencies: expected an object of dependency specifiers",
	}
	if !reflect.DeepEqual(gotMessages, wantMessages) {
		t.Fatalf("diagnostics mismatch: got %q want %q", gotMessages, wantMessages)
	}
}

func TestPackageJSONHandlesEmptyMalformedAndUnknownSpecifiers(t *testing.T) {
	parser, _ := newPackageJSONParser(packageJSONMatcherConfig{})
	tests := []struct {
		name       string
		content    string
		analysis   SourceAnalysis
		dependency *DependencyReference
	}{
		{
			name:     "empty",
			content:  `{"dependencies":{},"devDependencies":null,"workspaces":["packages/*"]}`,
			analysis: SourceAnalysis{Presence: PresenceAbsent, Extraction: ExtractionComplete},
		},
		{
			name:     "malformed only",
			content:  `{"dependencies":{"broken":42}}`,
			analysis: SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionUnsupported},
		},
		{
			name:     "empty dependency name",
			content:  `{"dependencies":{"":"^1.0.0"}}`,
			analysis: SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionUnsupported},
		},
		{
			name:       "empty registry specifier",
			content:    `{"dependencies":{"left-pad":""}}`,
			analysis:   SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete},
			dependency: &DependencyReference{Raw: "left-pad@", Name: "left-pad", VersionConstraint: "*", SourceGroup: "dependencies", OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeRuntime},
		},
		{
			name:     "exact registry version",
			content:  `{"dependencies":{"exact":"1.2.3"}}`,
			analysis: SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete},
			dependency: &DependencyReference{
				Raw: "exact@1.2.3", Name: "exact", VersionConstraint: "1.2.3", SourceGroup: "dependencies",
				OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeRuntime,
			},
		},
		{
			name:     "registry tag",
			content:  `{"dependencies":{"tagged":"latest"}}`,
			analysis: SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete},
			dependency: &DependencyReference{
				Raw: "tagged@latest", Name: "tagged", VersionConstraint: "latest", SourceGroup: "dependencies",
				OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeRuntime,
			},
		},
		{
			name:     "unknown protocol",
			content:  `{"dependencies":{"catalogued":"catalog:frontend"}}`,
			analysis: SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete},
			dependency: &DependencyReference{
				Raw: "catalogued@catalog:frontend", Name: "catalogued",
				SourceGroup: "dependencies", Relationship: RelationshipDirect, Scope: ScopeRuntime,
			},
		},
		{
			name:     "relative path",
			content:  `{"dependencies":{"local":"../local-package"}}`,
			analysis: SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete},
			dependency: &DependencyReference{
				Raw: "local@../local-package", Name: "local", SourceGroup: "dependencies",
				OriginKind: OriginPath, Relationship: RelationshipDirect, Scope: ScopeRuntime,
				Attributes: map[string]string{"path": "../local-package"},
			},
		},
		{
			name:     "hosted Git shorthand",
			content:  `{"dependencies":{"hosted":"owner/repository#v1"}}`,
			analysis: SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete},
			dependency: &DependencyReference{
				Raw: "hosted@owner/repository#v1", Name: "hosted", SourceGroup: "dependencies",
				OriginKind: OriginGit, Relationship: RelationshipDirect, Scope: ScopeRuntime,
				Attributes: map[string]string{"source_ref": "v1", "source_url": "owner/repository"},
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			result, err := parser.Analyze("package.json", []byte(test.content))
			if err != nil {
				t.Fatalf("Analyze failed: %v", err)
			}
			if result.Analysis != test.analysis {
				t.Fatalf("analysis = %+v, want %+v", result.Analysis, test.analysis)
			}
			if test.dependency != nil && (len(result.Dependencies) != 1 || !reflect.DeepEqual(result.Dependencies[0], *test.dependency)) {
				t.Fatalf("dependency = %#v, want %#v", result.Dependencies, *test.dependency)
			}
		})
	}
}

func TestPackageJSONRejectsInvalidJSONAndConfiguration(t *testing.T) {
	parser, _ := newPackageJSONParser(packageJSONMatcherConfig{})
	if _, err := parser.Analyze("package.json", []byte(`{"dependencies":`)); err == nil || !strings.Contains(err.Error(), "parse package.json") {
		t.Fatalf("expected package.json parse error, got %v", err)
	}

	_, err := loadRules("test.yaml", []byte(`rules:
  - id: custom-package
    package-type: npm
    form: manifest
    roles: [declaration, constraint]
    filename-regex: '^package\.custom\.json$'
    analyzer:
      type: package-json
      groups: [dependencies]
`))
	if err == nil || !strings.Contains(err.Error(), "field groups not found") {
		t.Fatalf("expected strict package-json configuration error, got %v", err)
	}
}

func TestPackageJSONOverrideSelectorsAndReplacements(t *testing.T) {
	result, err := (packageJSONParser{}).Analyze("package.json", []byte(`{
		"overrides": {
			"@org/parent@^1": {".": "2", "middle": {"@org/leaf": "npm:@fork/leaf@^3"}},
			"other": "$@org/source",
			"bad": false
		}
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if result.Analysis.Extraction != ExtractionPartial || len(result.Diagnostics) != 1 || !strings.Contains(result.Diagnostics[0].Message, "bad") || len(result.Dependencies) != 3 {
		t.Fatalf("unexpected extraction: %+v", result)
	}
	for _, dep := range result.Dependencies {
		if dep.Relationship != RelationshipInconclusive || dep.SourceGroup != "overrides" || dep.Version != "" {
			t.Fatalf("unexpected override: %+v", dep)
		}
	}
	parent := dependencyByName(t, result.Dependencies, "@org/parent")
	if parent.VersionConstraint != "2" || parent.Attributes["override_path"] != `["@org/parent@^1"]` {
		t.Fatalf("conditional self override: %+v", parent)
	}
	leaf := dependencyByName(t, result.Dependencies, "@fork/leaf")
	if leaf.VersionConstraint != "^3" || leaf.Attributes["declared_name"] != "@org/leaf" || leaf.Attributes["override_path"] != `["@org/parent@^1","middle","@org/leaf"]` {
		t.Fatalf("nested replacement: %+v", leaf)
	}
	ref := dependencyByName(t, result.Dependencies, "other")
	if ref.Attributes["spec_reference"] != "@org/source" || ref.VersionConstraint != "" || ref.VERS != "" {
		t.Fatalf("dependency spec reference: %+v", ref)
	}
}

func TestPackageJSONOverridesKeepSupportedSiblings(t *testing.T) {
	result, err := (packageJSONParser{}).Analyze("package.json", []byte(`{
		"overrides": {
			"@scope/_pkg": "file:../pkg",
			"pkg@not valid": "2",
			"pkg@1@2": "2",
			"bad-alias": "npm:bar@file:../bad",
			"bad-ref": "$",
			"unsupported": "catalog:tools"
		}
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if result.Analysis.Extraction != ExtractionPartial || len(result.Diagnostics) != 5 || len(result.Dependencies) != 1 {
		t.Fatalf("unexpected extraction: %+v", result)
	}
	dep := result.Dependencies[0]
	if dep.Name != "@scope/_pkg" || dep.OriginKind != OriginPath || dep.Attributes["path"] != "../pkg" || dep.VersionConstraint != "" {
		t.Fatalf("path replacement: %+v", dep)
	}
}

func TestPackageJSONRegistryProtocol(t *testing.T) {
	for _, tc := range []struct{ spec, name, constraint string }{
		{"npm:^18.2.0", "ui", "^18.2.0"},
		{"npm:~1.2", "ui", "~1.2"},
		{"npm:>=1 <3", "ui", ">=1 <3"},
		{"npm:*", "ui", "*"},
		{"npm:4.3.2", "ui", "4.3.2"},
		{"npm:@demo/ui@^2", "@demo/ui", "^2"},
		{"npm:other", "other", ""},
		{"npm:2fast", "2fast", ""},
	} {
		d := packageJSONDependency("ui", tc.spec, "dependencies", ScopeRuntime)
		if d.Name != tc.name || d.VersionConstraint != tc.constraint || d.OriginKind != OriginRegistry || d.Raw != "ui@"+tc.spec {
			t.Errorf("%s: %+v", tc.spec, d)
		}
		if (d.Attributes["declared_name"] == "ui") != (tc.name != "ui") {
			t.Errorf("unexpected alias metadata for %s: %+v", tc.spec, d)
		}
	}
}
