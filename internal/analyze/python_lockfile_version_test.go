package analyze

import (
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestScanUnsupportedPythonLockfileVersions(t *testing.T) {
	rules := mustLoadDefaultRules(t)
	for _, tc := range []struct {
		path, manager, header, packages string
		versions                        []string
	}{
		{"uv.lock", "uv", "version = 99\nrevision = 1\n", "[[package]]\nname = 'foo'\nversion = '1.0.0'\n", []string{"99"}},
		{"poetry.lock", "Poetry", "[metadata]\nlock-version = '3.0'\n", "[[package]]\nname = 'foo'\nversion = '1.0.0'\n", []string{"3.0"}},
		{"pdm.lock", "PDM", "version = '5.0.0'\n", "[[package]]\nname = 'foo'\nversion = '1.0.0'\n", []string{"5.0.0"}},
		{"pdm.lock", "PDM", "[metadata]\nlock_version = '4.7.0'\n", "[[package]]\nname = 'foo'\nversion = '1.0.0'\n", []string{"4.7.0"}},
		{"pdm.lock", "PDM", "version = '5.0.0'\n[metadata]\nlock_version = '6.0.0'\n", "[[package]]\nname = 'foo'\nversion = '1.0.0'\n", []string{"5.0.0", "6.0.0"}},
		{"pdm.lock", "PDM", "version = '5.0.0'\n[metadata]\nlock_version = '5.0.0'\n", "[[package]]\nname = 'foo'\nversion = '1.0.0'\n", []string{"5.0.0"}},
		{"pdm.lock", "PDM", "version = '4.5.0'\n[metadata]\nlock_version = '5.0.0'\n", "[[package]]\nname = 'foo'\nversion = '1.0.0'\n", []string{"5.0.0"}},
		{"pdm.lock", "PDM", "version = '5.0.0'\n[metadata]\nlock_version = '4.5.0'\n", "[[package]]\nname = 'foo'\nversion = '1.0.0'\n", []string{"5.0.0"}},
		{"pylock.toml", "PyPA", "lock-version = '2.0'\n", "[[packages]]\nname = 'foo'\nversion = '1.0.0'\n", []string{"2.0"}},
		{"pylock.ci.toml", "PyPA", "lock-version = '99.0'\n", "[[packages]]\nname = 'foo'\nversion = '1.0.0'\n", []string{"99.0"}},
		{"Pipfile.lock", "Pipenv", `{"_meta":{"pipfile-spec":7}`, `,"default":{"foo":{"version":"==1.0.0"}}`, []string{"7"}},
	} {
		for _, recovered := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/%s/recovered=%v", tc.path, strings.Join(tc.versions, "+"), recovered), func(t *testing.T) {
				content := tc.header
				if recovered {
					content += tc.packages
				}
				if tc.path == "Pipfile.lock" {
					content += "}"
				}
				root := t.TempDir()
				mustWriteFile(t, filepath.Join(root, tc.path), content)
				result, err := Scan(root, nil, rules)
				if err != nil {
					t.Fatal(err)
				}
				if len(result.Sources) != 1 {
					t.Fatalf("expected one source, got %+v", result.Sources)
				}
				source := result.Sources[0]
				if len(source.Diagnostics) != len(tc.versions) {
					t.Fatalf("expected warnings for %v, got %+v", tc.versions, source.Diagnostics)
				}
				for i, version := range tc.versions {
					want := Diagnostic{Severity: DiagnosticWarning, Code: "unsupported-lockfile-version", Message: fmt.Sprintf("%s lockfile version %s is unsupported. Dependency extraction may be incomplete.", tc.manager, version)}
					if source.Diagnostics[i] != want {
						t.Fatalf("warning = %+v, want %+v", source.Diagnostics[i], want)
					}
				}
				if recovered {
					assertPythonAnalysis(t, source, PresencePresent, ExtractionPartial)
					if len(source.Dependencies) != 1 || source.Dependencies[0].PackageType != "pypi" || source.Dependencies[0].Name != "foo" || source.Dependencies[0].Version != "1.0.0" {
						t.Fatalf("expected recovered foo@1.0.0, got %+v", source.Dependencies)
					}
				} else {
					assertPythonAnalysis(t, source, PresenceUnknown, ExtractionUnsupported)
					if len(source.Dependencies) != 0 {
						t.Fatalf("unexpected dependencies: %+v", source.Dependencies)
					}
				}
			})
		}
	}
}

