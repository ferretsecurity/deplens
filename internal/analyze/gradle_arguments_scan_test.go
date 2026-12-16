package analyze

import (
	"path/filepath"
	"testing"
)

func TestScanGradleKotlinArguments(t *testing.T) {
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "build.gradle.kts"), `val codec = "org.example:codec:1.3"
dependencies {
  implementation(codec)
  add("testImplementation", "org.example:tests:2.0")
}
project.dependencies.add("runtimeOnly","org.example:runtime:3.0")`)
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil || len(result.Sources) != 1 {
		t.Fatalf("%+v %v", result, err)
	}
	for name, group := range map[string]string{"codec": "implementation", "tests": "testImplementation", "runtime": "runtimeOnly"} {
		d := dependencyByName(t, result.Sources[0].Dependencies, "org.example:"+name)
		if d.SourceGroup != group || d.PackageType != "maven" || d.Relationship != RelationshipDirect {
			t.Fatal(d)
		}
	}
}
