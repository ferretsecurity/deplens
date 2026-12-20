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

func TestScanPipfileInlineRegistry(t *testing.T) {
	result, err := Scan("../../testdata/toml/pipfile-inline", nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "Pipfile")
	if len(s.Dependencies) != 4 {
		t.Fatal(s)
	}
	db := dependencyByName(t, s.Dependencies, "psycopg")
	if db.VersionConstraint != "==3.3.6" || db.Version != "" || db.Attributes["extras"] != "binary,pool" || db.Attributes["index"] != "pypi" || db.Scope != ScopeRuntime || db.OriginKind != OriginRegistry {
		t.Fatal(db)
	}
	if dependencyByName(t, s.Dependencies, "colorama").Attributes["marker"] != "sys_platform == 'win32'" {
		t.Fatal(s)
	}
	dev := dependencyByName(t, s.Dependencies, "pytest")
	if dev.Attributes["marker"] != "python_version >= '3.10'" || dev.Scope != ScopeDevelopment {
		t.Fatal(dev)
	}
	for _, d := range s.Dependencies {
		if d.SourceGroup == "docs" && d.Name != "" {
			t.Fatal(d)
		}
	}
}
