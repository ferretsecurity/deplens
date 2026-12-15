package analyze

import (
	"fmt"
	"path/filepath"
	"testing"
)

func TestNixFlakeLockFixturesExtractResolvedGitHubInputs(t *testing.T) {
	ruleset := mustLoadDefaultRules(t)
	tests := []struct {
		fixture string
		want    []DependencyReference
	}{
		{
			fixture: "flake-lock-root-and-transitive",
			want: []DependencyReference{
				nixFlakeLockTestDependency("acme/app", "1111111111111111111111111111111111111111", RelationshipDirect),
				nixFlakeLockTestDependency("acme/base", "2222222222222222222222222222222222222222", RelationshipDirect),
				nixFlakeLockTestDependency("acme/systems", "3333333333333333333333333333333333333333", RelationshipTransitive),
			},
		},
		{
			fixture: "flake-lock-input-follow",
			want: []DependencyReference{
				nixFlakeLockTestDependency("acme/base", "4444444444444444444444444444444444444444", RelationshipDirect),
				nixFlakeLockTestDependency("acme/library", "5555555555555555555555555555555555555555", RelationshipTransitive),
				nixFlakeLockTestDependency("acme/parts", "6666666666666666666666666666666666666666", RelationshipDirect),
			},
		},
		{
			fixture: "flake-lock-aliased-nodes",
			want: []DependencyReference{
				nixFlakeLockTestDependency("acme/base", "7777777777777777777777777777777777777777", RelationshipDirect),
				nixFlakeLockTestDependency("acme/base", "8888888888888888888888888888888888888888", RelationshipTransitive),
				nixFlakeLockTestDependency("acme/client", "9999999999999999999999999999999999999999", RelationshipDirect),
			},
		},
	}

	for _, test := range tests {
		t.Run(test.fixture, func(t *testing.T) {
			result, err := Scan(filepath.Join("..", "..", "testdata", "nix", test.fixture), nil, ruleset)
			if err != nil {
				t.Fatalf("Scan: %v", err)
			}
			source := sourceForPath(t, result, "flake.lock")
			if source.Detector != "nix-flake-lock" || source.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete}) {
				t.Fatalf("source = %+v", source)
			}
			if !equalDependencies(source.Dependencies, test.want) {
				t.Fatalf("dependencies = %#v, want %#v", source.Dependencies, test.want)
			}
		})
	}
}

func TestNixFlakeLockSupportedVersions(t *testing.T) {
	for _, version := range []int{5, 6, 7} {
		for _, input := range []string{"", `,"dep":{"locked":{"type":"github","owner":"acme","repo":"base","rev":"abc123"}}`} {
			t.Run(fmt.Sprint(version)+input, func(t *testing.T) {
				content := fmt.Sprintf(`{"version":%d,"root":"root","nodes":{"root":{"inputs":{"dep":"dep"}}%s}}`, version, input)
				result, err := (nixFlakeLockParser{}).Analyze("flake.lock", []byte(content))
				if err != nil {
					t.Fatal(err)
				}
				wantPresence := PresenceAbsent
				wantCount := 0
				if input != "" {
					wantPresence = PresencePresent
					wantCount = 1
				}
				if !result.Recognized || result.Analysis != (SourceAnalysis{Presence: wantPresence, Extraction: ExtractionComplete}) || len(result.Diagnostics) != 0 || len(result.Dependencies) != wantCount {
					t.Fatalf("unexpected supported result: %+v", result)
				}
			})
		}
	}
}

func TestNixFlakeLockMissingAndMalformedVersions(t *testing.T) {
	for _, field := range []string{"", `"version":null,`, `"version":7,`} {
		for _, shape := range []string{`"root":"root","nodes":{"root":{}}`, `"root":"missing","nodes":{"root":{}}`, `"nodes":{}`} {
			if field == `"version":7,` && shape == `"root":"root","nodes":{"root":{}}` {
				continue
			}
			result, err := (nixFlakeLockParser{}).Analyze("flake.lock", []byte("{"+field+shape+"}"))
			if err != nil || result.Recognized || len(result.Diagnostics) != 0 {
				t.Fatalf("expected unrecognized %s%s, got %+v, %v", field, shape, result, err)
			}
		}
	}
	for _, version := range []string{`"7"`, "7.5", "true", "[]", "{"} {
		_, err := (nixFlakeLockParser{}).Analyze("flake.lock", []byte(`{"version":`+version+`}`))
		if err == nil {
			t.Fatalf("expected malformed version error for %s", version)
		}
	}
}

func TestNixFlakeLockV5SeparateInfoStillReportsIncompleteExtraction(t *testing.T) {
	content := `{"version":5,"root":"root","nodes":{"root":{"inputs":{"dep":"dep"}},"dep":{"locked":{"type":"github","owner":"acme","repo":"base"},"info":{"rev":"abc123"}}}}`
	result, err := (nixFlakeLockParser{}).Analyze("flake.lock", []byte(content))
	if err != nil {
		t.Fatal(err)
	}
	if !result.Recognized || len(result.Dependencies) != 0 || len(result.Diagnostics) != 1 || result.Diagnostics[0].Code != incompleteExtractionCode {
		t.Fatalf("expected existing incomplete extraction warning, got %+v", result)
	}
}

func TestNixFlakeLockUnsupportedVersionPreservesIncompleteDiagnostics(t *testing.T) {
	for _, recovered := range []bool{false, true} {
		nodes := `"root":{},"bad":{"locked":{"type":"git"}}`
		wantAnalysis := SourceAnalysis{Presence: PresenceUnknown, Extraction: ExtractionUnsupported}
		wantCount := 0
		if recovered {
			nodes += `,"good":{"locked":{"type":"github","owner":"acme","repo":"base","rev":"abc123"}}`
			wantAnalysis = SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionPartial}
			wantCount = 1
		}
		result, err := (nixFlakeLockParser{}).Analyze("flake.lock", []byte(`{"version":99,"root":"root","nodes":{`+nodes+`}}`))
		if err != nil {
			t.Fatal(err)
		}
		if !result.Recognized || result.Analysis != wantAnalysis || len(result.Dependencies) != wantCount || len(result.Diagnostics) != 2 || result.Diagnostics[0].Code != incompleteExtractionCode || result.Diagnostics[1].Code != "unsupported-lockfile-version" {
			t.Fatalf("expected incomplete and version warnings, got %+v", result)
		}
	}
}

func TestNixFlakeLockWithoutLockedInputsReportsCompleteEmptyResult(t *testing.T) {
	parser := nixFlakeLockParser{}
	result, err := parser.Analyze("flake.lock", []byte(`{"nodes":{"root":{"inputs":{}}},"root":"root","version":7}`))
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	if !result.Recognized || result.Analysis != (SourceAnalysis{Presence: PresenceAbsent, Extraction: ExtractionComplete}) || len(result.Dependencies) != 0 {
		t.Fatalf("result = %+v", result)
	}
}

func nixFlakeLockTestDependency(name, revision string, relationship Relationship) DependencyReference {
	return DependencyReference{
		PackageType:  "github",
		Raw:          name + "@" + revision,
		Name:         name,
		Version:      revision,
		SourceGroup:  "nodes",
		OriginKind:   OriginGit,
		Relationship: relationship,
		Scope:        ScopeRuntime,
		Attributes: map[string]string{
			"source_url":      "https://github.com/" + name,
			"source_ref":      revision,
			"source_ref_kind": "commit",
		},
	}
}
