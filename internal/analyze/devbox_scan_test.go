package analyze

import "testing"

func TestScanDevbox(t *testing.T) {
	result, err := Scan("../../testdata/devbox", nil, mustLoadDefaultRules(t))
	if err != nil || len(result.Sources) != 1 {
		t.Fatal(result, err)
	}
	s := sourceForPath(t, result, "devbox.json")
	if s.Detector != "devbox" || len(s.Dependencies) != 3 || s.Analysis.Extraction != ExtractionComplete {
		t.Fatal(s)
	}
	d := dependencyByName(t, s.Dependencies, "python")
	if d.VersionConstraint != "3.12" || d.Raw != "python@3.12" || d.SourceGroup != "packages" {
		t.Fatal(d)
	}
	local := dependencyByName(t, s.Dependencies, "path:tools#helper")
	git := dependencyByName(t, s.Dependencies, "github:example/tools/main?dir=cli#client")
	if local.OriginKind != OriginPath || local.Attributes["source_path"] != "tools" || git.OriginKind != OriginGit || git.Attributes["source_url"] != "github:example/tools/main?dir=cli" {
		t.Fatal(local, git)
	}
}
