package analyze

import (
	"fmt"
	"strings"
	"testing"
)

func TestGithubActionsLockVersions(t *testing.T) {
	for _, version := range []string{"v0.0.2", "v0.0.3"} {
		t.Run(version, func(t *testing.T) {
			content := fmt.Sprintf("version: %s\ndependencies:\n  actions/checkout@v4:\n    ref: v4\n    commit: sha1-11d5960a326750d5838078e36cf38b85af677262\n", version)
			result, err := (githubActionsLockParser{}).Analyze("actions.lock", []byte(content))
			if err != nil {
				t.Fatal(err)
			}
			if !result.Recognized || result.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete}) || len(result.Dependencies) != 1 {
				t.Fatalf("result = %+v", result)
			}
			dependency := result.Dependencies[0]
			if dependency.Version != "11d5960a326750d5838078e36cf38b85af677262" || dependency.VersionConstraint != "" || dependency.Attributes["source_ref"] != "v4" {
				t.Fatalf("dependency = %+v", dependency)
			}
			wantURL := ""
			if version == "v0.0.2" {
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
	for _, version := range []string{"", "v0.0.1", "v0.0.4"} {
		t.Run(version, func(t *testing.T) {
			result, err := (githubActionsLockParser{}).Analyze("actions.lock", []byte(fmt.Sprintf("version: %q\n", version)))
			if err != nil {
				t.Fatal(err)
			}
			if !result.Recognized || result.Analysis != (SourceAnalysis{Presence: PresenceUnknown, Extraction: ExtractionUnsupported}) || len(result.Dependencies) != 0 || len(result.Diagnostics) != 1 {
				t.Fatalf("result = %+v", result)
			}
			if !strings.Contains(result.Diagnostics[0].Message, "unsupported GitHub Actions lockfile version") {
				t.Fatalf("diagnostic = %+v", result.Diagnostics[0])
			}
		})
	}
}

func TestGithubActionsLockMalformedEntriesPreserveSiblings(t *testing.T) {
	valid := "    ref: v1\n    commit: sha1-11d5960a326750d5838078e36cf38b85af677262\n"
	tests := []struct {
		name  string
		key   string
		entry string
	}{
		{name: "non-mapping entry", key: "broken/action@v1", entry: "    - invalid\n"},
		{name: "wrong field type", key: "broken/action@v1", entry: "    ref: [v1]\n"},
		{name: "missing ref", key: "broken/action@v1", entry: "    commit: sha1-11d5960a326750d5838078e36cf38b85af677262\n"},
		{name: "missing commit", key: "broken/action@v1", entry: "    ref: v1\n"},
		{name: "bare commit", key: "broken/action@v1", entry: "    ref: v1\n    commit: 11d5960a326750d5838078e36cf38b85af677262\n"},
		{name: "short commit", key: "broken/action@v1", entry: "    ref: v1\n    commit: sha1-11d5960\n"},
		{name: "non-hexadecimal commit", key: "broken/action@v1", entry: "    ref: v1\n    commit: sha1-11d5960a326750d5838078e36cf38b85af67726z\n"},
		{name: "invalid key", key: "broken", entry: valid},
		{name: "local path", key: "./action@v1", entry: valid},
		{name: "subpath", key: "broken/action/setup@v1", entry: valid},
		{name: "hostname URL", key: "broken/action@v1", entry: valid + "    hostname: https://github.com\n"},
		{name: "hostname whitespace", key: "broken/action@v1", entry: valid + "    hostname: ' github.com '\n"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			content := "version: v0.0.3\ndependencies:\n  actions/checkout@v4:\n" + valid + "  " + test.key + ":\n" + test.entry
			result, err := (githubActionsLockParser{}).Analyze("actions.lock", []byte(content))
			if err != nil {
				t.Fatal(err)
			}
			if !result.Recognized || result.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionPartial}) || len(result.Dependencies) != 1 || len(result.Diagnostics) != 1 {
				t.Fatalf("result = %+v", result)
			}
			if result.Dependencies[0].Raw != "actions/checkout@v4" || result.Diagnostics[0].Code != incompleteExtractionCode || result.Diagnostics[0].Severity != DiagnosticWarning {
				t.Fatalf("result = %+v", result)
			}
		})
	}
}

func TestGithubActionsLockMalformedDocument(t *testing.T) {
	for _, content := range []string{"version: [", "version: v0.0.3\ndependencies: []\n", "version: v0.0.3\ndependencies: null\n"} {
		if _, err := (githubActionsLockParser{}).Analyze("actions.lock", []byte(content)); err == nil {
			t.Fatalf("expected error for %q", content)
		}
	}
}
