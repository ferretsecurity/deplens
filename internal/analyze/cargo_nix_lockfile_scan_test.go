package analyze

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestScanCargoAndNixLockfileVersions(t *testing.T) {
	const pkg = "\n[[package]]\nname = 'serde'\nversion = '99.0.0'"
	const graph = `,"root":"root","nodes":{"root":{"inputs":{"foo":"foo"}},"foo":{"locked":{"type":"github","owner":"org","repo":"foo","rev":"abcdef"}}}}`
	rules := mustLoadDefaultRules(t)
	for _, tc := range []struct {
		path, content, dependency, warning string
	}{
		{"Cargo.lock", pkg, "serde@99.0.0", ""},
		{"Cargo.lock", "version = 3" + pkg, "serde@99.0.0", ""},
		{"Cargo.lock", "version = 4" + pkg, "serde@99.0.0", ""},
		{"Cargo.lock", "version = 2", "", "Cargo lockfile version 2"},
		{"Cargo.lock", "version = 5" + pkg, "serde@99.0.0", "Cargo lockfile version 5"},
		{"flake.lock", `{"version":5` + graph, "org/foo@abcdef", ""},
		{"flake.lock", `{"version":6` + graph, "org/foo@abcdef", ""},
		{"flake.lock", `{"version":7` + graph, "org/foo@abcdef", ""},
		{"flake.lock", `{"version":0}`, "", "Nix lockfile version 0"},
		{"flake.lock", `{"version":4,"root":"root","nodes":{"root":{}}}`, "", "Nix lockfile version 4"},
		{"flake.lock", `{"version":8` + graph, "org/foo@abcdef", "Nix lockfile version 8"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			root := t.TempDir()
			mustWriteFile(t, filepath.Join(root, tc.path), tc.content)
			result, err := Scan(root, nil, rules)
			if err != nil {
				t.Fatal(err)
			}
			source := sourceForPath(t, result, tc.path)
			if got := strings.Join(dependencyNames(source.Dependencies), ","); got != tc.dependency {
				t.Fatalf("dependencies = %q, want %q", got, tc.dependency)
			}
			if tc.warning == "" {
				if len(source.Diagnostics) != 0 || source.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete}) {
					t.Fatalf("expected complete extraction, got %+v", source)
				}
				return
			}
			if len(source.Diagnostics) != 1 || source.Diagnostics[0].Code != "unsupported-lockfile-version" ||
				source.Diagnostics[0].Severity != DiagnosticWarning || !strings.Contains(source.Diagnostics[0].Message, tc.warning) {
				t.Fatalf("expected warning for %s, got %+v", tc.warning, source.Diagnostics)
			}
			want := SourceAnalysis{Presence: PresenceUnknown, Extraction: ExtractionUnsupported}
			if tc.dependency != "" {
				want = SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionPartial}
			}
			if source.Analysis != want {
				t.Fatalf("analysis = %+v, want %+v", source.Analysis, want)
			}
		})
	}
}
