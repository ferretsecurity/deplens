package analyze

import (
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestScanJuliaErlangJSONNetUnsupportedLockfileVersions(t *testing.T) {
	rules := mustLoadDefaultRules(t)
	for _, tc := range []struct {
		name, path, detector, manager, version string
		content, emptyContent                  string
		dependency                             DependencyReference
	}{
		{
			name: "Julia", path: "Manifest.toml", detector: "julia-manifest", manager: "Julia", version: "3.0",
			content:      "manifest_format = '3.0'\n[[deps.JSON]]\nuuid = '682c06a0-de6a-54ab-a142-c8b1cf79cde6'\nversion = '0.21.4'",
			emptyContent: "manifest_format = '3.0'\n[future.packages]",
			dependency: DependencyReference{PackageType: "julia", Raw: "JSON@0.21.4", Name: "JSON", Version: "0.21.4", SourceGroup: "deps.JSON",
				Attributes: map[string]string{"uuid": "682c06a0-de6a-54ab-a142-c8b1cf79cde6"}},
		},
		{
			name: "Erlang", path: "rebar.lock", detector: "erlang-rebar-lock", manager: "Rebar", version: "1.3.0",
			content:      `{"1.3.0", [{<<"certifi">>, {pkg, <<"certifi">>, <<"2.5.1">>}, 1}]}.`,
			emptyContent: `{"1.3.0", []}.`,
			dependency: DependencyReference{PackageType: "hex", Raw: "certifi@2.5.1", Name: "certifi", Version: "2.5.1", SourceGroup: "dependencies",
				OriginKind: OriginRegistry, Relationship: RelationshipTransitive, Scope: ScopeRuntime},
		},
		{
			name: "Jsonnet", path: "jsonnetfile.lock.json", detector: "jsonnet-lock", manager: "Jsonnet", version: "2",
			content:      `{"version":2,"dependencies":[{"name":"dashboards","version":"abc123","source":{"git":{"remote":"https://example.test/dashboards.git"}}}]}`,
			emptyContent: `{"version":2,"futureDependencies":[]}`,
			dependency: DependencyReference{PackageType: "generic", Raw: "dashboards@abc123", Name: "dashboards", Version: "abc123", SourceGroup: "dependencies",
				OriginKind: OriginGit, Relationship: RelationshipDirect, Scope: ScopeRuntime,
				Attributes: map[string]string{"source_url": "https://example.test/dashboards.git", "source_ref": "abc123", "source_ref_kind": "commit"}},
		},
	} {
		for _, recovered := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/recovered=%t", tc.name, recovered), func(t *testing.T) {
				content := tc.emptyContent
				analysis := SourceAnalysis{Presence: PresenceUnknown, Extraction: ExtractionUnsupported}
				if recovered {
					content = tc.content
					analysis = SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionPartial}
				}
				root := t.TempDir()
				mustWriteFile(t, filepath.Join(root, tc.path), content)
				result, err := Scan(root, nil, rules)
				if err != nil {
					t.Fatal(err)
				}
				source := sourceForPath(t, result, tc.path)
				if len(result.Sources) != 1 || string(source.Detector) != tc.detector || source.Analysis != analysis {
					t.Fatalf("sources = %+v, want %s with %+v", result.Sources, tc.detector, analysis)
				}
				wantWarnings := []Diagnostic{{Severity: DiagnosticWarning, Code: "unsupported-lockfile-version",
					Message: fmt.Sprintf("%s lockfile version %s is unsupported. Dependency extraction may be incomplete.", tc.manager, tc.version)}}
				if !reflect.DeepEqual(source.Diagnostics, wantWarnings) {
					t.Fatalf("diagnostics = %+v, want %+v", source.Diagnostics, wantWarnings)
				}
				if recovered {
					if !equalDependencies(source.Dependencies, []DependencyReference{tc.dependency}) {
						t.Fatalf("dependencies = %#v, want %#v", source.Dependencies, tc.dependency)
					}
				} else if len(source.Dependencies) != 0 {
					t.Fatalf("dependencies = %+v, want none", source.Dependencies)
				}
			})
		}
	}
}

