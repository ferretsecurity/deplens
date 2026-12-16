package analyze

import (
	"path/filepath"
	"testing"
)

func TestScanGradleBuildSrc(t *testing.T) {
	result, err := Scan("../../testdata/gradle-buildsrc", nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "buildSrc/src/main/kotlin/Deps.kt")
	if s.Detector != "java-gradle-buildsrc" || len(s.Dependencies) != 1 {
		t.Fatalf("catalog = %+v", s)
	}
	d := s.Dependencies[0]
	if d.Name != "example:json" || d.VersionConstraint != "[1.2]" || d.PackageType != "maven" || d.Relationship != RelationshipInconclusive || d.Attributes["gradle_constant"] != "example.Deps.Nested.json" {
		t.Fatalf("dependency = %+v", d)
	}
}

func TestScanGradleBuildSrcScope(t *testing.T) {
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "buildSrc/src/main/java/Deps.kt"), `package example
object Deps {
 const val json = "example:json:1"
}`)
	const script = `import example.Deps
dependencies {
 implementation Deps.json
}`
	mustWriteFile(t, filepath.Join(root, "nested/settings.gradle"), "")
	mustWriteFile(t, filepath.Join(root, "nested/build.gradle"), script)
	mustWriteFile(t, filepath.Join(root, "ignored/build.gradle"), script)
	mustWriteFile(t, filepath.Join(root, "build.gradle"), "import other.Deps\n"+script)
	result, err := Scan(root, []string{"ignored"}, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range result.Sources {
		if s.Detector == "java-gradle-buildsrc" {
			t.Fatalf("unexpected catalog = %+v", s)
		}
	}
}
