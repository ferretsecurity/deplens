package analyze

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestDefaultRulesScanPackageLockAliases(t *testing.T) {
	ruleset := mustLoadDefaultRules(t)
	fixture, err := os.ReadFile(filepath.Join("..", "..", "testdata", "javascript", "package-lock-v3-aliases", "package-lock.json"))
	if err != nil {
		t.Fatal(err)
	}
	want := []DependencyReference{
		{PackageType: "npm", Raw: "@local/scoped-alias@2.0.0", Name: "@acme/scoped", Version: "2.0.0", SourceGroup: "optionalDependencies", Attributes: map[string]string{"declared_name": "@local/scoped-alias"}},
		{PackageType: "npm", Raw: "@types/node@20.12.7", Name: "@types/node", Version: "20.12.7", SourceGroup: "devDependencies"},
		{PackageType: "npm", Raw: "left-pad@1.3.0", Name: "left-pad", Version: "1.3.0", SourceGroup: "dependencies"},
		{PackageType: "npm", Raw: "parent@1.0.0", Name: "parent", Version: "1.0.0", SourceGroup: "dependencies"},
		{PackageType: "npm", Raw: "nested-color@3.0.3", Name: "kleur", Version: "3.0.3", Attributes: map[string]string{"declared_name": "nested-color"}},
		{PackageType: "npm", Raw: "string-width@5.1.2", Name: "string-width", Version: "5.1.2", SourceGroup: "devDependencies"},
		{PackageType: "npm", Raw: "string-width-cjs@4.2.3", Name: "string-width", Version: "4.2.3", SourceGroup: "dependencies", Attributes: map[string]string{"declared_name": "string-width-cjs"}},
	}

	for _, version := range []int{2, 3} {
		for _, tc := range []struct {
			filename string
			detector DetectorID
		}{
			{filename: "package-lock.json", detector: "js-npm-lock"},
			{filename: "npm-shrinkwrap.json", detector: "js-npm-shrinkwrap"},
		} {
			t.Run(fmt.Sprintf("v%d/%s", version, tc.filename), func(t *testing.T) {
				root := t.TempDir()
				content := strings.Replace(string(fixture), `"lockfileVersion": 3`, fmt.Sprintf(`"lockfileVersion": %d`, version), 1)
				mustWriteFile(t, filepath.Join(root, tc.filename), content)

				result, err := Scan(root, nil, ruleset)
				if err != nil {
					t.Fatalf("Scan failed: %v", err)
				}
				if len(result.Sources) != 1 {
					t.Fatalf("expected one dependency source, got %+v", result.Sources)
				}
				source := result.Sources[0]
				if source.Path != tc.filename || source.Detector != tc.detector {
					t.Fatalf("unexpected dependency source: %+v", source)
				}
				if source.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete}) {
					t.Fatalf("unexpected analysis: %+v", source.Analysis)
				}
				if len(source.Diagnostics) != 0 {
					t.Fatalf("unexpected diagnostics: %+v", source.Diagnostics)
				}
				if !reflect.DeepEqual(source.Dependencies, want) {
					t.Fatalf("dependencies mismatch:\n got: %+v\nwant: %+v", source.Dependencies, want)
				}
			})
		}
	}
}

func TestDefaultRulesScanNestedNPMLockDependencies(t *testing.T) {
	ruleset := mustLoadDefaultRules(t)
	fixture, err := os.ReadFile(filepath.Join("..", "..", "testdata", "javascript", "npm-shrinkwrap-legacy", "npm-shrinkwrap.json"))
	if err != nil {
		t.Fatal(err)
	}
	want := []DependencyReference{
		{PackageType: "npm", Raw: "parent@1.0.0", Name: "parent", Version: "1.0.0"},
		{PackageType: "npm", Raw: "child@3.0.0", Name: "child", Version: "3.0.0"},
		{PackageType: "npm", Raw: "@acme/nested@4.0.0", Name: "@acme/nested", Version: "4.0.0"},
		{PackageType: "npm", Raw: "shared@1.0.0", Name: "shared", Version: "1.0.0"},
		{PackageType: "npm", Raw: "shared@2.0.0", Name: "shared", Version: "2.0.0"},
	}
	for _, tc := range []struct {
		path     string
		version  string
		detector DetectorID
	}{
		{"nested/npm-shrinkwrap.json", "", "js-npm-shrinkwrap"},
		{"nested/npm-shrinkwrap.json", `"lockfileVersion": 1,`, "js-npm-shrinkwrap"},
		{"nested/package-lock.json", `"lockfileVersion": 1,`, "js-npm-lock"},
		{"packages/example/.npm/package/npm-shrinkwrap.json", `"lockfileVersion": 4,`, "js-npm-shrinkwrap"},
		{"packages/example/.npm/plugin/compiler/npm-shrinkwrap.json", `"lockfileVersion": 5,`, "js-npm-shrinkwrap"},
	} {
		t.Run(tc.path+tc.version, func(t *testing.T) {
			root := t.TempDir()
			mustWriteFile(t, filepath.Join(root, tc.path), strings.Replace(string(fixture), "{", "{"+tc.version, 1))
			result, err := Scan(root, nil, ruleset)
			if err != nil {
				t.Fatal(err)
			}
			if len(result.Sources) != 1 {
				t.Fatalf("expected one source, got %+v", result.Sources)
			}
			source := result.Sources[0]
			if source.Path != tc.path || source.Detector != tc.detector || source.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete}) || len(source.Diagnostics) != 0 {
				t.Fatalf("unexpected source: %+v", source)
			}
			if !reflect.DeepEqual(source.Dependencies, want) {
				t.Fatalf("dependencies mismatch:\n got: %+v\nwant: %+v", source.Dependencies, want)
			}
		})
	}
}

