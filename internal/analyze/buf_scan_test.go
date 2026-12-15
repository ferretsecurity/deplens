package analyze

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestBufManifestUnknownVersions(t *testing.T) {
	cases := []struct {
		name string
		body string
		want []DependencyReference
	}{
		{
			name: "deps",
			body: "deps: [' buf.build/googleapis/googleapis ', ' ']\n",
			want: []DependencyReference{
				{PackageType: "generic", Raw: "buf.build/googleapis/googleapis", Name: "buf.build/googleapis/googleapis", SourceGroup: "deps", OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeRuntime},
			},
		},
		{
			name: "modules",
			body: "modules: [{path: ' proto '}, {path: ' '}]\n",
			want: []DependencyReference{
				{PackageType: "generic", Raw: "proto", Name: "proto", SourceGroup: "modules", OriginKind: OriginWorkspace, Relationship: RelationshipInconclusive},
			},
		},
		{
			name: "deps and modules",
			body: "deps: [buf.build/googleapis/googleapis]\nmodules: [{path: proto}]\nimports: [unreadable]\n",
			want: []DependencyReference{
				{PackageType: "generic", Raw: "buf.build/googleapis/googleapis", Name: "buf.build/googleapis/googleapis", SourceGroup: "deps", OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeRuntime},
				{PackageType: "generic", Raw: "proto", Name: "proto", SourceGroup: "modules", OriginKind: OriginWorkspace, Relationship: RelationshipInconclusive},
			},
		},
		{name: "unrecognized layout", body: "imports: [buf.build/googleapis/googleapis]\n"},
		{name: "no declarations"},
		{name: "empty declarations", body: "deps: []\nmodules: []\n"},
		{name: "blank declarations", body: "deps: [' ']\nmodules: [{path: ' '}]\n"},
	}
	ruleset := mustLoadDefaultRules(t)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "buf.yaml"), []byte("version: v99\n"+tc.body), 0o600); err != nil {
				t.Fatal(err)
			}
			result, err := Scan(dir, nil, ruleset)
			if err != nil {
				t.Fatal(err)
			}
			if len(result.Sources) != 1 {
				t.Fatalf("sources = %+v, want one", result.Sources)
			}
			source := result.Sources[0]
			wantAnalysis := SourceAnalysis{Presence: PresenceUnknown, Extraction: ExtractionUnsupported}
			if len(tc.want) > 0 {
				wantAnalysis = SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionPartial}
			}
			if source.Detector != "buf" || source.Analysis != wantAnalysis {
				t.Fatalf("source = %+v, want analysis %+v", source, wantAnalysis)
			}
			if len(source.Dependencies) != len(tc.want) || len(tc.want) > 0 && !reflect.DeepEqual(source.Dependencies, tc.want) {
				t.Fatalf("dependencies = %#v, want %#v", source.Dependencies, tc.want)
			}
			wantWarnings := []Diagnostic{{Severity: DiagnosticWarning, Code: "unsupported-manifest-version", Message: "Buf manifest version v99 is unsupported. Dependency extraction may be incomplete."}}
			if !reflect.DeepEqual(source.Diagnostics, wantWarnings) {
				t.Fatalf("diagnostics = %+v, want %+v", source.Diagnostics, wantWarnings)
			}
		})
	}
}

func TestBufManifestVersionRecognitionAndMalformedInput(t *testing.T) {
	type testCase struct {
		name       string
		content    string
		wantSource bool
		analysis   SourceAnalysis
	}
	cases := []testCase{
		{name: "missing version", content: "deps: [buf.build/googleapis/googleapis]\nmodules: [{path: proto}]\n"},
		{name: "empty version", content: "version: ''\ndeps: [buf.build/googleapis/googleapis]\n"},
		{name: "empty document"},
		{name: "malformed version", content: "version: [v1]", wantSource: true, analysis: SourceAnalysis{Presence: PresenceUnknown, Extraction: ExtractionFailed}},
	}
	for _, version := range []string{"v1beta1", "v1", "v2", "v99"} {
		if version != "v99" {
			cases = append(cases, testCase{version + " empty", "version: " + version + "\ndeps: []\nmodules: []\nbuild: {roots: [proto]}\n", true, SourceAnalysis{Presence: PresenceAbsent, Extraction: ExtractionComplete}})
		}
		for _, body := range []string{"deps: [", "deps: [{name: broken}]", "modules: [proto]"} {
			cases = append(cases, testCase{version + " malformed " + body, "version: " + version + "\n" + body, true, SourceAnalysis{Presence: PresenceUnknown, Extraction: ExtractionFailed}})
		}
	}
	ruleset := mustLoadDefaultRules(t)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "buf.yaml"), []byte(tc.content), 0o600); err != nil {
				t.Fatal(err)
			}
			result, err := Scan(dir, nil, ruleset)
			if err != nil {
				t.Fatal(err)
			}
			if !tc.wantSource {
				if len(result.Sources) != 0 {
					t.Fatalf("sources = %+v, want none", result.Sources)
				}
				return
			}
			if len(result.Sources) != 1 {
				t.Fatalf("sources = %+v, want one", result.Sources)
			}
			source := result.Sources[0]
			if source.Detector != "buf" || source.Analysis != tc.analysis || len(source.Dependencies) != 0 {
				t.Fatalf("source = %+v, want analysis %+v without dependencies", source, tc.analysis)
			}
			if tc.analysis.Extraction == ExtractionFailed {
				if len(source.Diagnostics) != 1 || source.Diagnostics[0].Severity != DiagnosticError || !strings.Contains(source.Diagnostics[0].Message, "parse Buf manifest") {
					t.Fatalf("diagnostics = %+v, want parse error", source.Diagnostics)
				}
			} else if len(source.Diagnostics) != 0 {
				t.Fatalf("diagnostics = %+v, want none", source.Diagnostics)
			}
		})
	}
}
