package analyze

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestScanPythonLockfileVersions(t *testing.T) {
	rules := mustLoadDefaultRules(t)
	const pkg = "\n[[package]]\nname='foo'\nversion='99.0'"
	const packages = "\n[[packages]]\nname='foo'\nversion='99.0'"
	const pip = `"default":{"foo":{"version":"==99.0"}}`
	for _, tc := range []struct {
		path, content, unsupported string
		empty                      bool
	}{
		{"uv.lock", "version=2" + pkg, "2", false},
		{"uv.lock", "version=2\n[[package]]\nname='root'\nversion='1'\nsource={editable='.'}", "2", true},
		{"uv.lock", "version=1\nrevision=99" + pkg, "", false},
		{"poetry.lock", "metadata.lock-version='3.0'" + pkg, "3.0", false},
		{"poetry.lock", "metadata.lock-version='0.9'", "0.9", true},
		{"poetry.lock", "metadata.lock-version='1.1'" + pkg, "", false},
		{"poetry.lock", "metadata.lock-version='2.99'" + pkg, "", false},
		{"poetry.lock", "metadata.lock-version='bad'" + pkg, "", false},
		{"poetry.lock", pkg, "", false},
		{"pdm.lock", "metadata.lock_version='4.7.0'" + pkg, "4.7.0", false},
		{"pdm.lock", "metadata.lock_version='5.0'", "5.0", true},
		{"pdm.lock", "metadata.lock_version='3.1'" + pkg, "3.1", false},
		{"pdm.lock", "metadata.lock_version='4.0'" + pkg, "", false},
		{"pdm.lock", "version='99.0'\nmetadata.lock_version='4.6.99'" + pkg, "", false},
		{"pdm.lock", "version='99.0'" + pkg, "", false},
		{"pylock.toml", "lock-version='2.0'" + packages, "2.0", false},
		{"pylock.docs.toml", "lock-version='2.0'", "2.0", true},
		{"pylock.toml", "lock-version='1.99'" + packages, "", false},
		{"pylock.toml", "lock-version=99" + packages, "", false},
		{"Pipfile.lock", `{"_meta":{"pipfile-spec":7},` + pip + `}`, "7", false},
		{"Pipfile.lock", `{"_meta":{"pipfile-spec":7}}`, "7", true},
		{"Pipfile.lock", `{"_meta":{"pipfile-spec":6},` + pip + `}`, "", false},
		{"Pipfile.lock", `{"_meta":{"pipfile-spec":null},` + pip + `}`, "", false},
		{"Pipfile.lock", `{"_meta":{"pipfile-spec":"bad"},` + pip + `}`, "", false},
		{"Pipfile.lock", `{"_meta":null,` + pip + `}`, "", false},
	} {
		t.Run(tc.path+"/"+tc.unsupported, func(t *testing.T) {
			root := t.TempDir()
			mustWriteFile(t, filepath.Join(root, tc.path), tc.content)
			result, err := Scan(root, nil, rules)
			if err != nil {
				t.Fatal(err)
			}
			source := sourceForPath(t, result, tc.path)
			if tc.unsupported == "" {
				assertPythonAnalysis(t, source, PresencePresent, ExtractionComplete)
				if len(source.Diagnostics) != 0 {
					t.Fatalf("unexpected diagnostics: %+v", source.Diagnostics)
				}
			} else {
				if len(source.Diagnostics) != 1 {
					t.Fatalf("expected one warning, got %+v", source.Diagnostics)
				}
				w := source.Diagnostics[0]
				if w.Code != "unsupported-lockfile-version" || w.Severity != DiagnosticWarning || !strings.Contains(w.Message, "version "+tc.unsupported+" is unsupported") {
					t.Fatalf("wrong warning: %+v", w)
				}
				if tc.empty {
					assertPythonAnalysis(t, source, PresenceUnknown, ExtractionUnsupported)
					if len(source.Dependencies) != 0 {
						t.Fatalf("unexpected dependencies: %+v", source.Dependencies)
					}
					return
				}
				assertPythonAnalysis(t, source, PresencePresent, ExtractionPartial)
			}
			if len(source.Dependencies) != 1 || source.Dependencies[0].Name != "foo" || source.Dependencies[0].Version != "99.0" {
				t.Fatalf("unexpected dependencies: %+v", source.Dependencies)
			}
		})
	}
}
