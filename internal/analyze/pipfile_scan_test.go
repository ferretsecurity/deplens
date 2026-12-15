package analyze

import "testing"

func TestScanPipfileStructuredEntries(t *testing.T) {
	result, err := Scan("../../testdata/toml/pipfile-structured", nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "Pipfile")
	if len(s.Dependencies) != 4 {
		t.Fatal(s)
	}
	flask := dependencyByName(t, s.Dependencies, "Flask")
	if flask.VersionConstraint != "==3.1.3" || flask.PackageType != "pypi" || flask.Raw != `Flask = "==3.1.3"` || flask.SourceGroup != "packages" || flask.Scope != ScopeRuntime {
		t.Fatal(flask)
	}
	dev := dependencyByName(t, s.Dependencies, "pytest")
	if dev.Scope != ScopeDevelopment || dev.VersionConstraint != "*" || dev.SourceGroup != "dev-packages" {
		t.Fatal(dev)
	}
	for _, d := range s.Dependencies {
		if d.Name != "" && d.Name != "Flask" && d.Name != "pytest" {
			t.Fatal(d)
		}
	}
}
