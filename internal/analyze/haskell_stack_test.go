package analyze

import (
	"path/filepath"
	"testing"
)

func TestHaskellStackFixturesExtractDependencyReferences(t *testing.T) {
	tests := []struct {
		name     string
		fixture  string
		analysis SourceAnalysis
		want     []DependencyReference
	}{
		{
			name:     "Hackage extra dependencies",
			fixture:  "stack-extra-deps",
			analysis: SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete},
			want: []DependencyReference{
				haskellStackHackageTestDependency("api-toolkit", "1.4.2"),
				haskellStackHackageTestDependency("json-golden", "0.8.0.1"),
			},
		},
		{
			name:     "Git extra dependency",
			fixture:  "stack-git-extra-dep",
			analysis: SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete},
			want: []DependencyReference{{
				PackageType:  "generic",
				Raw:          "python-bridge@https://github.com/example/python-bridge.git",
				Name:         "python-bridge",
				SourceGroup:  "extra-deps",
				OriginKind:   OriginGit,
				Relationship: RelationshipDirect,
				Scope:        ScopeRuntime,
				Attributes: map[string]string{
					"source_url":      "https://github.com/example/python-bridge.git",
					"source_ref":      "0123456789abcdef",
					"source_ref_kind": "commit",
				},
			}},
		},
		{
			name:     "resolver only",
			fixture:  "stack-no-extra-deps",
			analysis: SourceAnalysis{Presence: PresenceAbsent, Extraction: ExtractionComplete},
			want:     []DependencyReference{},
		},
	}

	ruleset := mustLoadDefaultRules(t)
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			result, err := Scan(filepath.Join("..", "..", "testdata", "haskell", tc.fixture), nil, ruleset)
			if err != nil {
				t.Fatalf("Scan: %v", err)
			}
			source := sourceForPath(t, result, "stack.yaml")
			if source.Detector != "haskell-stack" || source.Analysis != tc.analysis {
				t.Fatalf("source = %+v", source)
			}
			if !equalDependencies(source.Dependencies, tc.want) {
				t.Fatalf("dependencies = %#v, want %#v", source.Dependencies, tc.want)
			}
		})
	}
}

func haskellStackHackageTestDependency(name, version string) DependencyReference {
	return DependencyReference{
		PackageType:       "hackage",
		Raw:               name + "@" + version,
		Name:              name,
		VersionConstraint: version,
		SourceGroup:       "extra-deps",
		OriginKind:        OriginRegistry,
		Relationship:      RelationshipDirect,
		Scope:             ScopeRuntime,
	}
}

func TestHaskellStackSnapshotSpellings(t *testing.T) {
	for _, key := range []string{"snapshot: lts-24.65", "resolver: lts-24.65", "snapshot: {url: https://example.org/lts.yaml}", "snapshot: {filepath: local.yaml}"} {
		t.Run(key, func(t *testing.T) {
			root := t.TempDir()
			mustWriteFile(t, filepath.Join(root, "stack.yaml"), key+"\nextra-deps:\n- acme-missiles-0.3\n")
			result, err := Scan(root, nil, mustLoadDefaultRules(t))
			if err != nil {
				t.Fatal(err)
			}
			source := sourceForPath(t, result, "stack.yaml")
			if source.Detector != "haskell-stack" || source.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete}) || !equalDependencies(source.Dependencies, []DependencyReference{haskellStackHackageTestDependency("acme-missiles", "0.3")}) {
				t.Fatalf("source = %+v", source)
			}
		})
	}
	for _, content := range []string{"extra-deps: [acme-missiles-0.3]\n", "snapshot: ' '\nextra-deps: [acme-missiles-0.3]\n", "metadata:\n  snapshot: lts-24.65\nextra-deps: [acme-missiles-0.3]\n"} {
		result, err := (haskellStackParser{}).Analyze("stack.yaml", []byte(content))
		if err != nil || result.Recognized {
			t.Fatalf("Analyze(%q) = %+v, %v; want unrecognized", content, result, err)
		}
	}
}
