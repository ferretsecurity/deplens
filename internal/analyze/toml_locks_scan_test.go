package analyze

import (
	"path/filepath"
	"testing"
)

func TestScanTOMLLocks(t *testing.T) {
	rules := mustLoadDefaultRules(t)
	for _, tc := range []struct {
		dir, file, name, version, group string
		detector                        DetectorID
		pkg                             PackageType
	}{
		{"gleam", "manifest.toml", "gleam_stdlib", "0.44.0", "packages", "gleam-manifest", "hex"},
		{"mise", "mise.lock", "cli/cli", "2.70.0", "tools", "mise-lock", "generic"},
		{"mise", "mise.lock", "node", "22.14.0", "tools", "mise-lock", "generic"},
	} {
		got, err := Scan(filepath.Join("..", "..", "testdata", tc.dir, "locked"), nil, rules)
		if err != nil {
			t.Fatal(err)
		}
		s := sourceForPath(t, got, tc.file)
		dep := dependencyByName(t, s.Dependencies, tc.name)
		if s.Detector != tc.detector || s.Analysis.Extraction != ExtractionComplete || dep.Version != tc.version || dep.VersionConstraint != "" || dep.SourceGroup != tc.group || dep.PackageType != tc.pkg {
			t.Fatalf("%+v", s)
		}
	}
}

func TestLockfilesRequireContent(t *testing.T) {
	rules := mustLoadDefaultRules(t)
	for _, file := range []string{"manifest.toml", "manifest.toml.bak", "mise.lock", "mise.lock.bak"} {
		if _, ok := rules.MatchSelectorOnlySource(file); ok {
			t.Errorf("%s matched without parsed content", file)
		}
	}
}
