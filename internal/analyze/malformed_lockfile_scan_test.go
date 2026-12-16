package analyze

import (
	"path/filepath"
	"slices"
	"testing"
)

func TestScanMalformedLockfileRecords(t *testing.T) {
	rules := mustLoadDefaultRules(t)
	for _, tc := range []struct {
		path, content string
		wantRaw       []string
	}{
		{"Cargo.lock", "version = 4\n[[package]]\nname = 'bad'\n[[package]]\nname = 'good'\nversion = '1.0.0'", []string{"good@1.0.0"}},
		{"Cargo.lock", "version = 4\n[[package]]\nname = 'bad'", nil},
		{"uv.lock", "version = 1\n[[package]]\nversion = '2.0.0'\n[[package]]\nname = 'good'\nversion = '1.0.0'", []string{"good==1.0.0"}},
		{"uv.lock", "version = 1\n[[package]]\nversion = '2.0.0'", nil},
		{"pdm.lock", "[metadata]\nlock_version = '4.6.0'\n[[package]]\nname = 'bad'\n[[package]]\nname = 'good'\nversion = '1.0.0'", []string{"good==1.0.0"}},
		{"pdm.lock", "[metadata]\nlock_version = '4.6.0'\n[[package]]\nversion = '2.0.0'", nil},
		{"poetry.lock", "[metadata]\nlock-version = '2.1'\n[[package]]\nname = 'bad'\n[[package]]\nname = 'good'\nversion = '1.0.0'", []string{"good==1.0.0"}},
		{"poetry.lock", "[metadata]\nlock-version = '2.1'\n[[package]]\nversion = '2.0.0'", nil},
		{"pylock.toml", "lock-version = '1.0'\n[[packages]]\nversion = '2.0.0'\n[[packages]]\nname = 'good'", []string{"good"}},
		{"pylock.toml", "lock-version = '1.0'\n[[packages]]\nversion = '2.0.0'", nil},
		{"deno.lock", `{"version":"5","npm":{"broken":{},"good@1.0.0":{}}}`, []string{"good@1.0.0"}},
		{"deno.lock", `{"version":"5","npm":{"broken":{}}}`, nil},
	} {
		scenario := "mixed"
		wantExtraction := ExtractionPartial
		if len(tc.wantRaw) == 0 {
			scenario = "all-invalid"
			wantExtraction = ExtractionUnsupported
		}
		t.Run(tc.path+"/"+scenario, func(t *testing.T) {
			root := t.TempDir()
			mustWriteFile(t, filepath.Join(root, tc.path), tc.content)
			result, err := Scan(root, nil, rules)
			if err != nil {
				t.Fatal(err)
			}
			if len(result.Sources) != 1 {
				t.Fatalf("expected one source, got %+v", result.Sources)
			}
			source := result.Sources[0]
			want := SourceAnalysis{Presence: PresencePresent, Extraction: wantExtraction}
			if source.Analysis != want {
				t.Errorf("analysis = %+v, want %+v", source.Analysis, want)
			}
			if len(source.Diagnostics) != 1 || source.Diagnostics[0].Severity != DiagnosticWarning || source.Diagnostics[0].Code != "dependency-extraction-incomplete" {
				t.Errorf("expected one incomplete extraction warning, got %+v", source.Diagnostics)
			}
			if got := dependencyNames(source.Dependencies); !slices.Equal(got, tc.wantRaw) {
				t.Errorf("dependencies = %q, want %q", got, tc.wantRaw)
			}
		})
	}
}
