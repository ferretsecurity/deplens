package analyze

import (
	"fmt"
	"path/filepath"
	"reflect"
	"testing"
)

func TestScanUnsupportedCargoAndNixLockfileVersions(t *testing.T) {
	rules := mustLoadDefaultRules(t)
	for _, format := range []struct {
		path, manager, detector string
		versions                []int
		withDependency          string
		withoutDependency       []string
		wantDependency          DependencyReference
	}{
		{
			path: "Cargo.lock", manager: "Cargo", detector: "rust-cargo-lock",
			versions:          []int{-1, 0, 1, 2, 5, 99},
			withDependency:    "version = %d\n[[package]]\nname = 'serde'\nversion = '1.0.217'\n",
			withoutDependency: []string{"version = %d\n", "version = %d\n[[package]]\nname = 'incomplete'\n"},
			wantDependency:    DependencyReference{PackageType: "cargo", Raw: "serde@1.0.217", Name: "serde", Version: "1.0.217"},
		},
		{
			path: "flake.lock", manager: "Nix", detector: "nix-flake-lock",
			versions:       []int{-1, 0, 1, 4, 8, 99},
			withDependency: `{"version":%d,"root":"root","nodes":{"root":{"inputs":{"dep":"dep"}},"dep":{"locked":{"type":"github","owner":"acme","repo":"base","rev":"abc123"}}}}`,
			withoutDependency: []string{
				`{"version":%d,"root":"root","nodes":{"root":{}}}`,
				`{"version":%d}`,
				`{"version":%d,"root":"root","nodes":{"root":[]}}`,
			},
			wantDependency: nixFlakeLockTestDependency("acme/base", "abc123", RelationshipDirect),
		},
	} {
		for _, version := range format.versions {
			for i, template := range append([]string{format.withDependency}, format.withoutDependency...) {
				t.Run(fmt.Sprintf("%s/%d/%d", format.path, version, i), func(t *testing.T) {
					root := t.TempDir()
					mustWriteFile(t, filepath.Join(root, format.path), fmt.Sprintf(template, version))
					result, err := Scan(root, nil, rules)
					if err != nil {
						t.Fatal(err)
					}
					if len(result.Sources) != 1 {
						t.Fatalf("expected one source, got %+v", result.Sources)
					}
					source := result.Sources[0]
					wantWarning := Diagnostic{
						Severity: DiagnosticWarning,
						Code:     "unsupported-lockfile-version",
						Message:  fmt.Sprintf("%s lockfile version %d is unsupported. Dependency extraction may be incomplete.", format.manager, version),
					}
					if source.Detector != DetectorID(format.detector) || len(source.Diagnostics) != 1 || source.Diagnostics[0] != wantWarning {
						t.Fatalf("expected version warning, got %+v", source)
					}
					if i == 0 {
						if source.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionPartial}) || len(source.Dependencies) != 1 || !reflect.DeepEqual(source.Dependencies[0], format.wantDependency) {
							t.Fatalf("expected recovered reference with partial extraction, got %+v", source)
						}
					} else if source.Analysis != (SourceAnalysis{Presence: PresenceUnknown, Extraction: ExtractionUnsupported}) || len(source.Dependencies) != 0 {
						t.Fatalf("expected unknown presence without references, got %+v", source)
					}
				})
			}
		}
	}
}
