package analyze

import (
	"os"
	"path/filepath"
	"testing"
)

func TestElixirMixLockFirecrawl(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "elixir", "mix-lock-firecrawl"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	source := sourceForPath(t, result, "mix.lock")
	if source.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete}) {
		t.Fatalf("analysis = %+v", source.Analysis)
	}
	want := map[string]string{
		"earmark_parser": "1.4.44",
		"ex_doc":         "0.40.1",
		"finch":          "0.21.0",
		"hpax":           "1.0.3",
		"jason":          "1.4.4",
		"makeup":         "1.2.1",
		"makeup_elixir":  "1.0.1",
		"makeup_erlang":  "1.0.3",
		"mime":           "2.0.7",
		"mint":           "1.7.1",
		"nimble_options": "1.1.1",
		"nimble_parsec":  "1.4.2",
		"nimble_pool":    "1.1.0",
		"req":            "0.5.17",
		"telemetry":      "1.4.1",
	}
	if len(source.Dependencies) != len(want) {
		t.Fatalf("got %d dependencies, want %d", len(source.Dependencies), len(want))
	}
	for _, dep := range source.Dependencies {
		if version, ok := want[dep.Name]; !ok || dep.Version != version {
			t.Errorf("unexpected dependency %+v", dep)
		}
		if dep.PackageType != "hex" || dep.OriginKind != OriginRegistry || dep.VersionConstraint != "" || dep.Relationship != RelationshipInconclusive {
			t.Errorf("incorrect classification %+v", dep)
		}
		delete(want, dep.Name)
	}
}

func TestElixirMixLockGitAndAlias(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "elixir", "mix-lock-git"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	source := sourceForPath(t, result, "mix.lock")
	want := []DependencyReference{
		{PackageType: "hex", Name: "actual_package", Raw: "actual_package@2.1.0", Version: "2.1.0", OriginKind: OriginRegistry, Relationship: RelationshipInconclusive},
		{Name: "elixirkit", Raw: "elixirkit@6c1b3f25e7efe12305dfe62c56ed07ad55bb9cd3", Version: "6c1b3f25e7efe12305dfe62c56ed07ad55bb9cd3", OriginKind: OriginGit, Relationship: RelationshipInconclusive, Attributes: map[string]string{"source_url": "https://github.com/livebook-dev/elixirkit.git", "source_ref": "6c1b3f25e7efe12305dfe62c56ed07ad55bb9cd3", "source_ref_kind": "revision"}},
	}
	if !equalDependencies(source.Dependencies, want) {
		t.Fatalf("dependencies = %#v", source.Dependencies)
	}
}

func TestElixirMixLockOutcomes(t *testing.T) {
	for _, tc := range []struct {
		name, content string
		count         int
		extraction    ExtractionState
		presence      DependencyPresence
	}{
		{"empty", "%{}", 0, ExtractionComplete, PresenceAbsent},
		{"comments", "# comment\n%{# comment\n} # tail", 0, ExtractionComplete, PresenceAbsent},
		{"partial", `%{"ok": {:hex, :ok, "1.0"}, "bad": {:custom, "x", "1"}}`, 1, ExtractionPartial, PresencePresent},
		{"dynamic", `%{"bad": {:hex, :bad, System.cmd("echo", [])}}`, 0, ExtractionUnsupported, PresencePresent},
		{"interpolation", `%{"bad": {:hex, :bad, "#{File.read!(\"secret\")}"}}`, 0, ExtractionUnsupported, PresencePresent},
		{"truncated", `%{"bad": {:hex, :bad, "1.0"}`, 0, ExtractionFailed, PresenceUnknown},
		{"mismatched", `%{"bad": {:hex, :bad, "1.0"]}}`, 0, ExtractionFailed, PresenceUnknown},
		{"not a map", `IO.puts("run")`, 0, ExtractionFailed, PresenceUnknown},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			if err := os.WriteFile(filepath.Join(root, "mix.lock"), []byte(tc.content), 0600); err != nil {
				t.Fatal(err)
			}
			result, err := Scan(root, nil, mustLoadDefaultRules(t))
			if err != nil {
				t.Fatal(err)
			}
			source := sourceForPath(t, result, "mix.lock")
			if source.Analysis.Extraction != tc.extraction || source.Analysis.Presence != tc.presence || len(source.Dependencies) != tc.count {
				t.Fatalf("source = %+v", source)
			}
		})
	}
}
