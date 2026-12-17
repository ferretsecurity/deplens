package analyze

import (
	"path/filepath"
	"testing"
)

func TestScanBazelGit(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "bazel", "git"), nil, mustLoadDefaultRules(t))
	if err != nil || len(result.Sources) != 1 {
		t.Fatalf("%v %+v", err, result)
	}
	d := dependencyByName(t, result.Sources[0].Dependencies, "example/lib")
	if d.OriginKind != OriginGit || d.Attributes["source_ref_kind"] != "tag" || d.Attributes["source_ref"] != "v1.2" || d.Version != "" {
		t.Fatalf("%+v", d)
	}
}