func TestDefaultRulesScanPackageLockV1Aliases(t *testing.T) {
	ruleset := mustLoadDefaultRules(t)
	const dependencies = `"dependencies": {
		"@vue/vue-loader-v15": {"version": "npm:vue-loader@15.11.1"},
		"another-loader": {"version": "npm:vue-loader@15.11.1"},
		"malformed": {"version": "npm:owner/loader@1.2.3"},
		"parent": {"version": "1.0.0", "dependencies": {
			"@vue/vue-loader-v15": {"version": "npm:vue-loader@15.11.1"},
			"scoped-alias": {"version": "npm:@scope/target@2.0.0-beta.1+build.5"}
		}},
		"partial": {"version": "npm:vue-loader@15.11"},
		"range": {"version": "npm:vue-loader@^15.11.1"},
		"tag": {"version": "npm:vue-loader@latest"},
		"vue-loader": {"version": "15.11.1"},
		"wildcard": {"version": "npm:vue-loader@15.11.x"}
	}`
	want := []DependencyReference{
		{PackageType: "npm", Raw: "@vue/vue-loader-v15@npm:vue-loader@15.11.1", Name: "vue-loader", Version: "15.11.1", Attributes: map[string]string{"declared_name": "@vue/vue-loader-v15"}},
		{PackageType: "npm", Raw: "another-loader@npm:vue-loader@15.11.1", Name: "vue-loader", Version: "15.11.1", Attributes: map[string]string{"declared_name": "another-loader"}},
		{PackageType: "npm", Raw: "malformed@npm:owner/loader@1.2.3", Name: "malformed", Version: "npm:owner/loader@1.2.3"},
		{PackageType: "npm", Raw: "parent@1.0.0", Name: "parent", Version: "1.0.0"},
		{PackageType: "npm", Raw: "scoped-alias@npm:@scope/target@2.0.0-beta.1+build.5", Name: "@scope/target", Version: "2.0.0-beta.1+build.5", Attributes: map[string]string{"declared_name": "scoped-alias"}},
		{PackageType: "npm", Raw: "partial@npm:vue-loader@15.11", Name: "partial", Version: "npm:vue-loader@15.11"},
		{PackageType: "npm", Raw: "range@npm:vue-loader@^15.11.1", Name: "range", Version: "npm:vue-loader@^15.11.1"},
		{PackageType: "npm", Raw: "tag@npm:vue-loader@latest", Name: "tag", Version: "npm:vue-loader@latest"},
		{PackageType: "npm", Raw: "vue-loader@15.11.1", Name: "vue-loader", Version: "15.11.1"},
		{PackageType: "npm", Raw: "wildcard@npm:vue-loader@15.11.x", Name: "wildcard", Version: "npm:vue-loader@15.11.x"},
	}
	for _, tc := range []struct {
		name     string
		filename string
		version  string
	}{
		{"package lock", "package-lock.json", `"lockfileVersion": 1,`},
		{"shrinkwrap", "npm-shrinkwrap.json", `"lockfileVersion": 1,`},
		{"legacy shrinkwrap", "npm-shrinkwrap.json", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			mustWriteFile(t, filepath.Join(root, tc.filename), "{"+tc.version+dependencies+"}")
			result, err := Scan(root, nil, ruleset)
			if err != nil {
				t.Fatal(err)
			}
			if len(result.Sources) != 1 {
				t.Fatalf("expected one source, got %+v", result.Sources)
			}
			if got := result.Sources[0].Dependencies; !reflect.DeepEqual(got, want) {
				t.Fatalf("dependencies mismatch:\n got: %+v\nwant: %+v", got, want)
			}
		})
	}
}

