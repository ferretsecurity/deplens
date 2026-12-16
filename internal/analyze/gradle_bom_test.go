package analyze

import "testing"

func TestGradleBOMContext(t *testing.T) {
	const script = `
mavenBom "wrong:outside:1"
imports { mavenBom("wrong:scope:1") }
subprojects {
 dependencyManagement {
  mavenBom 'wrong:parent:1'
  imports {
   // mavenBom 'wrong:comment:1'
   other { mavenBom 'wrong:nested:1' }
   mavenBom 'org.example:base:1.0'
   mavenBom('org.example:base:1.0')
   mavenBom "org.example:dynamic:${bomVersion}"
  }
 }
}
`
	got, err := (gradleBuildParser{}).Analyze("build.gradle", []byte(script))
	if err != nil || got.Analysis.Extraction != ExtractionPartial || len(got.Dependencies) != 2 {
		t.Fatal(got, err)
	}
	d := dependencyByName(t, got.Dependencies, "org.example:base")
	if d.Raw != "org.example:base:1.0" || d.VersionConstraint != "[1.0]" {
		t.Fatal(d)
	}
	if d := dependencyByName(t, got.Dependencies, "org.example:dynamic"); d.VersionConstraint != "" {
		t.Fatal(d)
	}
}

func TestGradleBOMKotlinSyntax(t *testing.T) {
	const script = `dependencyManagement { imports {
  mavenBom 'wrong:groovy:1'
  mavenBom('wrong:quotes:1')
  mavenBom("wrong:computed:" + version)
  mavenBom("org:valid:2")
 } }`
	got, err := (gradleBuildParser{}).Analyze("build.gradle.kts", []byte(script))
	if err != nil || len(got.Dependencies) != 1 || got.Dependencies[0].Name != "org:valid" {
		t.Fatal(got, err)
	}
}
