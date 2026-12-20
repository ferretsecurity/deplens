package analyze

import (
	"path/filepath"
	"testing"
)

func TestPuppetModuleScan(t *testing.T) {
	got, err := Scan(filepath.Join("..", "..", "testdata", "puppet"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, got, "Puppetfile")
	if s.Detector != "puppet-puppetfile" || len(s.Dependencies) != 2 || s.Analysis.Extraction != ExtractionComplete {
		t.Fatalf("%+v", s)
	}
	d := dependencyByName(t, s.Dependencies, "puppetlabs/accounts")
	if d.VersionConstraint != "1.1.0" || d.OriginKind != OriginRegistry || d.SourceGroup != "mod" {
		t.Fatalf("%+v", d)
	}
	if dependencyByName(t, s.Dependencies, "saz/sudo").VersionConstraint != "" {
		t.Fatal("unexpected version")
	}
}
