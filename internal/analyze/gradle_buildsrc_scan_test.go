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

func TestScanGradleBuildSrcVersionOwners(t *testing.T) {
	root := t.TempDir()
	const dir = "buildSrc/src/main/kotlin/"
	mustWriteFile(t, filepath.Join(root, dir+"Versions.kt"), `package example
object Versions {
 object Kotlin {
  const val lib = "1.5"
 }
}`)
	mustWriteFile(t, filepath.Join(root, dir+"Deps.kt"), `package example
object Deps {
 const val stable = Versions.Kotlin.lib
 const val json = "example:json:${Deps.stable}"
}`)
	mustWriteFile(t, filepath.Join(root, "app/build.gradle.kts"), `import example.Deps
dependencies {
 implementation(Deps.json)
 api(platform("example:bom:${Deps.stable}"))
 implementation("example:bom:${Deps.stable}")
}`)
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	deps := sourceForPath(t, result, dir+"Deps.kt").Dependencies
	if len(deps) != 1 || deps[0].VersionConstraint != "[1.5]" || deps[0].Raw != "example:json:${Deps.stable}" {
		t.Fatalf("catalog: %+v", deps)
	}
	owners := sourceForPath(t, result, dir+"Versions.kt").Dependencies
	if len(owners) != 2 || owners[0].Name != "example:json" || owners[1].Name != "example:bom" {
		t.Fatalf("owners: %+v", owners)
	}
	for _, d := range owners {
		if d.Raw != "1.5" || d.VersionConstraint != "[1.5]" || d.Attributes["gradle_constant"] != "example.Versions.Kotlin.lib" {
			t.Fatalf("version: %+v", d)
		}
	}
}

func TestScanGradleBuildSrcInvalidVersionUses(t *testing.T) {
	root := t.TempDir()
	const dir = "buildSrc/src/main/java/"
	mustWriteFile(t, filepath.Join(root, dir+"A.kt"), `object Versions {
 const val loop = Versions.loop
 const val duplicate = "2"
 private const val hidden = "3"
 val computed = version()
 const val valid = "1"
}`)
	mustWriteFile(t, filepath.Join(root, dir+"B.kt"), `object Versions {
 const val duplicate = "3"
}`)
	const valid = `dependencies {
 implementation("g:lib:${Versions.valid}")
}`
	mustWriteFile(t, filepath.Join(root, "nested/settings.gradle"), "")
	mustWriteFile(t, filepath.Join(root, "nested/build.gradle"), valid)
	mustWriteFile(t, filepath.Join(root, "app/build.gradle.kts"), "val Versions = dynamic()\n"+valid)
	mustWriteFile(t, filepath.Join(root, "build.gradle"), `dependencies {
 implementation("g:loop:${Versions.loop}")
 implementation("g:hidden:${Versions.hidden}")
 implementation("g:computed:${Versions.computed}")
 implementation("g:conflict:${Versions.duplicate}")
 // implementation("g:comment:${Versions.valid}")
 implementation('g:literal:${Versions.valid}')
 println("g:other:${Versions.valid}")
}`)
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range result.Sources {
		if s.Detector == "java-gradle-buildsrc" {
			t.Fatalf("unexpected owner: %+v", s)
		}
	}
}
