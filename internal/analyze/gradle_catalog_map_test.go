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
