package analyze

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestScanGoBuildInfo(t *testing.T) {
	root := t.TempDir()
	// Compile the fixture with an existing module dependency. Never execute it.
	cmd := exec.Command("go", "build", "-mod=readonly", "-buildvcs=false", "-o", filepath.Join(root, "tool"), "../../testdata/go/build-info/main.go")
	cmd.Env = append(os.Environ(), "GOPROXY=off", "GOWORK=off")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	mustWriteFile(t, filepath.Join(root, "README"), "plain text")
	got, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil || len(got.Sources) != 1 {
		t.Fatalf("%+v %v", got, err)
	}
	s := sourceForPath(t, got, "tool")
	stdlib := dependencyByName(t, s.Dependencies, "stdlib")
	if stdlib.Version == "" || stdlib.Raw != "go"+stdlib.Version || stdlib.Scope != ScopeRuntime {
		t.Fatal(stdlib)
	}
	d := dependencyByName(t, s.Dependencies, "golang.org/x/mod")
	if s.Detector != "go-build-info" || d.PackageType != "golang" || d.Version == "" || d.Relationship != RelationshipInconclusive {
		t.Fatal(s)
	}
}
