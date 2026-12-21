package analyze

import (
	"path/filepath"
	"testing"
)

func TestClojureDepsEDNFixturesExtractDependencies(t *testing.T) {
	tests := []struct {
		name     string
		fixture  string
		analysis SourceAnalysis
		want     []DependencyReference
	}{
		{
			name:     "paths without dependencies",
			fixture:  "deps-edn-paths-only",
			analysis: SourceAnalysis{Presence: PresenceAbsent, Extraction: ExtractionComplete},
			want:     []DependencyReference{},
		},
		{
			name:     "main and alias dependencies",
			fixture:  "deps-edn-main-and-aliases",
			analysis: SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete},
			want: []DependencyReference{
				{PackageType: "maven", Raw: "tools/build@v0.10.7", Name: "tools/build", SourceGroup: "aliases.build.deps", OriginKind: OriginGit, Relationship: RelationshipDirect, Scope: ScopeBuild, Attributes: map[string]string{"source_ref": "573711e", "source_ref_kind": "revision", "source_tag": "v0.10.7"}},
				{PackageType: "maven", Raw: "org.clojure/test.check@1.1.3", Name: "org.clojure/test.check", VersionConstraint: "[1.1.3]", VERS: "vers:maven/1.1.3", SourceGroup: "aliases.test.extra-deps", OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeTest},
				{PackageType: "maven", Raw: "org.clojure/clojure@1.12.4", Name: "org.clojure/clojure", VersionConstraint: "[1.12.4]", VERS: "vers:maven/1.12.4", SourceGroup: "deps", OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeRuntime},
				{PackageType: "maven", Raw: "ring/ring-core@1.15.3", Name: "ring/ring-core", VersionConstraint: "[1.15.3]", VERS: "vers:maven/1.15.3", SourceGroup: "deps", OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeRuntime},
			},
		},
		{
			name:     "alias dependency coordinate kinds",
			fixture:  "deps-edn-alias-coordinate-kinds",
			analysis: SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete},
			want: []DependencyReference{
				{PackageType: "maven", Raw: "tools/build@v0.9.6", Name: "tools/build", SourceGroup: "aliases.build.deps", OriginKind: OriginGit, Relationship: RelationshipDirect, Scope: ScopeBuild, Attributes: map[string]string{"source_ref": "8e78bcc", "source_ref_kind": "revision", "source_tag": "v0.9.6"}},
				{PackageType: "maven", Raw: "deploy/tool@0.1.5", Name: "deploy/tool", VersionConstraint: "[0.1.5]", VERS: "vers:maven/0.1.5", SourceGroup: "aliases.deploy.replace-deps", OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeBuild},
				{PackageType: "maven", Raw: "org.clojure/clojure@1.11.4", Name: "org.clojure/clojure", VersionConstraint: "[1.11.4]", VERS: "vers:maven/1.11.4", SourceGroup: "aliases.dev.extra-deps", OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeDevelopment},
				{PackageType: "maven", Raw: "logback/classic@1.1.3", Name: "logback/classic", VersionConstraint: "[1.1.3]", VERS: "vers:maven/1.1.3", SourceGroup: "aliases.test.extra-deps", OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeTest},
				{PackageType: "maven", Raw: "test/runner@https://example.test/runner.git", Name: "test/runner", SourceGroup: "aliases.test.extra-deps", OriginKind: OriginGit, Relationship: RelationshipDirect, Scope: ScopeTest, Attributes: map[string]string{"source_url": "https://example.test/runner.git", "source_ref": "209b645", "source_ref_kind": "revision"}},
			},
		},
	}

	ruleset := mustLoadDefaultRules(t)
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			result, err := Scan(filepath.Join("..", "..", "testdata", "clojure", test.fixture), nil, ruleset)
			if err != nil {
				t.Fatalf("Scan: %v", err)
			}
			source := sourceForPath(t, result, "deps.edn")
			if source.Detector != "clojure-deps-edn" || source.Analysis != test.analysis {
				t.Fatalf("source = %+v", source)
			}
			if !equalDependencies(source.Dependencies, test.want) {
				t.Fatalf("dependencies = %#v, want %#v", source.Dependencies, test.want)
			}
		})
	}
}

