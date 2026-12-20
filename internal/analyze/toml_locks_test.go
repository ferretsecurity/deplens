package analyze

import (
	"strings"
	"testing"
)

func TestGleamLockEntries(t *testing.T) {
	raw := `packages = [
 {name="stdlib", source="hex", version="1.2.3", outer_checksum="CHECKSUM"},
 {name="other", source="git", version="1.2.3"},
 {name="missing", source="hex", version="1.2.3"},
 {name="range", source="hex", version=">= 1.2.3", outer_checksum="CHECKSUM"},
 ]
 [requirements]`
	parser := gleamLockParser{}
	got, err := parser.Analyze("manifest.toml", []byte(strings.ReplaceAll(raw, "CHECKSUM", strings.Repeat("a", 64))))
	if err != nil || len(got.Dependencies) != 1 || got.Dependencies[0].Name != "stdlib" || got.Analysis.Extraction != ExtractionPartial {
		t.Fatalf("%+v %v", got, err)
	}
	unrelated, err := parser.Analyze("manifest.toml", []byte("packages=[]"))
	if err != nil || unrelated.Recognized {
		t.Fatalf("%+v %v", unrelated, err)
	}
}

func TestMiseLockEntries(t *testing.T) {
	raw := `[tools]
 check = [{backend="go:example.com/cmd/check",version="1.0.1"}, {backend="go:example.com/cmd/check",version="1.0.2"}]
 lint = [{backend="npm:@org/lint",version="1.0.0-beta.2"}]
 alias = [{backend="packslip:github.com/org/repo",version="1.2.3"}]
 bad = [{backend="custom:unknown",version="1.2.3"}, {backend="github:foo/bar",version="latest"}, {version="1.0.0"}]`
	got, err := (miseLockParser{}).Analyze("mise.lock", []byte(raw))
	if err != nil || len(got.Dependencies) != 4 || got.Analysis.Extraction != ExtractionPartial {
		t.Fatalf("%+v %v", got, err)
	}
	if dep := dependencyByName(t, got.Dependencies, "org/repo"); dep.Attributes["backend"] != "packslip" {
		t.Fatalf("%+v", dep)
	}
	if dep := dependencyByName(t, got.Dependencies, "@org/lint"); dep.PackageType != "npm" {
		t.Fatalf("%+v", dep)
	}
}
