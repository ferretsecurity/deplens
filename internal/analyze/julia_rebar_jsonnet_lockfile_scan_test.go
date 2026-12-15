package analyze

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestScanJuliaRebarJsonnetUnsupportedVersions(t *testing.T) {
	rules := mustLoadDefaultRules(t)
	for _, tc := range []struct {
		path, version, content string
		recovered              bool
	}{
		{"Manifest.toml", "3.0", "manifest_format = '3.0'\n[[deps.foo]]\nuuid = 'abc'\nversion = '9.8.7'", true},
		{"Manifest.toml", "3.0", "manifest_format = '3.0'\n[[deps.foo]]\nversion = '9.8.7'", false},
		{"rebar.lock", "1.3.0", `{"1.3.0", [{<<"foo">>, {pkg, <<"foo">>, <<"9.8.7">>}, 0}]}.`, true},
		{"rebar.lock", "1.3.0", `{"1.3.0", []}.`, false},
		{"jsonnetfile.lock.json", "2", `{"version":2,"dependencies":[{"name":"foo","version":"9.8.7","source":{"git":{"remote":"https://example.test/foo"}}}]}`, true},
		{"jsonnetfile.lock.json", "2", `{"version":2}`, false},
	} {
		t.Run(tc.path, func(t *testing.T) {
			root := t.TempDir()
			mustWriteFile(t, filepath.Join(root, tc.path), tc.content)
			result, err := Scan(root, nil, rules)
			if err != nil {
				t.Fatal(err)
			}
			source := sourceForPath(t, result, tc.path)
			if len(source.Diagnostics) != 1 {
				t.Fatalf("diagnostics = %+v", source.Diagnostics)
			}
			warning := source.Diagnostics[0]
			if warning.Code != "unsupported-lockfile-version" || warning.Severity != DiagnosticWarning || !strings.Contains(warning.Message, "version "+tc.version+" ") {
				t.Fatalf("warning = %+v", warning)
			}
			if tc.recovered {
				if source.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionPartial}) || len(source.Dependencies) != 1 || source.Dependencies[0].Raw != "foo@9.8.7" {
					t.Fatalf("expected partial recovery of foo@9.8.7, got %+v", source)
				}
			} else if source.Analysis != (SourceAnalysis{Presence: PresenceUnknown, Extraction: ExtractionUnsupported}) || len(source.Dependencies) != 0 {
				t.Fatalf("expected unknown presence, got %+v", source)
			}
		})
	}
}

func TestJuliaRebarJsonnetCompatibleAndMalformedVersions(t *testing.T) {
	for _, tc := range []struct {
		parser   sourceAnalyzer
		path     string
		contents []string
	}{
		{juliaManifestParser{}, "Manifest.toml", []string{
			"julia_version = '99.0.0'", "manifest_format = '1.0.0'", "manifest_format = '2.2'",
			"manifest_format = 99", "manifest_format = 'invalid'",
		}},
		{erlangRebarLockParser{}, "rebar.lock", []string{
			"[].", `{"1.1.0", []}.`, `{"1.2.0", []}.`, `{null, []}.`, `{"invalid", []}.`,
		}},
		{jsonnetLockParser{}, "jsonnetfile.lock.json", []string{
			`{}`, `{"version":null}`, `{"version":0}`, `{"version":1}`, `{"version":"99"}`, `{"version":{}}`,
		}},
	} {
		for _, content := range tc.contents {
			result, err := tc.parser.Analyze(tc.path, []byte(content))
			if err != nil || !result.Recognized || result.Analysis != (SourceAnalysis{Presence: PresenceAbsent, Extraction: ExtractionComplete}) || len(result.Diagnostics) != 0 {
				t.Errorf("%s %q: result = %+v, err = %v", tc.path, content, result, err)
			}
		}
	}
}