func TestClojureDepsEDNRejectsMalformedEDN(t *testing.T) {
	parser, err := newClojureDepsEDNParser(clojureDepsEDNMatcherConfig{})
	if err != nil {
		t.Fatalf("newClojureDepsEDNParser: %v", err)
	}
	if _, err := parser.Analyze("deps.edn", []byte(`{:deps {example/lib {:mvn/version "1.2.3"}}`)); err == nil {
		t.Fatal("expected malformed deps.edn error")
	}
}

func TestClojureDepsEDNExtractsLegacyGitSHA(t *testing.T) {
	parser, err := newClojureDepsEDNParser(clojureDepsEDNMatcherConfig{})
	if err != nil {
		t.Fatalf("newClojureDepsEDNParser: %v", err)
	}

	result, err := parser.Analyze("deps.edn", []byte(`{:aliases {:test {:extra-deps {example/tool {:git/url "https://example.test/tool.git" :sha "abc123"}}}}}`))
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	want := []DependencyReference{
		{Raw: "example/tool@https://example.test/tool.git", Name: "example/tool", SourceGroup: "aliases.test.extra-deps", OriginKind: OriginGit, Relationship: RelationshipDirect, Scope: ScopeTest, Attributes: map[string]string{"source_url": "https://example.test/tool.git", "source_ref": "abc123", "source_ref_kind": "revision"}},
	}
	if result.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete}) || !equalDependencies(result.Dependencies, want) {
		t.Fatalf("result = %+v, want dependencies %#v", result, want)
	}
}

func TestClojureDepsEDNAcceptsLiteralNewlinesInStrings(t *testing.T) {
	forms, err := parseClojureForms([]byte("\"first\nsecond\""))
	if err != nil {
		t.Fatalf("parseClojureForms: %v", err)
	}
	if len(forms) != 1 || clojureNodeValue(forms[0]) != "first\nsecond" {
		t.Fatalf("forms = %#v", forms)
	}
}