func TestJuliaManifestFormatCompatibility(t *testing.T) {
	for _, format := range []string{"", "'1.0'", "'2.0'", "'2.1'", "'2.2'", "'2.99.1'", "'v2.1.0-rc1+build'", "'2'", "2", "false", "[]", "{}", "''", "'future'", "'3.invalid'", "'3.4294967296'"} {
		for _, records := range []string{"[[JSON]]", "[[deps.JSON]]"} {
			t.Run(format+records, func(t *testing.T) {
				header := ""
				if format != "" {
					header = "manifest_format = " + format + "\n"
				}
				content := header + records + "\nuuid = 'abc'\nversion = '0.21.4'"
				got, err := (juliaManifestParser{}).Analyze("Manifest.toml", []byte(content))
				if err != nil || !got.Recognized || got.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete}) || len(got.Diagnostics) != 0 || len(got.Dependencies) != 1 || got.Dependencies[0].Name != "JSON" || got.Dependencies[0].Version != "0.21.4" {
					t.Fatalf("result = %+v, err = %v", got, err)
				}
			})
		}
	}
	for _, format := range []string{"0.0", "3.0", "3.1.2", "v3", "3.0rc1", "3-", "3+", "99.0"} {
		t.Run(format, func(t *testing.T) {
			got, err := (juliaManifestParser{}).Analyze("Manifest.toml", []byte("manifest_format = '"+format+"'\n[[JSON]]\nuuid = 'abc'"))
			if err != nil || got.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionPartial}) || len(got.Dependencies) != 1 || len(got.Diagnostics) != 1 || got.Diagnostics[0].Code != "unsupported-lockfile-version" {
				t.Fatalf("result = %+v, err = %v", got, err)
			}
		})
	}
	if _, err := (juliaManifestParser{}).Analyze("Manifest.toml", []byte("manifest_format = null")); err == nil {
		t.Fatal("expected invalid TOML null syntax to fail")
	}
}

func TestErlangRebarLockVersionCompatibility(t *testing.T) {
	const entries = `[{<<"certifi">>, {pkg, <<"certifi">>, <<"2.5.1">>}, 1}]`
	for _, content := range []string{entries + ".", `{"1.1.0", ` + entries + `}.`, `{"1.2.0", ` + entries + `}.`, `{null, ` + entries + `}.`, `{'1.3.0', ` + entries + `}.`} {
		t.Run(content, func(t *testing.T) {
			got, err := (erlangRebarLockParser{}).Analyze("rebar.lock", []byte(content))
			if err != nil || !got.Recognized || got.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete}) || len(got.Diagnostics) != 0 || len(got.Dependencies) != 1 || got.Dependencies[0].Name != "certifi" {
				t.Fatalf("result = %+v, err = %v", got, err)
			}
		})
	}
	for _, content := range []string{"", `{"1.3.0", wrong}.`, `{[], []}.`} {
		got, err := (erlangRebarLockParser{}).Analyze("rebar.lock", []byte(content))
		if err != nil || got.Recognized || len(got.Diagnostics) != 0 || len(got.Dependencies) != 0 {
			t.Fatalf("%s: result = %+v, err = %v", content, got, err)
		}
	}
	if _, err := (erlangRebarLockParser{}).Analyze("rebar.lock", []byte(`{"1.3.0", [`)); err == nil {
		t.Fatal("expected malformed Erlang syntax to fail")
	}
	for _, version := range []string{"1.0.0", "1.1.1", "2.0.0", "99.0.0"} {
		got, err := (erlangRebarLockParser{}).Analyze("rebar.lock", []byte(`{"`+version+`", []}.`))
		if err != nil || !got.Recognized || got.Analysis != (SourceAnalysis{Presence: PresenceUnknown, Extraction: ExtractionUnsupported}) || len(got.Diagnostics) != 1 || got.Diagnostics[0].Code != "unsupported-lockfile-version" {
			t.Fatalf("%s: result = %+v, err = %v", version, got, err)
		}
	}
}

