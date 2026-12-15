package analyze

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestScanUnsupportedOtherLockfileVersions(t *testing.T) {
	rules := mustLoadDefaultRules(t)
	for _, tc := range []struct {
		name, path, detector, manager, version, fields, wantRaw string
	}{
		{"deno top-level", "deno.lock", "deno-lock", "Deno", `"6"`, `"npm":{"foo@1.0.0":{}}`, "foo@1.0.0"},
		{"deno nested", "deno.lock", "deno-lock", "Deno", `"6"`, `"packages":{"jsr":{"foo@1.0.0":{}}}`, "foo@1.0.0"},
		{"deno remote", "deno.lock", "deno-lock", "Deno", `"6"`, `"remote":{"https://example.test/mod.ts":"hash"}`, "https://example.test/mod.ts"},
		{"nuget", "packages.lock.json", "dotnet-packages-lock", "NuGet", `3`, `"dependencies":{"net8.0":{"foo":{"type":"Direct","resolved":"1.0.0"}}}`, "foo@1.0.0"},
		{"swift pins", "Package.resolved", "swift-package-resolved", "Swift", `4`, `"pins":[{"identity":"foo","location":"https://example.test/foo","state":{"version":"1.0.0","revision":"abc"}}]`, "foo@1.0.0"},
		{"swift object", "Package.resolved", "swift-package-resolved", "Swift", `4`, `"object":{"pins":[{"package":"foo","repositoryURL":"https://example.test/foo","state":{"version":"1.0.0","revision":"abc"}}]}`, "foo@1.0.0"},
		{"conan requirements", "conan.lock", "cpp-conan-lock", "Conan", `"0.6"`, `"requires":["foo/1.0.0"]`, "foo/1.0.0"},
		{"conan graph", "conan.lock", "cpp-conan-lock", "Conan", `"0.6"`, `"graph_lock":{"nodes":{"1":{"ref":"foo/1.0.0"}}}`, "foo/1.0.0"},
		{"pixi future", "pixi.lock", "python-pixi-lock", "Pixi", `8`, "environments: {default: {packages: {linux-64: [{pypi: https://example.test/foo.whl}]}}}\npackages: [{pypi: https://example.test/foo.whl, name: foo, version: '1.0.0'}]\n", "foo==1.0.0"},
		{"pixi legacy", "pixi.lock", "python-pixi-lock", "Pixi", `6`, "environments: {default: {packages: {linux-64: [{pypi: https://example.test/foo.whl}]}}}\npackages: [{pypi: https://example.test/foo.whl, name: foo, version: '1.0.0'}]\n", "foo==1.0.0"},
		{"crystal", "shard.lock", "crystal-shard-lock", "Crystal Shard", `3.0`, "shards: {foo: {git: 'https://example.test/foo', version: '1.0.0'}}\n", "foo@1.0.0"},
		{"buf name", "buf.lock", "buf-lock", "Buf", `v3`, "deps: [{name: buf.build/acme/foo, commit: abc}]\n", "buf.build/acme/foo@abc"},
		{"buf legacy", "buf.lock", "buf-lock", "Buf", `v1beta1`, "deps: [{remote: buf.build, owner: acme, repository: foo, commit: abc}]\n", "buf.build/acme/foo@abc"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, recover := range []bool{false, true} {
				t.Run(fmt.Sprint(recover), func(t *testing.T) {
					fields := tc.fields
					if !recover {
						fields = ""
					}
					content := "version: " + tc.version + "\n" + fields
					if strings.HasSuffix(tc.path, ".json") || tc.path == "Package.resolved" || tc.path == "conan.lock" || tc.path == "deno.lock" {
						content = `{"version":` + tc.version
						if fields != "" {
							content += "," + fields
						}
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
					if source.Detector != DetectorID(tc.detector) {
						t.Fatalf("detector = %q, want %q", source.Detector, tc.detector)
					}
					want := SourceAnalysis{Presence: PresenceUnknown, Extraction: ExtractionUnsupported}
					if recover {
						want = SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionPartial}
						if len(source.Dependencies) != 1 || source.Dependencies[0].Raw != tc.wantRaw {
							t.Fatalf("dependencies = %+v, want %q", source.Dependencies, tc.wantRaw)
						}
					} else if len(source.Dependencies) != 0 {
						t.Fatalf("unexpected dependencies: %+v", source.Dependencies)
					}
					if source.Analysis != want {
						t.Fatalf("analysis = %+v, want %+v", source.Analysis, want)
					}
					message := fmt.Sprintf("%s lockfile version %s is unsupported. Dependency extraction may be incomplete.", tc.manager, strings.Trim(tc.version, `"`))
					if len(source.Diagnostics) != 1 || source.Diagnostics[0] != (Diagnostic{Severity: DiagnosticWarning, Code: "unsupported-lockfile-version", Message: message}) {
						t.Fatalf("diagnostics = %+v", source.Diagnostics)
					}
				})
			}
		})
	}
}

func TestOtherLockfileVersionBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name        string
		parser      sourceAnalyzer
		template    string
		supported   []string
		unsupported []string
		malformed   string
	}{
		{"Deno", denoLockParser{}, `{"version":VERSION}`, []string{`"1"`, `"2"`, `"3"`, `"4"`, `"5"`}, []string{`"0"`, `"6"`, `"99"`}, `1`},
		{"NuGet", dotnetPackagesLockParser{}, `{"version":VERSION}`, []string{"1", "2"}, []string{"0", "-1", "3", "99"}, `"3"`},
		{"Swift", swiftPackageResolvedParser{}, `{"version":VERSION,"object":{"pins":[]}}`, []string{"1", "2", "3"}, []string{"0", "-1", "4", "99"}, `"4"`},
		{"Conan", conanLockParser{}, `{"version":VERSION,"graph_lock":{"nodes":{}}}`, []string{`"0.4"`, `"0.5"`}, []string{`"0.3"`, `"0.6"`, `"99"`}, `0.6`},
		{"Pixi", pixiLockParser{}, "version: VERSION\nenvironments: {}\npackages: []\n", []string{"7"}, []string{"0", "-1", "1", "2", "3", "4", "5", "6", "8", "99"}, "[]"},
		{"Crystal", crystalShardLockParser{}, "version: VERSION\nshards: {}\n", []string{"1.0", "2.0"}, []string{"0.0", "1.1", "2.1", "3.0", "99"}, "[]"},
		{"Buf", bufLockParser{}, "version: VERSION\ndeps: []\n", []string{"v1", "v2"}, []string{"v1beta1", "v0", "v3", "v99"}, "[]"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, version := range append(append([]string{}, tc.supported...), tc.unsupported...) {
				t.Run(version, func(t *testing.T) {
					result, err := tc.parser.Analyze("lock", []byte(strings.ReplaceAll(tc.template, "VERSION", version)))
					if err != nil {
						t.Fatal(err)
					}
					if slices.Contains(tc.unsupported, version) {
						if !result.Recognized || result.Analysis != identifiedAnalysis() || len(result.Diagnostics) != 1 || result.Diagnostics[0].Code != "unsupported-lockfile-version" {
							t.Fatalf("expected version warning and unknown presence: %+v", result)
						}
					} else if len(result.Diagnostics) != 0 || (tc.name != "Pixi" && (!result.Recognized || result.Analysis != completeAnalysis(nil))) || (tc.name == "Pixi" && result.Recognized) {
						t.Fatalf("changed supported empty behavior: %+v", result)
					}
				})
			}
			for _, version := range []string{"null", `""`, "missing"} {
				content := strings.ReplaceAll(tc.template, "VERSION", version)
				if version == "missing" {
					content = strings.ReplaceAll(strings.ReplaceAll(tc.template, `"version":VERSION,`, ""), `"version":VERSION`, "")
					if !strings.HasPrefix(tc.template, "{") {
						content = strings.ReplaceAll(tc.template, "version: VERSION\n", "")
					}
				}
				if version == `""` && (tc.name == "Swift" || tc.name == "NuGet") {
					continue
				}
				result, err := tc.parser.Analyze("lock", []byte(content))
				if err != nil || result.Recognized || len(result.Diagnostics) != 0 {
					t.Fatalf("changed %s version behavior: %+v, %v", version, result, err)
				}
			}
			result, err := tc.parser.Analyze("lock", []byte(strings.ReplaceAll(tc.template, "VERSION", tc.malformed)))
			if tc.name == "Pixi" {
				if err != nil || result.Recognized {
					t.Fatalf("changed malformed Pixi version behavior: %+v, %v", result, err)
				}
			} else if err == nil {
				t.Fatal("expected malformed version to fail")
			}
		})
	}
}

