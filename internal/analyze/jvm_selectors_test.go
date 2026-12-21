package analyze

import (
	"path/filepath"
	"testing"
)

func TestJVMDynamicSelectors(t *testing.T) {
	rules := mustLoadDefaultRules(t)
	for _, tc := range []struct{ version, constraint, vers string }{
		{"latest.release", "latest.release", ""},
		{"latest.integration", "latest.integration", ""},
		{"latest.custom", "latest.custom", ""},
		{"1.7.+", "1.7.+", ""},
		{"+", "+", ""},
		{"1.7.0", "[1.7.0]", "vers:maven/1.7.0"},
		{"latest-release", "[latest-release]", "vers:maven/latest-release"},
		{"1.7+build", "[1.7+build]", "vers:maven/1.7+build"},
	} {
		t.Run(tc.version, func(t *testing.T) {
			root := t.TempDir()
			mustWriteFile(t, filepath.Join(root, "build.gradle"), `dependencies { implementation "org.example:library:`+tc.version+`" }`)
			mustWriteFile(t, filepath.Join(root, "ivy.xml"), `<ivy-module version="2.0"><dependencies><dependency org="org.example" name="library" rev="`+tc.version+`"/></dependencies></ivy-module>`)
			result, err := Scan(root, nil, rules)
			if err != nil {
				t.Fatal(err)
			}
			for _, name := range []string{"build.gradle", "ivy.xml"} {
				source := sourceForPath(t, result, name)
				if source.Analysis.Extraction != ExtractionComplete || len(source.Dependencies) != 1 {
					t.Fatalf("%s: %+v", name, source)
				}
				dep := source.Dependencies[0]
				if dep.Raw != "org.example:library:"+tc.version || dep.VersionConstraint != tc.constraint || dep.VERS != tc.vers {
					t.Errorf("%s: got %+v, want constraint %q and VERS %q", name, dep, tc.constraint, tc.vers)
				}
			}
		})
	}
}
