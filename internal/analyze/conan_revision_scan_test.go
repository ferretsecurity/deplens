package analyze

import (
	"path/filepath"
	"testing"
)

func TestScanConanRevision(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "cpp", "conan-revisions"), nil, mustLoadDefaultRules(t))
	if err != nil || len(result.Sources) != 1 || len(result.Sources[0].Dependencies) != 2 {
		t.Fatalf("%v %+v", err, result)
	}
	d := dependencyByName(t, result.Sources[0].Dependencies, "lib")
	if d.VersionConstraint != "1.0" || d.Attributes["recipe_revision"] != "abc123" || d.Attributes["channel"] != "stable" || d.Attributes["user"] != "org" {
		t.Fatalf("%+v", d)
	}
}

func TestConanDynamicAndLocal(t *testing.T) {
	got, err := (conanfilePyParser{}).Analyze("conanfile.py", []byte(`from conan import ConanFile
class Example(ConanFile):
    """
    requires = ["fake/1"]
    """
    requires = ["a/1", dynamic]
    def helper(self):
        requires = ["b/2"]
`))
	if err != nil || len(got.Dependencies) != 0 {
		t.Fatalf("%v %+v", err, got)
	}
	for _, raw := range []string{"a/1#", "a/1#two#pins", "a/1#bad/hash"} {
		if _, ok := conanfileReference(raw); ok {
			t.Errorf("accepted %q", raw)
		}
	}
}

func TestConanGroupedRequirements(t *testing.T) {
	got, err := (conanfilePyParser{}).Analyze("conanfile.py", []byte(`from conans import ConanFile
class Example(ConanFile):
    requires = (("a/1"),
                ("b/2#abc", "override"), ("c/3", "private"))
`))
	if err != nil || len(got.Dependencies) != 3 {
		t.Fatalf("%v %+v", err, got)
	}
}

func TestConanTextRevision(t *testing.T) {
	got, err := (conanfileParser{}).Analyze("conanfile.txt", []byte("[requires]\nlib/1.0#abc123\n"))
	if err != nil || len(got.Dependencies) != 1 {
		t.Fatalf("%+v %v", got, err)
	}
	d := got.Dependencies[0]
	if d.VersionConstraint != "1.0" || d.Attributes["recipe_revision"] != "abc123" || d.Raw != "lib/1.0#abc123" {
		t.Fatalf("%+v", d)
	}
}
