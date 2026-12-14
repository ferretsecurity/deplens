package analyze

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestDockerfileFrontendDigestScan(t *testing.T) {
	root := t.TempDir()
	digest := "sha256:" + strings.Repeat("a", 64)
	mustWriteFile(t, filepath.Join(root, "Dockerfile"), "# syntax=registry.example.org:5000/build/frontend@"+digest+"\nFROM scratch\n")
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "Dockerfile")
	if len(s.Dependencies) != 1 {
		t.Fatalf("%+v", s)
	}
	dep := s.Dependencies[0]
	if dep.Name != "registry.example.org:5000/build/frontend" || dep.Attributes["digest"] != digest || dep.Version != "" || dep.Scope != ScopeBuild {
		t.Fatalf("%+v", dep)
	}
}
