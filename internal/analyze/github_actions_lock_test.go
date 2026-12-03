package analyze

import (
	"fmt"
	"strings"
	"testing"
)

func TestGithubActionsLockVersions(t *testing.T) {
	const sha = "11d5960a326750d5838078e36cf38b85af677262"
	for _, tc := range []struct{ version, key, refField string }{
		{"v0.0.1", "Actions/Checkout@v4:sha1-" + sha, "tag"},
		{"v0.0.2", "Actions/Checkout@v4", "ref"},
		{"v0.0.3", "Actions/Checkout@v4", "ref"},
	} {
		t.Run(tc.version, func(t *testing.T) {
			content := fmt.Sprintf(`version: %s
dependencies:
  %s:
    %s: v4
    commit: sha1-%s
    owner_id: 44036562
    repo_id: 197814629
`, tc.version, tc.key, tc.refField, sha)
			result, err := (githubActionsLockParser{}).Analyze("actions.lock", []byte(content))
			if err != nil {
				t.Fatal(err)
			}
			if !result.Recognized || result.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete}) || len(result.Dependencies) != 1 {
				t.Fatalf("result = %+v", result)
			}
			dependency := result.Dependencies[0]
			if dependency.Raw != "actions/checkout@v4" || dependency.Version != sha || dependency.VersionConstraint != "" || dependency.Attributes["source_ref"] != "v4" {
				t.Fatalf("dependency = %+v", dependency)
			}
			wantURL := ""
			if tc.version != "v0.0.3" {
				wantURL = "https://github.com/actions/checkout"
			}
			if dependency.Attributes["source_url"] != wantURL {
				t.Fatalf("source URL = %q, want %q", dependency.Attributes["source_url"], wantURL)
			}
		})
	}
}

func TestGithubActionsLockEmpty(t *testing.T) {
	for _, content := range []string{"version: v0.0.2\n", "version: v0.0.3\n", "version: v0.0.3\ndependencies: {}\n"} {
		result, err := (githubActionsLockParser{}).Analyze("actions.lock", []byte(content))
		if err != nil {
			t.Fatal(err)
		}
		if !result.Recognized || result.Analysis != (SourceAnalysis{Presence: PresenceAbsent, Extraction: ExtractionComplete}) || len(result.Dependencies) != 0 {
			t.Fatalf("result = %+v", result)
		}
	}
}

func TestGithubActionsLockUnsupportedVersion(t *testing.T) {
	result, err := (githubActionsLockParser{}).Analyze("actions.lock", []byte("version: v1.0.0"))
	if err != nil || result.Analysis != identifiedAnalysis() || len(result.Diagnostics) != 1 {
		t.Fatalf("result = %+v, error = %v", result, err)
	}
}

func TestGithubActionsLockRejectsMalformedFile(t *testing.T) {
	content := `version: v0.0.3
dependencies:
  actions/checkout@v4:
    ref: v4
    commit: sha1-11d5960a326750d5838078e36cf38b85af677262
    owner_id: 44036562
    repo_id: 197814629
  broken/action@v1:
    ref: v1
    commit: invalid
    owner_id: 1
    repo_id: 2
`
	result, err := (githubActionsLockParser{}).Analyze("actions.lock", []byte(content))
	if err == nil || !strings.Contains(err.Error(), "line 10, column") || len(result.Dependencies) != 0 {
		t.Fatalf("result = %+v, error = %v", result, err)
	}
}
