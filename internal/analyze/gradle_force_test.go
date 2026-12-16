package analyze

import "testing"

func TestGradleForceScope(t *testing.T) {
	script := `
 force 'bad:outside:1'
 // resolutionStrategy.force 'bad:comment:1'
 def example = """
 resolutionStrategy.force 'bad:docs:1'
 """
 resolutionStrategy {
   nested { force 'bad:nested:1' }
   force 'org:fixed:1.2'; force 'org:fixed:1.2'
   force "org:dynamic:${root.ext.v}-patch"
   force 'bad:literal:$name'
   force "bad:$module:1"
   force "bad:expr:${lookup()}"
   force 'bad:concat:1' + suffix
 }
 resolutionStrategy.force("org:hash:abc123")
 other.force("bad:other:1")
 `
	got, err := (gradleBuildParser{}).Analyze("build.gradle", []byte(script))
	if err != nil || len(got.Dependencies) != 3 || got.Analysis.Extraction != ExtractionPartial {
		t.Fatal(got, err)
	}
	for name, want := range map[string]string{"org:fixed": "[1.2]", "org:hash": "[abc123]", "org:dynamic": ""} {
		d := dependencyByName(t, got.Dependencies, name)
		if d.VersionConstraint != want || d.Version != "" || d.SourceGroup != "resolutionStrategy.force" || d.Relationship != RelationshipInconclusive {
			t.Fatal(d)
		}
	}
}