func TestDefaultRulesScanPackageLockNamedLocalRecords(t *testing.T) {
	ruleset := mustLoadDefaultRules(t)
	fixture, err := os.ReadFile(filepath.Join("..", "..", "testdata", "javascript", "package-lock-v3-named-local", "package-lock.json"))
	if err != nil {
		t.Fatal(err)
	}
	want := []DependencyReference{
		{PackageType: "npm", Raw: "veilid-wasm@0.4.4", Name: "veilid-wasm", Version: "0.4.4"},
		{PackageType: "npm", Raw: "@tooljet-plugins/airtable@1.0.0", Name: "@tooljet-plugins/airtable", Version: "1.0.0"},
		{PackageType: "npm", Raw: "installed@3.0.0", Name: "installed", Version: "3.0.0", SourceGroup: "dependencies"},
		{PackageType: "npm", Raw: "linked-alias@2.0.0", Name: "@local/linked", Version: "2.0.0", Attributes: map[string]string{"declared_name": "linked-alias"}},
		{PackageType: "npm", Raw: "@local/no-version", Name: "@local/no-version"},
		{PackageType: "npm", Raw: "veilid-wasm@0.4.3", Name: "veilid-wasm", Version: "0.4.3"},
	}
	for _, version := range []int{2, 3} {
		for _, filename := range []string{"package-lock.json", "npm-shrinkwrap.json"} {
			t.Run(fmt.Sprintf("v%d/%s", version, filename), func(t *testing.T) {
				root := t.TempDir()
				content := strings.Replace(string(fixture), `"lockfileVersion": 3`, fmt.Sprintf(`"lockfileVersion": %d`, version), 1)
				mustWriteFile(t, filepath.Join(root, filename), content)
				result, err := Scan(root, nil, ruleset)
				if err != nil {
					t.Fatal(err)
				}
				if len(result.Sources) != 1 {
					t.Fatalf("expected one source, got %+v", result.Sources)
				}
				source := result.Sources[0]
				if source.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete}) || len(source.Diagnostics) != 0 {
					t.Fatalf("unexpected source: %+v", source)
				}
				if !reflect.DeepEqual(source.Dependencies, want) {
					t.Fatalf("dependencies mismatch:\n got: %+v\nwant: %+v", source.Dependencies, want)
				}
			})
		}
	}
}

func TestScanMalformedNPMDependencyTrees(t *testing.T) {
	rules := mustLoadDefaultRules(t)
	for _, format := range []struct {
		name, path, header string
	}{
		{"npm v1", "package-lock.json", `"lockfileVersion":1,`},
		{"shrinkwrap v1", "npm-shrinkwrap.json", `"lockfileVersion":1,`},
		{"legacy shrinkwrap", "npm-shrinkwrap.json", ""},
		{"Meteor v4", ".npm/package/npm-shrinkwrap.json", `"lockfileVersion":4,`},
		{"Meteor v5", ".npm/package/npm-shrinkwrap.json", `"lockfileVersion":5,`},
	} {
		for _, tc := range []struct {
			name, dependencies string
			extraction         ExtractionState
			want               []string
		}{
			{"mixed", `{"broken":123,"good":{"version":"1.0.0"}}`, ExtractionPartial, []string{"good@1.0.0"}},
			{"nested", `{"parent":{"version":"2.0.0","dependencies":{"broken":123,"sibling":{"version":"3.0.0"}}}}`, ExtractionPartial, []string{"parent@2.0.0", "sibling@3.0.0"}},
			{"large number", `{"parent":{"version":"2.0.0","dependencies":{"broken":1e999}}}`, ExtractionPartial, []string{"parent@2.0.0"}},
			{"all-invalid", `{"broken":123}`, ExtractionUnsupported, nil},
			{"empty name", `{"":{"version":"1.0.0"}}`, ExtractionUnsupported, nil},
			{"null", `{"broken":null}`, ExtractionUnsupported, nil},
			{"bad version", `{"broken":{"version":123,"dependencies":{"child":{"version":"1.0.0"}}}}`, ExtractionPartial, []string{"child@1.0.0"}},
			{"bad children", `{"parent":{"version":"2.0.0","dependencies":[]}}`, ExtractionPartial, []string{"parent@2.0.0"}},
		} {
			t.Run(format.name+"/"+tc.name, func(t *testing.T) {
				root := t.TempDir()
				mustWriteFile(t, filepath.Join(root, format.path), "{"+format.header+`"dependencies":`+tc.dependencies+"}")
				result, err := Scan(root, nil, rules)
				if err != nil {
					t.Fatal(err)
				}
				if len(result.Sources) != 1 {
					t.Fatalf("expected one source, got %+v", result.Sources)
				}
				source := result.Sources[0]
				want := SourceAnalysis{Presence: PresencePresent, Extraction: tc.extraction}
				if source.Analysis != want {
					t.Errorf("analysis = %+v, want %+v", source.Analysis, want)
				}
				if got := dependencyNames(source.Dependencies); !slices.Equal(got, tc.want) {
					t.Errorf("dependencies = %q, want %q", got, tc.want)
				}
				if len(source.Diagnostics) != 1 || source.Diagnostics[0].Severity != DiagnosticWarning || source.Diagnostics[0].Code != "dependency-extraction-incomplete" {
					t.Errorf("expected one incomplete extraction warning, got %+v", source.Diagnostics)
				}
			})
		}
	}
}
