package analyze

import "testing"

func TestKotlinUnresolvedExtraVersions(t *testing.T) {
	const dep = `implementation("org:lib:${project.ext["v"]}")`
	for _, script := range []string{
		`val project = other
ext { set("v", "1") }
dependencies {` + dep + "}",
		`if (flag)
ext { set("v", "1") }
dependencies {` + dep + "}",
		"dependencies {" + dep + "}",
		`ext { set("v", "$other") }
dependencies {` + dep + "}",
		`ext { set("v", "1")
set("v", "2") }
dependencies {` + dep + "}",
		`ext { set("v", "1") }
if (flag) project.ext["v"]="2"
dependencies {` + dep + "}",
		`subprojects { ext { set("v", "1") } }
dependencies {` + dep + "}",
		`ext { set("v", "1") }
dependencies {
project.ext["v"]="2"
` + dep + "}",
		`ext { set("v", "1") }
dependencies {implementation("org:lib:${property("v")}")}`,
	} {
		got, err := (gradleBuildParser{}).Analyze("build.gradle.kts", []byte(script))
		if err != nil || len(got.Dependencies) != 1 || got.Dependencies[0].Name != "org:lib" || got.Dependencies[0].VersionConstraint != "" || got.Analysis.Extraction != ExtractionPartial {
			t.Fatal(script, got, err)
		}
	}
}

func TestKotlinPropertyRejectsNonCoordinates(t *testing.T) {
	got, err := (gradleBuildParser{}).Analyze("build.gradle.kts", []byte(`dependencies {
 println("bad:message:${property("v")}")
 implementation("bad:${artifact}:${property("v")}")
 implementation("bad:tail:${property("v")}" + suffix)
 implementation("bad:dynamic:${project.ext[key]}")
 // implementation("bad:comment:${property("v")}")
}`))
	if err != nil || len(got.Dependencies) != 0 {
		t.Fatal(got, err)
	}
}
