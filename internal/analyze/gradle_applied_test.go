package analyze

import "testing"

func TestGradleSlashPatternQuotes(t *testing.T) {
	input := `def pattern = /^['"]+demo$/
dependencies {
 implementation "org.demo:lib:1.2"
}`
	got, err := (gradleBuildParser{}).Analyze("build.gradle", []byte(input))
	if err != nil || len(got.Dependencies) != 1 || got.Dependencies[0].Name != "org.demo:lib" {
		t.Fatal(got, err)
	}
}

func TestGradleScriptExports(t *testing.T) {
	input := `ext {
 versions = [:]
}
versions.dynamic = project.findProperty("release")
versions.tool = "1.2"
versions.bad = "2"
versions.bad = override
`
	text, code, err := jvmBuildLexicalContent("lib.gradle", input, "Gradle build")
	if err != nil {
		t.Fatal(err)
	}
	vars, _ := gradleScriptExports("lib.gradle", text, code)
	if len(vars) != 1 || vars["versions.tool"].value != "1.2" {
		t.Fatal(vars)
	}
}
