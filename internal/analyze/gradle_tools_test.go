package analyze

import "testing"

func TestGradleToolAssignments(t *testing.T) {
	const script = `ext.checkVersion = "10.1"
subprojects {
 checkstyle { toolVersion = checkVersion }
 jacoco { toolVersion = '0.8.11' }
 googleJavaFormat { toolVersion '1.7' }
 lombok { version = '1.18.30' }
 pmd { toolVersion = '6.0.0' }
 spotbugs { toolVersion = '4.8.0' }
}`
	got, err := (gradleBuildParser{}).Analyze("build.gradle", []byte(script))
	if err != nil || len(got.Dependencies) != 6 {
		t.Fatal(got, err)
	}
	for name, version := range map[string]string{
		"com.puppycrawl.tools:checkstyle": "10.1", "org.jacoco:jacoco": "0.8.11", "com.google.googlejavaformat:google-java-format": "1.7", "org.projectlombok:lombok": "1.18.30", "net.sourceforge.pmd:pmd-java": "6.0.0", "com.github.spotbugs:spotbugs": "4.8.0",
	} {
		d := dependencyByName(t, got.Dependencies, name)
		if d.VersionConstraint != "["+version+"]" {
			t.Fatal(d)
		}
	}
}

func TestGradleToolScope(t *testing.T) {
	const script = `// checkstyle { toolVersion = "2" }
val sample = "pmd { toolVersion = '1' }"
other { jacoco { toolVersion = "1" } }
android { toolVersion = "2" }
composeOptions { kotlinCompilerExtensionVersion = "3" }
checkstyle { version = "4"; toolVersion = '5'; toolVersion "6" }
tasks { checkstyle { toolVersion = "7" } }
jmh { jmhVersion.set("8" }
`
	got, err := (gradleBuildParser{}).Analyze("build.gradle.kts", []byte(script))
	if err != nil || len(got.Dependencies) != 0 {
		t.Fatal(got, err)
	}
}

func TestGradleToolUnresolved(t *testing.T) {
	const script = `def release = "1.0"
release = "2.0"
checkstyle { toolVersion = release }
jacoco { toolVersion = "$dynamic" }
pmd { toolVersion = '6.0' }`
	got, err := (gradleBuildParser{}).Analyze("build.gradle", []byte(script))
	if err != nil || len(got.Dependencies) != 1 || got.Analysis.Extraction != ExtractionPartial || got.Dependencies[0].Name != "net.sourceforge.pmd:pmd-java" {
		t.Fatal(got, err)
	}
}
