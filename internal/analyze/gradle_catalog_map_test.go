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
