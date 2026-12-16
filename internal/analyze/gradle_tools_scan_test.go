package analyze

import "testing"

func TestScanGradleToolSettings(t *testing.T) {
	result, err := Scan("../../testdata/java/gradle-tools", nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "tools.gradle.kts")
	if len(s.Dependencies) != 2 {
		t.Fatal(s)
	}
	jmh := dependencyByName(t, s.Dependencies, "org.openjdk.jmh:jmh-core")
	if jmh.Raw != "jmhVersion.set(libs.versions.jmh)" || jmh.VersionConstraint != "[1.37]" || jmh.SourceGroup != "jmh.jmhVersion" || jmh.PackageType != "maven" || jmh.Relationship != RelationshipDirect || jmh.Scope != ScopeBuild {
		t.Fatal(jmh)
	}
	compiler := dependencyByName(t, s.Dependencies, "androidx.compose.compiler:compiler")
	if compiler.SourceGroup != "composeOptions.kotlinCompilerExtensionVersion" || compiler.VERS != "vers:maven/1.5.15" {
		t.Fatal(compiler)
	}
}

func TestScanGradleToolInheritedVersion(t *testing.T) {
	root := t.TempDir()
	mustWriteFile(t, root+"/settings.gradle", "include ':app'\n")
	mustWriteFile(t, root+"/build.gradle", "buildscript {\n ext {\n compilerRelease = '1.5.9'\n }\n}\n")
	mustWriteFile(t, root+"/app/build.gradle", "android { composeOptions { kotlinCompilerExtensionVersion compilerRelease } }")
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	dep := dependencyByName(t, sourceForPath(t, result, "app/build.gradle").Dependencies, "androidx.compose.compiler:compiler")
	if dep.VersionConstraint != "[1.5.9]" {
		t.Fatal(dep)
	}
}