func TestUnsupportedOtherLockfilesKeepIncompleteDiagnostics(t *testing.T) {
	for _, tc := range []struct {
		name    string
		parser  sourceAnalyzer
		content string
	}{
		{"NuGet", dotnetPackagesLockParser{}, `{"version":3,"dependencies":{"net8.0":{"foo":{"type":"Direct"}}}}`},
		{"Swift", swiftPackageResolvedParser{}, `{"version":4,"pins":[{"identity":"foo","location":"https://example.test/foo"}]}`},
		{"Conan", conanLockParser{}, `{"version":"0.6","requires":["invalid"]}`},
		{"Pixi", pixiLockParser{}, "version: 8\nenvironments: {default: {packages: {linux-64: [{pypi: https://example.test/foo.whl}]}}}\npackages: []\n"},
		{"Crystal", crystalShardLockParser{}, "version: 3.0\nshards: {foo: {}}\n"},
		{"Buf", bufLockParser{}, "version: v3\ndeps: [{name: buf.build/acme/foo}]\n"},
		{"Buf conflicting names", bufLockParser{}, "version: v3\ndeps: [{name: buf.build/acme/foo, remote: buf.build, owner: acme, repository: bar, commit: abc}]\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result, err := tc.parser.Analyze("lock", []byte(tc.content))
			if err != nil {
				t.Fatal(err)
			}
			if !result.Recognized || result.Analysis != identifiedAnalysis() || len(result.Dependencies) != 0 {
				t.Fatalf("expected unknown presence without trustworthy references: %+v", result)
			}
			if len(result.Diagnostics) != 2 || result.Diagnostics[0].Code != incompleteExtractionCode || result.Diagnostics[1].Code != "unsupported-lockfile-version" {
				t.Fatalf("expected both diagnostics: %+v", result.Diagnostics)
			}
		})
	}
}

func TestUnsupportedOtherLockfilesWithoutKnownLayouts(t *testing.T) {
	for _, tc := range []struct {
		name    string
		parser  sourceAnalyzer
		content string
	}{
		{"NuGet v3 alias layout", dotnetPackagesLockParser{}, `{"version":3,"net8.0":{"framework":"net8.0","dependencies":{"foo":{"type":"Direct","resolved":"1.0.0"}}}}`},
		{"Pixi legacy package metadata", pixiLockParser{}, "version: 4\nenvironments: {default: {packages: {linux-64: [{pypi: https://example.test/foo.whl}]}}}\npackages: [{kind: pypi, url: https://example.test/foo.whl, name: foo, version: '1.0.0'}]\n"},
		{"Deno invalid package identity", denoLockParser{}, `{"version":"6","npm":{"foo":{}}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result, err := tc.parser.Analyze("lock", []byte(tc.content))
			if err != nil {
				t.Fatal(err)
			}
			if !result.Recognized || result.Analysis != identifiedAnalysis() || len(result.Dependencies) != 0 {
				t.Fatalf("expected unknown presence without known references: %+v", result)
			}
			if result.Diagnostics[len(result.Diagnostics)-1].Code != "unsupported-lockfile-version" {
				t.Fatalf("missing version warning: %+v", result.Diagnostics)
			}
		})
	}
}
