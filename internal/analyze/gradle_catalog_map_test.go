package analyze

import "testing"

func TestScopedGradleMaps(t *testing.T) {
	script := `
ext {
 libs = [:]
 androidDependencies = [
   foo: "org.example:foo:${fooVersion}",
   bad: "org.example:bad:${lookup()}",
 ]
 urls = [fake: "bad:urls:1"]
 nested {
   library = [fake: "bad:nested:1"]
 }
}
libs += [
  bar: "org.example:bar:$versions.bar",
  nested: [
    ignore: "wrong:nested:1",
  ],
  stable: 'org.example:fixed:2.0',
]
library = [fake: "bad:outside:1"]
// ext.libraries = [fake: "bad:comment:1"]
def docs = """
ext {
 libraries = [fake: "bad:docs:1"]
}
"""
`
	got, err := (gradleBuildParser{}).Analyze("dependencies.gradle", []byte(script))
	if err != nil || got.Analysis.Extraction != ExtractionPartial || len(got.Dependencies) != 3 {
		t.Fatal(got, err)
	}
	for _, name := range []string{"org.example:foo", "org.example:bar"} {
		d := dependencyByName(t, got.Dependencies, name)
		if d.VersionConstraint != "" || d.Version != "" || d.Relationship != RelationshipInconclusive || d.Attributes["alias"] == "" {
			t.Fatal(d)
		}
	}
	d := dependencyByName(t, got.Dependencies, "org.example:fixed")
	if d.SourceGroup != "ext.libs" || d.VersionConstraint != "[2.0]" {
		t.Fatal(d)
	}
}

func TestGradleExtraVersionScope(t *testing.T) {
	for _, tc := range []struct{ name, script, want string }{
		{"scalar", "ext {\n v = '1.2'\n libs = [a: \"org:a:${v}\"]\n}", "[1.2]"},
		{"conditional", "ext {\n if (flag)\n v = '1.2'\n libs = [a: \"org:a:$v\"]\n}", ""},
		{"reassigned", "ext {\n v = '1.2'\n v = '1.3'\n libs = [a: \"org:a:$v\"]\n}", ""},
		{"different block", "ext {\n v = '1.2'\n}\next {\n libs = [a: \"org:a:$v\"]\n}", ""},
		{"shadow", "def v = '2'\next {\n v = '1.2'\n libs = [a: \"org:a:$v\"]\n}", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := (gradleBuildParser{}).Analyze("dependencies.gradle", []byte(tc.script))
			if err != nil || len(got.Dependencies) != 1 || got.Dependencies[0].VersionConstraint != tc.want {
				t.Fatal(got, err)
			}
		})
	}
}

func TestGradleVersionsMapAmbiguity(t *testing.T) {
	for _, body := range []string{"a:'1', a:'2'", "a:'1',\na:'2'", "a:'1',\n*:other", "a:lookup()", "a:'1']\nversions.a='2'\nother=["} {
		script := "ext {\n versions = [:]\n libs = [:]\n}\nversions += [" + body + "]\nlibs += [a: \"org:a:$versions.a\"]"
		got, err := (gradleBuildParser{}).Analyze("dependencies.gradle", []byte(script))
		if err != nil || len(got.Dependencies) != 1 || got.Dependencies[0].VersionConstraint != "" {
			t.Fatal(body, got, err)
		}
	}
}

func TestGradleExportedMaps(t *testing.T) {
	script := `
def core = [
 api: 'org:api:1',
]
def tools = [
 cli: 'org:cli:2',
]
def privateData = [secret: 'bad:private:3']
ext.deps = core + tools
ext {
 lib = [
 "json": "org:json:${versions["json"]}",
 ]
}
`
	got, err := (gradleBuildParser{}).Analyze("build.gradle", []byte(script))
	if err != nil || len(got.Dependencies) != 3 || got.Analysis.Extraction != ExtractionPartial {
		t.Fatal(got, err)
	}
	for _, name := range []string{"org:api", "org:cli"} {
		d := dependencyByName(t, got.Dependencies, name)
		if d.SourceGroup != "ext.deps" || d.Relationship != RelationshipInconclusive {
			t.Fatal(d)
		}
	}
	d := dependencyByName(t, got.Dependencies, "org:json")
	if d.SourceGroup != "ext.lib" || d.Raw != `org:json:${versions["json"]}` || d.VersionConstraint != "" || d.Attributes["alias"] != "json" {
		t.Fatal(d)
	}
}