func TestJSONNetLockVersionCompatibility(t *testing.T) {
	for _, version := range []string{"", "0", "1", "null", `"2"`, "2.0", "-1", "false", "[]", "{}", "18446744073709551616"} {
		for _, body := range []string{"", `"dependencies":null`, `"dependencies":[]`, `"dependencies":[{"name":"foo","version":"abc","source":{"git":{"remote":"https://example.test/foo"}}}]`} {
			t.Run(version+body, func(t *testing.T) {
				content := "{" + body
				if version != "" {
					if body != "" {
						content += ","
					}
					content += `"version":` + version
				}
				got, err := (jsonnetLockParser{}).Analyze("jsonnetfile.lock.json", []byte(content+"}"))
				presence := PresenceAbsent
				if strings.Contains(body, `"name"`) {
					presence = PresencePresent
				}
				if err != nil || !got.Recognized || got.Analysis != (SourceAnalysis{Presence: presence, Extraction: ExtractionComplete}) || len(got.Diagnostics) != 0 {
					t.Fatalf("result = %+v, err = %v", got, err)
				}
			})
		}
	}
	if _, err := (jsonnetLockParser{}).Analyze("jsonnetfile.lock.json", []byte(`{"version":2,`)); err == nil {
		t.Fatal("expected malformed JSON syntax to fail")
	}
	for _, version := range []string{"2", "99", "18446744073709551615"} {
		for _, body := range []string{"", `,"dependencies":null`, `,"dependencies":[]`} {
			got, err := (jsonnetLockParser{}).Analyze("jsonnetfile.lock.json", []byte(`{"version":`+version+body+`}`))
			if err != nil || !got.Recognized || got.Analysis != (SourceAnalysis{Presence: PresenceUnknown, Extraction: ExtractionUnsupported}) || len(got.Diagnostics) != 1 || got.Diagnostics[0].Code != "unsupported-lockfile-version" {
				t.Fatalf("%s%s: result = %+v, err = %v", version, body, got, err)
			}
		}
	}
}

func TestJuliaErlangJSONNetUnsupportedVersionsKeepExtractionWarnings(t *testing.T) {
	for _, tc := range []struct {
		name, path, content string
		parser              sourceAnalyzer
		dependencies        int
	}{
		{"Julia", "Manifest.toml", "manifest_format = '3.0'\n[[deps.JSON]]\nuuid = 'abc'\nversion = 123", juliaManifestParser{}, 1},
		{"Erlang", "rebar.lock", `{"1.3.0", [{<<"bad">>, {pkg}, 0}]}.`, erlangRebarLockParser{}, 0},
		{"Erlang mixed", "rebar.lock", `{"1.3.0", [{<<"bad">>, {pkg}, 0}, {<<"certifi">>, {pkg, <<"certifi">>, <<"2.5.1">>}, 1}]}.`, erlangRebarLockParser{}, 1},
		{"Jsonnet wrong shape", "jsonnetfile.lock.json", `{"version":2,"dependencies":{}}`, jsonnetLockParser{}, 0},
		{"Jsonnet invalid entry", "jsonnetfile.lock.json", `{"version":2,"dependencies":[{}]}`, jsonnetLockParser{}, 0},
		{"Jsonnet mixed", "jsonnetfile.lock.json", `{"version":2,"dependencies":[{}, {"name":"foo","version":"abc","source":{"git":{"remote":"https://example.test/foo"}}}]}`, jsonnetLockParser{}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.parser.Analyze(tc.path, []byte(tc.content))
			analysis := SourceAnalysis{Presence: PresenceUnknown, Extraction: ExtractionUnsupported}
			if tc.dependencies != 0 {
				analysis = SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionPartial}
			}
			if err != nil || !got.Recognized || got.Analysis != analysis || len(got.Dependencies) != tc.dependencies {
				t.Fatalf("result = %+v, err = %v", got, err)
			}
			if len(got.Diagnostics) != 2 || got.Diagnostics[0].Code != "dependency-extraction-incomplete" || got.Diagnostics[1].Code != "unsupported-lockfile-version" {
				t.Fatalf("diagnostics = %+v, want extraction and version warnings", got.Diagnostics)
			}
		})
	}
}
