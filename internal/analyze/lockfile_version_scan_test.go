package analyze

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestScanLockfileSchemaVersions(t *testing.T) {
	rules := mustLoadDefaultRules(t)
	for _, tc := range []struct {
		path, supported, unsupported, fields, name string
	}{
		{"deno.lock", `"5"`, `"99"`, `"npm":{"foo@1.2.3":{}}`, "foo"},
		{"packages.lock.json", "2", "99", `"dependencies":{"net8.0":{"foo":{"type":"Direct","resolved":"1.2.3"}}}`, "foo"},
		{"Package.resolved", "3", "99", `"pins":[{"identity":"foo","location":"https://example.com/foo","state":{"revision":"abc","version":"1.2.3"}}]`, "foo"},
		{"Package.resolved", "1", "0", `"object":{"pins":[{"package":"foo","repositoryURL":"https://example.com/foo","state":{"revision":"abc","version":"1.2.3"}}]}`, "foo"},
		{"conan.lock", `"0.5"`, `"0.99"`, `"requires":["foo/1.2.3"]`, "foo"},
		{"conan.lock", `"0.4"`, `"0.99"`, `"graph_lock":{"nodes":{"1":{"ref":"foo/1.2.3"}}}`, "foo"},
		{"pixi.lock", "7", "8", `"environments":{"default":{"packages":{"linux-64":[{"pypi":"https://packages.example/foo.whl"}]}}},"packages":[{"pypi":"https://packages.example/foo.whl","name":"foo","version":"1.2.3"}]`, "foo"},
		{"shard.lock", `"2.0"`, `"99.0"`, `"shards":{"foo":{"github":"org/foo","version":"1.2.3"}}`, "foo"},
		{"buf.lock", `"v2"`, `"v99"`, `"deps":[{"name":"buf.build/org/foo","commit":"1.2.3"}]`, "buf.build/org/foo"},
		{"buf.lock", `"v1"`, `"v99"`, `"deps":[{"remote":"buf.build","owner":"org","repository":"foo","commit":"1.2.3"}]`, "buf.build/org/foo"},
	} {
		t.Run(tc.path+"/"+tc.supported, func(t *testing.T) {
			root := t.TempDir()
			write := func(dir, body string) { mustWriteFile(t, filepath.Join(root, dir, tc.path), "{"+body+"}") }
			write("supported", `"version":`+tc.supported+","+tc.fields)
			write("partial", `"version":`+tc.unsupported+","+tc.fields)
			write("unknown", `"version":`+tc.unsupported)
			write("missing", tc.fields)
			write("null", `"version":null,`+tc.fields)
			write("broken", `"version":[`)
			result, err := Scan(root, nil, rules)
			if err != nil {
				t.Fatal(err)
			}
			if len(result.Sources) != 4 {
				t.Fatalf("expected supported, partial, unknown and broken sources, got %+v", result.Sources)
			}
			broken := sourceForPath(t, result, "broken/"+tc.path)
			if broken.Analysis.Extraction != ExtractionFailed {
				t.Fatalf("malformed file: %+v", broken)
			}
			for dir, analysis := range map[string]SourceAnalysis{
				"supported": {Presence: PresencePresent, Extraction: ExtractionComplete},
				"partial":   {Presence: PresencePresent, Extraction: ExtractionPartial},
				"unknown":   {Presence: PresenceUnknown, Extraction: ExtractionUnsupported},
			} {
				source := sourceForPath(t, result, dir+"/"+tc.path)
				if source.Analysis != analysis {
					t.Fatalf("%s: got %+v, want %+v", dir, source, analysis)
				}
				if dir == "unknown" {
					if len(source.Dependencies) != 0 {
						t.Fatalf("unexpected dependencies: %+v", source)
					}
				} else if len(source.Dependencies) != 1 || source.Dependencies[0].Name != tc.name || source.Dependencies[0].Version != "1.2.3" {
					t.Fatalf("%s: unexpected dependencies: %+v", dir, source)
				}
				if dir == "supported" {
					if len(source.Diagnostics) != 0 {
						t.Fatalf("unexpected diagnostics: %+v", source)
					}
					continue
				}
				if len(source.Diagnostics) != 1 || source.Diagnostics[0].Code != "unsupported-lockfile-version" || source.Diagnostics[0].Severity != DiagnosticWarning || !strings.Contains(source.Diagnostics[0].Message, strings.Trim(tc.unsupported, `"`)) {
					t.Fatalf("%s: expected version warning, got %+v", dir, source)
				}
			}
		})
	}
}
