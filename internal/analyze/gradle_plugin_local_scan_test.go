package analyze

import (
	"path/filepath"
	"testing"
)

func TestScanGradleLocalPluginVersions(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "java", "gradle-plugin-local"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "settings.gradle.kts")
	want := map[string]bool{"org.jetbrains.kotlin.jvm": true, "org.jetbrains.kotlin.plugin.serialization": true}
	for _, d := range s.Dependencies {
		if !want[d.Name] || d.SourceGroup != "plugins" || d.VersionConstraint != "2.2.20" || d.Raw != d.Name+":2.2.20" || d.Scope != ScopeBuild || d.PackageType != "generic" {
			t.Fatalf("unexpected plugin %+v", d)
		}
		delete(want, d.Name)
	}
	if len(want) != 0 {
		t.Fatal(want)
	}
}
