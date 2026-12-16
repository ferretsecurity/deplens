package analyze

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestScanUnsupportedJavaScriptLockfileVersions(t *testing.T) {
	rules := mustLoadDefaultRules(t)
	for _, tc := range []struct {
		path, version, content string
		hasDependency          bool
	}{
		{"package-lock.json", "99", `{"lockfileVersion":99,"packages":{"node_modules/foo":{"version":"1.0.0"}}}`, true},
		{"npm-shrinkwrap.json", "99", `{"lockfileVersion":99}`, false},
		{"bun.lock", "4", `{"lockfileVersion":4,"packages":{"foo":["foo@1.0.0","",{}]}}`, true},
		{"bun.lock", "99", `{"lockfileVersion":99}`, false},
		{"pnpm-lock.yaml", "99.0", "lockfileVersion: '99.0'\nprojects:\n  .:\n    dependencies:\n      foo: link:../foo", false},
		{"pnpm-lock.yaml", "99.0", "lockfileVersion: '99.0'\nprojects: [future]\npackages:\n  foo@1.0.0: {}", true},
		{"pnpm-lock.yaml", "99", "lockfileVersion: 99\n---\nlockfileVersion: 9\npackages:\n  foo@1.0.0: {}", true},
		{"yarn.lock", "11", "# yarn lockfile v11\nsettings:\n  version \"1.0.0\"\n\n\"@scope/settings\":\n  version \"1.0.0\"\n\nempty@:\n  version \"1.0.0\"\n", false},
		{"yarn.lock", "11", "# yarn lockfile v11\nsettings:\n  version \"1.0.0\"\n\nfoo@^1.0.0, settings:\n  version \"1.0.0\"\n", true},
		{"yarn.lock", "11", "__metadata:\n  version: 11\nsettings:\n  version: \"1.0.0\"\n  resolution: settings\n\"@scope/settings\":\n  version: \"1.0.0\"\n\"empty@\":\n  version: \"1.0.0\"\n", false},
		{"yarn.lock", "11", "__metadata:\n  version: 11\nsettings:\n  version: \"1.0.0\"\n\"settings, foo@npm:^1.0.0\":\n  version: \"1.0.0\"\n  resolution: settings\n", true},
	} {
		t.Run(tc.path+"/"+tc.version, func(t *testing.T) {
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
			if len(source.Diagnostics) != 1 {
				t.Fatalf("expected one warning, got %+v", source.Diagnostics)
			}
			warning := source.Diagnostics[0]
			if warning.Code != "unsupported-lockfile-version" || warning.Severity != DiagnosticWarning || !strings.Contains(warning.Message, tc.version) {
				t.Fatalf("expected version warning, got %+v", source.Diagnostics)
			}
			if tc.hasDependency {
				if source.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionPartial}) {
					t.Fatalf("expected partial extraction, got %+v", source.Analysis)
				}
				if len(source.Dependencies) != 1 || source.Dependencies[0].Name != "foo" || source.Dependencies[0].Version != "1.0.0" {
					t.Fatalf("expected partial extraction of foo@1.0.0, got %+v", source)
				}
			} else if source.Analysis != (SourceAnalysis{Presence: PresenceUnknown, Extraction: ExtractionUnsupported}) || len(source.Dependencies) != 0 {
				t.Fatalf("expected unknown presence, got %+v", source)
			}
		})
	}
}