func TestPythonLockfileVersionCompatibility(t *testing.T) {
	for _, tc := range []struct {
		path     string
		parser   sourceAnalyzer
		headers  []string
		packages string
	}{
		{"uv.lock", uvLockParser{}, []string{"version = 1\n", "version = 1\nrevision = 999\n", "version = 1\nrevision = 'ignored'\n"}, "[[package]]\nname = 'foo'\nversion = '1.0.0'\n"},
		{"poetry.lock", poetryLockParser{}, []string{"", "[metadata]\nlock-version = ''\n", "[metadata]\nlock-version = '1.0'\n", "[metadata]\nlock-version = '1.1'\n", "[metadata]\nlock-version = '2.0'\n", "[metadata]\nlock-version = '2.1'\n", "[metadata]\nlock-version = '2.99'\n", "[metadata]\nlock-version = 'malformed'\n"}, "[[package]]\nname = 'foo'\nversion = '1.0.0'\n"},
		{"pdm.lock", pdmLockParser{}, []string{"version = '4.5.0'\n", "[metadata]\nlock_version = '4.0.0'\n", "[metadata]\nlock_version = '4.4.1'\n", "[metadata]\nlock_version = '4.5.0'\n", "[metadata]\nlock_version = '4.6.0'\n", "[metadata]\nlock_version = '4.6.999'\n", "version = 'malformed'\n"}, "[[package]]\nname = 'foo'\nversion = '1.0.0'\n"},
		{"pylock.toml", pylockParser{}, []string{"", "lock-version = ''\n", "lock-version = '1.0'\n", "lock-version = '1.99'\n", "lock-version = 'malformed'\n", "lock-version = 2\n", "lock-version = ['2.0']\n"}, "[[packages]]\nname = 'foo'\nversion = '1.0.0'\n"},
		{"Pipfile.lock", pipfileLockParser{}, []string{`{`, `{"_meta":null,`, `{"_meta":{},`, `{"_meta":{"pipfile-spec":6},`, `{"_meta":{"pipfile-spec":null},`, `{"_meta":{"pipfile-spec":"7"},`, `{"_meta":{"pipfile-spec":7.1},`, `{"_meta":[],`, `{"_meta":"ignored",`}, `"default":{"foo":{"version":"==1.0.0"}}}`},
	} {
		for _, header := range tc.headers {
			t.Run(tc.path+"/"+header, func(t *testing.T) {
				got, err := tc.parser.Analyze(tc.path, []byte(header+tc.packages))
				if err != nil {
					t.Fatal(err)
				}
				if !got.Recognized || got.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete}) || len(got.Diagnostics) != 0 || len(got.Dependencies) != 1 {
					t.Fatalf("expected unchanged complete extraction, got %+v", got)
				}
			})
		}
	}
}

func TestPythonLockfileVersionRecognitionAndErrors(t *testing.T) {
	for _, tc := range []struct {
		path, content string
		parser        sourceAnalyzer
		failed        bool
	}{
		{"uv.lock", "[[package]]\nname = 'foo'\nversion = '1.0.0'", uvLockParser{}, false},
		{"uv.lock", "version = '99'", uvLockParser{}, true},
		{"uv.lock", "version = 99\n[[package]]\nversion = []", uvLockParser{}, true},
		{"poetry.lock", "[metadata]\nlock-version = 99", poetryLockParser{}, true},
		{"poetry.lock", "title = 'unrelated'", poetryLockParser{}, false},
		{"pdm.lock", "[[package]]\nname = 'foo'\nversion = '1.0.0'", pdmLockParser{}, false},
		{"pdm.lock", "version = ''", pdmLockParser{}, false},
		{"pdm.lock", "[metadata]\nlock_version = 99", pdmLockParser{}, true},
		{"pdm.lock", "version = 99", pdmLockParser{}, true},
		{"pylock.toml", "lock-version = '1.0'\npackages = []", pylockParser{}, false},
		{"pylock.toml", "lock-version = '2.0'\n[[packages]", pylockParser{}, true},
		{"Pipfile.lock", `{}`, pipfileLockParser{}, false},
		{"Pipfile.lock", `{"_meta":{"pipfile-spec":99},"default":[]}`, pipfileLockParser{}, true},
	} {
		t.Run(tc.path+"/"+tc.content, func(t *testing.T) {
			got, err := tc.parser.Analyze(tc.path, []byte(tc.content))
			if (err != nil) != tc.failed {
				t.Fatalf("error = %v, want failed=%v", err, tc.failed)
			}
			if !tc.failed && !reflect.DeepEqual(got, sourceAnalyzerResult{}) {
				t.Fatalf("expected unrecognized content, got %+v", got)
			}
		})
	}
}