func TestClojureMetadataForms(t *testing.T) {
	forms, err := parseClojureForms([]byte(`[^:private ^{:tag String} name #_^:skip [discarded] ^:keep #_ignored [kept]]`))
	if err != nil || len(forms) != 1 || len(forms[0].children) != 2 {
		t.Fatalf("forms=%+v err=%v", forms, err)
	}
	items := forms[0].children
	if clojureNodeValue(items[0]) != "name" || items[1].kind != clojureVector || len(items[1].children) != 1 || clojureNodeValue(items[1].children[0]) != "kept" {
		t.Fatalf("items=%+v", items)
	}
	for _, bad := range []string{"^", "^:tag", "[^:tag]", "^[:invalid] x", "^{:key} x"} {
		if _, err := parseClojureForms([]byte(bad)); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestClojureMetadataDoesNotDeclareDependencies(t *testing.T) {
	result, err := (clojureDepsEDNParser{}).Analyze("deps.edn", []byte(`^{:deps {hidden/lib {:mvn/version "9"}}} {:deps {real/lib ^{:mvn/version "8"} {:mvn/version ~computed}}}`))
	if err != nil || len(result.Dependencies) != 0 || result.Analysis.Extraction != ExtractionUnsupported {
		t.Fatalf("%+v %v", result, err)
	}
}

func TestScanClojureDepsEDNMetadata(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "clojure", "deps-edn-metadata"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "deps.edn")
	want := map[string]string{"example/core": "[1.2.3]", "example/util": "[4.5.6]", "example/test": "[7.0]"}
	if s.Analysis.Extraction != ExtractionComplete {
		t.Fatalf("%+v", s)
	}
	for _, d := range s.Dependencies {
		if v, ok := want[d.Name]; !ok || v != d.VersionConstraint {
			t.Fatalf("%+v", d)
		}
		delete(want, d.Name)
	}
	if len(want) != 0 {
		t.Fatal(want)
	}
}

func TestBabashkaTaskDependencies(t *testing.T) {
	input := []byte(`{:tasks {:init {:extra-deps {fake/init {:mvn/version "1"}}}
                      run (println {:extra-deps {fake/code {:mvn/version "1"}}})
                      check {:extra-deps {#_ignored/name #_{:mvn/version "1"}
                                          example/tool {:local/root "../tool"}}}}
           :aliases {:test {:extra-deps {example/test {:mvn/version "2"}}}}}`)
	parser := clojureDepsEDNParser{}
	for path, want := range map[string]string{"sub/bb.edn": "example/tool", "deps.edn": "example/test"} {
		got, err := parser.Analyze(path, input)
		if err != nil || len(got.Dependencies) != 1 || got.Dependencies[0].Name != want {
			t.Fatal(path, got, err)
		}
	}
	for _, raw := range []string{`{:tasks []}`, `{:tasks {build {:extra-deps}}}`, `{:tasks {build {:extra-deps []}}}`} {
		got, err := parser.Analyze("bb.edn", []byte(raw))
		if err != nil || len(got.Dependencies) != 0 || got.Analysis.Extraction != ExtractionUnsupported {
			t.Fatal(raw, got, err)
		}
	}
}

func TestClojureDepsEDNAliasConstraints(t *testing.T) {
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "deps.edn"), `{:deps {org.clojure/clojure {:mvn/version "1.12.0"}} :aliases {:test {:override-deps {org.clojure/clojure {:mvn/version "1.11.1"}} :default-deps {org.clojure/data.json {:mvn/version "2.5.0"}} :extra-deps {test/runner {:mvn/version "1.0"}}}}}`)
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	source := sourceForPath(t, result, "deps.edn")
	if source.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete}) || len(source.Dependencies) != 4 {
		t.Fatalf("source = %+v", source)
	}
	want := []DependencyReference{
		{PackageType: "maven", Raw: "org.clojure/data.json@2.5.0", Name: "org.clojure/data.json", VersionConstraint: "[2.5.0]", VERS: "vers:maven/2.5.0", SourceGroup: "aliases.test.default-deps", OriginKind: OriginRegistry, Relationship: RelationshipInconclusive, Scope: ScopeTest},
		{PackageType: "maven", Raw: "test/runner@1.0", Name: "test/runner", VersionConstraint: "[1.0]", VERS: "vers:maven/1.0", SourceGroup: "aliases.test.extra-deps", OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeTest},
		{PackageType: "maven", Raw: "org.clojure/clojure@1.11.1", Name: "org.clojure/clojure", VersionConstraint: "[1.11.1]", VERS: "vers:maven/1.11.1", SourceGroup: "aliases.test.override-deps", OriginKind: OriginRegistry, Relationship: RelationshipInconclusive, Scope: ScopeTest},
		{PackageType: "maven", Raw: "org.clojure/clojure@1.12.0", Name: "org.clojure/clojure", VersionConstraint: "[1.12.0]", VERS: "vers:maven/1.12.0", SourceGroup: "deps", OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeRuntime},
	}
	if !equalDependencies(source.Dependencies, want) {
		t.Fatalf("dependencies = %#v, want %#v", source.Dependencies, want)
	}
}

func TestClojureDepsEDNMalformedAliasConstraint(t *testing.T) {
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "deps.edn"), `{:aliases {:dev {:default-deps [not-a-map]}}}`)
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	source := sourceForPath(t, result, "deps.edn")
	if source.Analysis.Extraction != ExtractionUnsupported || len(source.Diagnostics) == 0 {
		t.Fatalf("source = %+v", source)
	}
}
