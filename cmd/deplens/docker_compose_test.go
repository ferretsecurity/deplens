package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ferretsecurity/deplens/internal/analyze"
)

func TestRunDockerComposeLayouts(t *testing.T) {
	for _, tc := range []struct {
		name    string
		content string
		group   string
	}{
		{"legacy", "", "db.image"},
		{"modern unversioned", "services:\n  db: {image: redis:7}\n", "services.db.image"},
		{"modern version 2", "version: '2'\nservices:\n  db: {image: redis:7}\n", "services.db.image"},
		{"modern version 3", "version: '3.8'\nservices:\n  db: {image: redis:7}\n", "services.db.image"},
		{"modern unknown version", "version: future\nservices:\n  db: {image: redis:7}\n", "services.db.image"},
		{"modern null version", "version: null\nservices:\n  db: {image: redis:7}\n", "services.db.image"},
		{"modern structured version", "version: {ignored: value}\nservices:\n  db: {image: redis:7}\n", "services.db.image"},
		{"modern metadata service name", "services:\n  networks: {image: redis:7}\n", "services.networks.image"},
		{"modern extension service name", "services:\n  x-db: {image: redis:7}\n", "services.x-db.image"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := filepath.Join("..", "..", "testdata", "docker", "compose-format-1")
			if tc.content != "" {
				dir = t.TempDir()
				writeFile(t, filepath.Join(dir, "docker-compose.yml"), tc.content)
			}
			var stdout, stderr bytes.Buffer
			if code := run([]string{dir}, &stdout, &stderr); code != 0 {
				t.Fatalf("exit %d: %s", code, &stderr)
			}
			for _, want := range []string{"docker-compose.yml [deployment-definition · 1 dependency]", tc.group + ":", "- redis@7"} {
				if !strings.Contains(stdout.String(), want) {
					t.Errorf("text missing %q: %s", want, &stdout)
				}
			}
			result := runComposedJSON(t, dir)
			if len(result.Sources) != 1 {
				t.Fatalf("unexpected sources: %+v", result.Sources)
			}
			source := result.Sources[0]
			if source.Detector != "docker-compose" || source.Analysis != (analyze.SourceAnalysis{Presence: analyze.PresencePresent, Extraction: analyze.ExtractionComplete}) || len(source.Dependencies) != 1 || len(source.Diagnostics) != 0 {
				t.Fatalf("unexpected source: %+v", source)
			}
			dep := source.Dependencies[0]
			if dep.Raw != "redis:7" || dep.Name != "redis" || dep.Version != "7" || dep.PackageType != "docker" || dep.SourceGroup != tc.group || dep.OriginKind != analyze.OriginRegistry || dep.Relationship != analyze.RelationshipDirect || dep.Scope != analyze.ScopeRuntime {
				t.Fatalf("unexpected image: %+v", dep)
			}
		})
	}
}