func TestGradleMapExportScope(t *testing.T) {
	const local = "def items = [lib: 'bad:item:1']\n"
	for _, script := range []string{
		local + "// ext.deps = items",
		local + "ext.docs = items",
		local + "if (enabled) {\n ext.deps = items\n}",
		local + "items = compute()\next.deps = items",
		"ext.deps = items\n" + local,
		local + "ext.deps = items.collect()",
		local + "ext.deps = items\next.libs = items",
	} {
		got, err := (gradleBuildParser{}).Analyze("build.gradle", []byte(script))
		if err != nil || len(got.Dependencies) != 0 {
			t.Fatal(script, got, err)
		}
	}
}

func TestGradleIndexedVersions(t *testing.T) {
	for _, tc := range []struct{ binding, want string }{
		{"android = [sdk: 31, api: '2.0']", "[2.0]"},
		{"android = [api:'2', 'api':'3']", ""},
		{"android = [api:'2'] + overrides", ""},
		{"android = [api:'2', other: compute()]", ""},
		{"android = [api:'2']\nandroid.api = '3'", ""},
		{"android = [api:'2']\n}\next {", ""},
	} {
		script := "ext {\n" + tc.binding + "\n" + `dependencies = [
  api: "org.example:api:${android['api']}"
 ]
}`
		got, err := (gradleBuildParser{}).Analyze("config.gradle", []byte(script))
		if err != nil || len(got.Dependencies) != 1 || got.Dependencies[0].VersionConstraint != tc.want {
			t.Errorf("%s: %v %v", tc.binding, got, err)
		}
	}
}

func TestGradleCatalogUnsafeBindings(t *testing.T) {
	for _, prefix := range []string{
		"if (flag)\next.v = '1'",
		"buildscript {\next.v = '1'\n}\ndef v = '2'",
		"subprojects {\next.v = '1'\n}",
		"ext.v = '1'\next.v += '2'",
		"ext.v = lookup()",
	} {
		script := prefix + "\nproject.ext.libs = [a: 'org:a:' + v]\n"
		got, err := (gradleBuildParser{}).Analyze("build.gradle", []byte(script))
		if err != nil || len(got.Dependencies) != 1 || got.Dependencies[0].VersionConstraint != "" {
			t.Fatal(prefix, got, err)
		}
	}
	for _, change := range []string{"versions.api = '2'", "ext.versions.put('api','2')", "versions['api'] = '2'"} {
		script := "buildscript {\next.versions = [\napi:'1'\n]\n" + change + "\next.deps = [a:\"org:a:${versions.api}\"]\n}"
		got, err := (gradleBuildParser{}).Analyze("build.gradle", []byte(script))
		if err != nil || len(got.Dependencies) != 1 || got.Dependencies[0].VersionConstraint != "" {
			t.Fatal(change, got, err)
		}
	}
}

func TestGradleCatalogBoundaries(t *testing.T) {
	script := `
ext {
 support = [
  android: "androidx.core:core:1.0",
  other: 'fake:other:1',
 ]
 depends = [
  invalid: 'fake:extra:1' + version,
  tools: [
   nested: 'org:tools:2',
  ],
  computed: create([
   ignored: 'fake:computed:3',
  ]),
 ]
}
project.ext.spec = [ignored:'fake:flat:1']
`
	got, err := (gradleBuildParser{}).Analyze("build.gradle", []byte(script))
	if err != nil || len(got.Dependencies) != 2 {
		t.Fatal(got, err)
	}
	dependencyByName(t, got.Dependencies, "androidx.core:core")
	dependencyByName(t, got.Dependencies, "org:tools")
}
