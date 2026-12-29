package analyze

import (
	"runtime/debug"
	"testing"
)

func TestGoBuildInfoSkipsMainAndPreservesReplacements(t *testing.T) {
	got := goBuildDependencies(&debug.BuildInfo{
		Main: debug.Module{Path: "example.com/app"},
		Deps: []*debug.Module{
			{Path: "example.com/api", Version: "v1.0.0", Replace: &debug.Module{Path: "../api", Version: "(devel)"}},
			{Path: "example.com/ui", Version: "v1.1.0", Replace: &debug.Module{Path: "example.com/fork", Version: "v1.2.0"}},
		},
	})
	if len(got.Dependencies) != 2 || got.Dependencies[0].Attributes["replacement_path"] != "../api" ||
		got.Dependencies[1].Attributes["replacement_name"] != "example.com/fork" || got.Dependencies[1].Attributes["replacement_version"] != "v1.2.0" {
		t.Fatal(got)
	}
}

func TestGoBuildInfoIgnoresOtherFiles(t *testing.T) {
	for _, content := range []string{"Hello", "\x7fELF truncated", "pkg:golang/example.com/api@v1.0.0"} {
		if got, err := (goBuildInfoParser{}).Analyze("tool", []byte(content)); err != nil || got.Recognized {
			t.Fatal(got, err)
		}
	}
}
