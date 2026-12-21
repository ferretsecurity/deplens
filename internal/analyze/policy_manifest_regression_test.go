package analyze

import (
	"fmt"
	"path/filepath"
	"slices"
	"testing"
)

func TestComposerPlatformNamesDoNotHideVendors(t *testing.T) {
	for _, group := range []string{"require", "require-dev"} {
		for _, name := range []string{"lib-example/client", "ext-vendor/widget", "composer/plugin", "php/runtime", "vendor/library"} {
			t.Run(group+"/"+name, func(t *testing.T) {
				root := t.TempDir()
				mustWriteFile(t, filepath.Join(root, "composer.json"), fmt.Sprintf(`{"type":"project",%q:{%q:"^1.0","ext-json":"*","lib-curl":"*","php":"^8","php-64bit":"*","php-debug":"*","php-ipv6":"*","php-zts":"*","composer":"*","composer-plugin-api":"*","composer-runtime-api":"*"}}`, group, name))
				result, err := Scan(root, nil, mustLoadDefaultRules(t))
				if err != nil {
					t.Fatal(err)
				}
				source := sourceForPath(t, result, "composer.json")
				if source.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete}) || len(source.Dependencies) != 1 {
					t.Fatalf("unexpected source: %+v", source)
				}
				dep := source.Dependencies[0]
				if dep.Name != name || dep.SourceGroup != group || dep.Raw != name+"@^1.0" {
					t.Fatalf("unexpected dependency: %+v", dep)
				}
				if got := findingsForCheck(result.Findings, "php-composer-lockfile-missing-for-application"); len(got) != 1 {
					t.Fatalf("missing lockfile findings: %+v", got)
				}
			})
		}
	}
}

func TestComposerPlatformOnlyDoesNotRequireLockfile(t *testing.T) {
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "composer.json"), `{"type":"project","require":{"ext-json":"*","lib-curl":"*","php":"^8","php-64bit":"*","php-debug":"*","php-ipv6":"*","php-zts":"*","composer":"*","composer-plugin-api":"*","composer-runtime-api":"*"}}`)
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	if source := sourceForPath(t, result, "composer.json"); source.Analysis.Presence != PresenceAbsent || len(source.Dependencies) != 0 {
		t.Fatalf("unexpected source: %+v", source)
	}
	if got := findingsForCheck(result.Findings, "php-composer-lockfile-missing-for-application"); len(got) != 0 {
		t.Fatalf("unexpected finding: %+v", got)
	}
}

func TestCargoLegacyDependencyTables(t *testing.T) {
	for _, edition := range []string{"", "2015", "2018", "2021", "2024"} {
		for _, group := range []string{"dev_dependencies", "build_dependencies", "dev-dependencies", "build-dependencies"} {
			for _, target := range []string{"", "cfg(unix)"} {
				t.Run(edition+"/"+group+"/"+target, func(t *testing.T) {
					root := t.TempDir()
					header := "[package]\nname='app'\nversion='1.0.0'\n"
					if edition != "" {
						header += "edition='" + edition + "'\n"
					}
					sourceGroup := group
					if target != "" {
						sourceGroup = "target.'" + target + "'." + group
					}
					mustWriteFile(t, filepath.Join(root, "Cargo.toml"), header+"["+sourceGroup+"]\nserde='1'\n")
					mustWriteFile(t, filepath.Join(root, "src/main.rs"), "fn main() {}\n")
					result, err := Scan(root, nil, mustLoadDefaultRules(t))
					if err != nil {
						t.Fatal(err)
					}
					source := sourceForPath(t, result, "Cargo.toml")
					legacy := group == "dev_dependencies" || group == "build_dependencies"
					if edition == "2024" && legacy {
						if len(source.Dependencies) != 0 || source.Analysis.Extraction == ExtractionComplete || len(source.Diagnostics) == 0 {
							t.Fatalf("expected warning for unsupported alias: %+v", source)
						}
						return
					}
					if len(source.Dependencies) != 1 {
						t.Fatalf("expected dependency: %+v", source)
					}
					dep := source.Dependencies[0]
					wantGroup := group
					if target != "" {
						wantGroup = "target." + target + "." + group
					}
					wantScope := ScopeTest
					if group == "build_dependencies" || group == "build-dependencies" {
						wantScope = ScopeBuild
					}
					if dep.Name != "serde" || dep.VersionConstraint != "1" || dep.SourceGroup != wantGroup || dep.Scope != wantScope || dep.Relationship != RelationshipDirect || (target != "" && dep.Attributes["target"] != target) {
						t.Fatalf("unexpected dependency: %+v", dep)
					}
					if got := findingsForCheck(result.Findings, "rust-cargo-lockfile-missing-for-application"); len(got) != 1 {
						t.Fatalf("missing lockfile finding: %+v", got)
					}
				})
			}
		}
	}
}

func TestCargoModernTableTakesPrecedence(t *testing.T) {
	for _, target := range []string{"", "target.'cfg(unix)'."} {
		content := "[package]\nname='app'\nversion='1.0.0'\nedition='2021'\n[" + target + "dev_dependencies]\nold='1'\n[" + target + "dev-dependencies]\nnew='2'\n"
		got, err := (cargoManifestParser{}).Analyze("Cargo.toml", []byte(content))
		if err != nil {
			t.Fatal(err)
		}
		if len(got.Dependencies) != 1 || got.Dependencies[0].Name != "new" {
			t.Fatalf("expected modern table precedence: %+v", got)
		}
	}
}

func TestCargo2024AliasPreservesModernDependencies(t *testing.T) {
	content := "[package]\nname='app'\nversion='1.0.0'\nedition='2024'\n[dependencies]\nserde='1'\n[dev_dependencies]\nold='1'\n"
	got, err := (cargoManifestParser{}).Analyze("Cargo.toml", []byte(content))
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Dependencies) != 1 || got.Dependencies[0].Name != "serde" || got.Analysis.Extraction != ExtractionPartial || !slices.ContainsFunc(got.Diagnostics, func(d Diagnostic) bool { return d.Severity == DiagnosticWarning }) {
		t.Fatalf("expected preserved dependency and warning: %+v", got)
	}
}

func TestCargoLegacyTablesRespectLockfileAndApplicationRole(t *testing.T) {
	for _, tc := range []struct {
		name        string
		application bool
		lockfile    bool
	}{
		{name: "locked application", application: true, lockfile: true},
		{name: "library"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			mustWriteFile(t, filepath.Join(root, "Cargo.toml"), "[package]\nname='app'\nversion='1.0.0'\nedition='2021'\n[dev_dependencies]\nserde='1'\n")
			if tc.application {
				mustWriteFile(t, filepath.Join(root, "src/main.rs"), "fn main() {}\n")
			}
			if tc.lockfile {
				mustWriteFile(t, filepath.Join(root, "Cargo.lock"), "version=4\n")
			}
			result, err := Scan(root, nil, mustLoadDefaultRules(t))
			if err != nil {
				t.Fatal(err)
			}
			if deps := sourceForPath(t, result, "Cargo.toml").Dependencies; len(deps) != 1 {
				t.Fatalf("expected legacy dependency: %+v", deps)
			}
			if got := findingsForCheck(result.Findings, "rust-cargo-lockfile-missing-for-application"); len(got) != 0 {
				t.Fatalf("unexpected finding: %+v", got)
			}
		})
	}
}
