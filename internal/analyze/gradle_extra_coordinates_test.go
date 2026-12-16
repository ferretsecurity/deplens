package analyze

import (
	"path/filepath"
	"testing"
)

func TestGradleExtraCoordinates(t *testing.T) {
	input := `buildscript {
    ext {
        release = '1.2'
    }
    ext.compiler = "org.demo:compiler:$release"
}
ext {
    client = "org.demo:client:2.1"
}
def versions = [:]
versions.core = '3.2'
def deps = [:]
def ui = [:]
ui.button = "org.demo:button:$versions.core"
deps.ui = ui
deps.util = "org.demo:util:4"
ext.deps = deps`
	got, err := (gradleBuildParser{}).Analyze("build.gradle", []byte(input))
	if err != nil || len(got.Dependencies) != 4 {
		t.Fatalf("%+v %v", got, err)
	}
	for _, tc := range []struct{ name, alias, group, version string }{
		{"compiler", "compiler", "ext", "[1.2]"},
		{"client", "client", "ext", "[2.1]"},
		{"button", "ui.button", "ext.deps", "[3.2]"},
		{"util", "util", "ext.deps", "[4]"},
	} {
		d := dependencyByName(t, got.Dependencies, "org.demo:"+tc.name)
		if d.SourceGroup != tc.group || d.Attributes["alias"] != tc.alias || d.VersionConstraint != tc.version || d.Relationship != RelationshipInconclusive {
			t.Fatal(d)
		}
	}
}

func TestGradleExtraCoordinatesIgnoreUnprovenValues(t *testing.T) {
	for _, input := range []string{
		`// ext.lib = "org.demo:fake:1"`,
		`ext.url = 'https://example.com:8888'`,
		`ext.v = '1'
def v = '2'
ext.lib = "org.demo:fake:$v"`,
		`ext.lib = "org.demo:fake:1"
  + suffix`,
		`ext.time = '12:30:45'`,
		`ext.lib = "org.demo:fake:1" + suffix`,
		`ext.lib = 'org.demo:fake:$version'`,
		"if (enabled)\n" + `ext.lib = 'org.demo:fake:1'`,
		`ext.v = '1'
ext.v = '2'
ext.lib = "org.demo:fake:$v"`,
		`def deps = [:]
deps.lib = 'org.demo:fake:1'`,
		`def deps = [:]
def unused = [:]
unused.lib = 'org.demo:fake:1'
ext.deps = deps`,
		`def deps = [:]
deps.lib = 'org.demo:fake:1'
deps = [:]
ext.deps = deps`,
		`def text = """
ext.lib = 'org.demo:fake:1'
"""`,
	} {
		got, err := (gradleBuildParser{}).Analyze("build.gradle", []byte(input))
		if err != nil || len(got.Dependencies) != 0 {
			t.Errorf("%q: %+v %v", input, got, err)
		}
	}
}

func TestScanGradleExtraCoordinates(t *testing.T) {
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "versions.gradle"), "ext {\n lib = 'org.demo:client:1.0'\n}")
	mustWriteFile(t, filepath.Join(root, "unrelated.gradle"), "ext {\n url = 'https://example.org:8080'\n}")
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil || len(result.Sources) != 1 || result.Sources[0].Path != "versions.gradle" || len(result.Sources[0].Dependencies) != 1 {
		t.Fatalf("%+v %v", result, err)
	}
}