func TestPythonLockfileUnsupportedVersionBoundaries(t *testing.T) {
	for _, tc := range []struct {
		path, content string
		parser        sourceAnalyzer
		versions      []string
	}{
		{"uv.lock", "version = %s", uvLockParser{}, []string{"-1", "0", "2"}},
		{"poetry.lock", "[metadata]\nlock-version = '%s'", poetryLockParser{}, []string{"0.9", "3.0", "99.0"}},
		{"pdm.lock", "[metadata]\nlock_version = '%s'", pdmLockParser{}, []string{"3.0.0", "4.7.0", "5.0.0", "99.0.0"}},
		{"pylock.toml", "lock-version = '%s'", pylockParser{}, []string{"0.9", "2.1", "99.0"}},
		{"Pipfile.lock", `{"_meta":{"pipfile-spec":%s}}`, pipfileLockParser{}, []string{"-1", "0", "5", "7", "99"}},
	} {
		for _, version := range tc.versions {
			t.Run(tc.path+"/"+version, func(t *testing.T) {
				got, err := tc.parser.Analyze(tc.path, []byte(fmt.Sprintf(tc.content, version)))
				if err != nil {
					t.Fatal(err)
				}
				if !got.Recognized || got.Analysis != identifiedAnalysis() || len(got.Diagnostics) != 1 || got.Diagnostics[0].Code != "unsupported-lockfile-version" {
					t.Fatalf("expected identified source with version warning, got %+v", got)
				}
			})
		}
	}
}

func TestPythonLockfileVersionRecoveryPreservesReferencesAndProjects(t *testing.T) {
	for _, tc := range []struct {
		path, supported, unsupported, packages string
		parser                                 sourceAnalyzer
		dependencies, projects                 int
	}{
		{"uv.lock", "version = 1\n", "version = 99\n", "[[package]]\nname = 'app'\nversion = '0.1.0'\nsource = {editable = '.'}\n", uvLockParser{}, 0, 1},
		{"uv.lock", "version = 1\n", "version = 99\n", "[[package]]\nname = 'foo'\nversion = '1.0.0'\nresolution-markers = [\"sys_platform == 'linux'\"]\nsource = {git = 'https://example.test/foo.git'}\n", uvLockParser{}, 1, 0},
		{"poetry.lock", "[metadata]\nlock-version = '2.1'\n", "[metadata]\nlock-version = '99.0'\n", "[[package]]\nname = 'app'\nversion = '0.1.0'\nsource = {type = 'directory', url = '.'}\n", poetryLockParser{}, 0, 0},
		{"poetry.lock", "[metadata]\nlock-version = '2.1'\n", "[metadata]\nlock-version = '99.0'\n", "[[package]]\nname = 'foo'\nversion = '1.0.0'\nsource = {type = 'git', url = 'https://example.test/foo.git', reference = 'main', resolved_reference = 'abc123'}\n", poetryLockParser{}, 1, 0},
		{"pdm.lock", "version = '4.5.0'\n", "version = '99.0.0'\n", "[[package]]\nname = 'incomplete'\n[[package]]\nname = 'foo'\nversion = '1.0.0'\n[[package]]\nname = 'foo'\nversion = '1.0.0'\n", pdmLockParser{}, 1, 0},
		{"pylock.toml", "lock-version = '1.0'\n", "lock-version = '99.0'\n", "[[packages]]\nname = 'local'\n", pylockParser{}, 1, 0},
		{"Pipfile.lock", `{"_meta":{"pipfile-spec":6}`, `{"_meta":{"pipfile-spec":99}`, `,"develop":{"local":{}}}`, pipfileLockParser{}, 1, 0},
	} {
		t.Run(tc.path+"/"+tc.packages, func(t *testing.T) {
			before, err := tc.parser.Analyze(tc.path, []byte(tc.supported+tc.packages))
			if err != nil {
				t.Fatal(err)
			}
			after, err := tc.parser.Analyze(tc.path, []byte(tc.unsupported+tc.packages))
			if err != nil {
				t.Fatal(err)
			}
			if len(after.Dependencies) != tc.dependencies || len(after.Projects) != tc.projects || !reflect.DeepEqual(before.Dependencies, after.Dependencies) || !reflect.DeepEqual(before.Projects, after.Projects) {
				t.Fatalf("recovery changed references or projects: before=%+v, after=%+v", before, after)
			}
			want := identifiedAnalysis()
			if tc.dependencies > 0 {
				want = SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionPartial}
			}
			if !after.Recognized || after.Analysis != want || len(after.Diagnostics) != 1 || after.Diagnostics[0].Code != "unsupported-lockfile-version" {
				t.Fatalf("expected version warning and %+v, got %+v", want, after)
			}
		})
	}
}
