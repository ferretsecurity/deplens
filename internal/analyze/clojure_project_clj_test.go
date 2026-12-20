package analyze

import (
	"path/filepath"
	"testing"
)

func TestClojureProjectCLJFixturesExtractDependencies(t *testing.T) {
	tests := []struct {
		name    string
		fixture string
		want    []DependencyReference
	}{
		{
			name:    "root dependencies",
			fixture: "project-clj-root-dependencies",
			want: []DependencyReference{
				{PackageType: "maven", Raw: "example/core@1.2.3", Name: "example/core", VersionConstraint: "[1.2.3]", VERS: "vers:maven/1.2.3", SourceGroup: "dependencies", OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeRuntime},
				{PackageType: "maven", Raw: "example/web@2.3.4", Name: "example/web", VersionConstraint: "[2.3.4]", VERS: "vers:maven/2.3.4", SourceGroup: "dependencies", OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeRuntime},
			},
		},
		{
			name:    "profile dependencies and root plugin",
			fixture: "project-clj-profile-dependencies",
			want: []DependencyReference{
				{PackageType: "maven", Raw: "example/release@3.0.0", Name: "example/release", VersionConstraint: "[3.0.0]", VERS: "vers:maven/3.0.0", SourceGroup: "plugins", OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeBuild},
				{PackageType: "maven", Raw: "example/repl@2.0.0", Name: "example/repl", VersionConstraint: "[2.0.0]", VERS: "vers:maven/2.0.0", SourceGroup: "profiles.dev.dependencies", OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeDevelopment},
				{PackageType: "maven", Raw: "example/api@1.0.0", Name: "example/api", VersionConstraint: "[1.0.0]", VERS: "vers:maven/1.0.0", SourceGroup: "profiles.provided.dependencies", OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeBuild},
				{PackageType: "maven", Raw: "example/worker@3.0.0", Name: "example/worker", VersionConstraint: "[3.0.0]", VERS: "vers:maven/3.0.0", SourceGroup: "profiles.repl.dependencies", OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeRuntime},
			},
		},
		{
			name:    "profile plugins and root dependencies",
			fixture: "project-clj-profile-plugins",
			want: []DependencyReference{
				{PackageType: "maven", Raw: "example/base@6.0.0", Name: "example/base", VersionConstraint: "[6.0.0]", VERS: "vers:maven/6.0.0", SourceGroup: "dependencies", OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeRuntime},
				{PackageType: "maven", Raw: "example/chart@5.0.0", Name: "example/chart", VersionConstraint: "[5.0.0]", VERS: "vers:maven/5.0.0", SourceGroup: "profiles.dev.dependencies", OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeDevelopment},
				{PackageType: "maven", Raw: "example/linter@4.0.0", Name: "example/linter", VersionConstraint: "[4.0.0]", VERS: "vers:maven/4.0.0", SourceGroup: "profiles.dev.plugins", OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeBuild},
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
			source := sourceForPath(t, result, "project.clj")
			if source.Detector != "clojure-project-clj" || source.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete}) {
				t.Fatalf("source = %+v", source)
			}
			if !equalDependencies(source.Dependencies, test.want) {
				t.Fatalf("dependencies = %#v, want %#v", source.Dependencies, test.want)
			}
		})
	}
}

func TestClojureProjectCLJWithoutDependenciesIsAbsent(t *testing.T) {
	parser, err := newClojureProjectCLJParser(clojureProjectCLJMatcherConfig{})
	if err != nil {
		t.Fatalf("newClojureProjectCLJParser: %v", err)
	}
	result, err := parser.Analyze("project.clj", []byte(`(defproject example/empty "0.1.0" :description "no dependencies")`))
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	if result.Analysis != (SourceAnalysis{Presence: PresenceAbsent, Extraction: ExtractionComplete}) || len(result.Dependencies) != 0 {
		t.Fatalf("result = %+v", result)
	}
}

func TestClojureRegexAndDiscard(t *testing.T) {
	forms, err := parseClojureForms([]byte(`#_#_[ignored] [also-ignored] [#"\d+\s+\"[];{}" #_#"x" kept]`))
	if err != nil || len(forms) != 1 || len(forms[0].children) != 2 || forms[0].children[0].kind != clojureRegex || clojureNodeValue(forms[0].children[1]) != "kept" {
		t.Fatalf("forms=%+v err=%v", forms, err)
	}
	for _, bad := range []string{`#"unfinished`, `"\d"`, `[#_]`, `#_#_foo`} {
		if _, err := parseClojureForms([]byte(bad)); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestScanClojureProjectRegex(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "clojure", "project-clj-regex"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "project.clj")
	want := map[string]string{"example/core": "[1.2.3]", "example/build": "[2.0]"}
	if len(s.Dependencies) != 2 || s.Analysis.Extraction != ExtractionComplete {
		t.Fatalf("%+v", s)
	}
	for _, d := range s.Dependencies {
		if v, ok := want[d.Name]; !ok || v != d.VersionConstraint {
			t.Fatalf("%+v", d)
		}
		delete(want, d.Name)
	}
}

func TestClojureProjectComputedCoordinate(t *testing.T) {
	result, err := (clojureProjectCLJParser{}).Analyze("project.clj", []byte(`(defproject app "1" :dependencies [[org/core ~tool-version] [~computed-name "2"]])`))
	if err != nil || result.Analysis.Extraction != ExtractionPartial || len(result.Dependencies) != 1 || result.Dependencies[0].Name != "org/core" || result.Dependencies[0].VersionConstraint != "" {
		t.Fatalf("%+v %v", result, err)
	}
}

func TestClojureProjectAnnotatedProfile(t *testing.T) {
	input := []byte(`(defproject app "1" :profiles {:dev ^:replace {:dependencies ^:prepend [[example/dev "2"]]}})`)
	result, err := (clojureProjectCLJParser{}).Analyze("project.clj", input)
	if err != nil || len(result.Dependencies) != 1 {
		t.Fatal(result, err)
	}
	d := result.Dependencies[0]
	if d.Name != "example/dev" || d.Scope != ScopeDevelopment || d.SourceGroup != "profiles.dev.dependencies" {
		t.Fatal(d)
	}
}
