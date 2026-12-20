package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunHumanMavenResolvedVersions(t *testing.T) {
	project := filepath.Join("..", "..", "testdata", "java", "maven-inputs")
	var stdout, stderr bytes.Buffer
	if code := run([]string{project}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d: %s", code, &stderr)
	}
	for _, want := range []string{
		"- example:processor:1.0 (from ${project.version})\n",
		"- example:managed-processor:2 (managed by processors/pom.xml#dependencyManagement)\n",
		"- example:bundle:3 (managed by artifacts/pom.xml#dependencies)\n",
		"- example:bundle:1.0 (from ${project.version})\n",
		"- example:base:3.1 (from ${revision})\n",
		"- example:codec:2.3 (from ${codec.version})\n",
		"- org.example:build-events:1.2.3\n",
		"- org.example:api:1.0 (from ${api.version})\n",
		"- org.example:report:2\n",
		"- example/tools:3@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef\n",
		"local/pom.xml [manifest · 1 dependency · partial]",
	} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("text missing %q: %s", want, &stdout)
		}
	}
}

func TestRunHumanDockerDigestPins(t *testing.T) {
	project := t.TempDir()
	const digest = "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	writeFile(t, filepath.Join(project, "Dockerfile"), "FROM redis:7@"+digest+"\nCOPY --from=busybox@"+digest+" /bin/sh /bin/sh\n")
	writeFile(t, filepath.Join(project, "compose.yaml"), "services:\n  cache: {image: 'redis:7@"+digest+"'}\n  helper: {image: 'busybox@"+digest+"'}\n  legacy: {image: 'alpine:3'}\n")
	var stdout, stderr bytes.Buffer
	if code := run([]string{project}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d: %s", code, &stderr)
	}
	for _, image := range []string{"redis:7@" + digest, "busybox@" + digest} {
		if count := strings.Count(stdout.String(), "- "+image+"\n"); count != 2 {
			t.Errorf("expected image %q twice, got %d: %s", image, count, &stdout)
		}
	}
	if !strings.Contains(stdout.String(), "- alpine@3\n") {
		t.Errorf("unpinned image format changed: %s", &stdout)
	}
}
