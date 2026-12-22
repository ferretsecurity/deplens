package analyze

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestJVMDynamicSelectors(t *testing.T) {
	rules := mustLoadDefaultRules(t)
	for _, tc := range []struct{ version, vers string }{
		{"latest.release", ""},
		{"latest.integration", ""},
		{"latest.custom", ""},
		{"1.7.+", ""},
		{"+", ""},
		{"1.7.0", "vers:maven/1.7.0"},
		{"latest-release", "vers:maven/latest-release"},
		{"1.7+build", "vers:maven/1.7+build"},
		{"[1.7.0]", "vers:maven/1.7.0"},
		{"[1.0,2.0)", "vers:maven/>=1.0|<2.0"},
	} {
		t.Run(tc.version, func(t *testing.T) {
			root := t.TempDir()
			files := map[string]string{
				"build.gradle": `dependencies { implementation "org.example:library:` + tc.version + `" }`,
				"ivy.xml":      `<ivy-module version="2.0"><dependencies><dependency org="org.example" name="library" rev="` + tc.version + `"/></dependencies></ivy-module>`,
				"pom.xml":      `<project><dependencies><dependency><groupId>org.example</groupId><artifactId>library</artifactId><version>` + tc.version + `</version></dependency></dependencies></project>`,
				"build.xml":    `<project xmlns:m="antlib:org.apache.maven.artifact.ant"><m:dependencies><dependency groupId="org.example" artifactId="library" version="` + tc.version + `"/></m:dependencies></project>`,
				"build.sbt":    `libraryDependencies += "org.example" % "library" % "` + tc.version + `"`,
				"build.sc": `import mill._, scalalib._
object app extends ScalaModule { def ivyDeps = Agg(ivy"org.example:library:` + tc.version + `") }`,
				"deps.edn":    `{:deps {org.example/library {:mvn/version "` + tc.version + `"}}}`,
				"project.clj": `(defproject app "1" :dependencies [[org.example/library "` + tc.version + `"]])`,
				"build.boot":  `(set-env! :dependencies '[[org.example/library "` + tc.version + `"]])`,
				"gradle/libs.versions.toml": `[libraries]
library = "org.example:library:` + tc.version + `"`,
			}
			for name, content := range files {
				mustWriteFile(t, filepath.Join(root, name), content)
			}
			result, err := Scan(root, nil, rules)
			if err != nil {
				t.Fatal(err)
			}
			for name := range files {
				source := sourceForPath(t, result, name)
				if source.Analysis.Extraction != ExtractionComplete || len(source.Dependencies) != 1 {
					t.Fatalf("%s: %+v", name, source)
				}
				dep := source.Dependencies[0]
				if (name == "build.gradle" || name == "ivy.xml") && dep.Raw != "org.example:library:"+tc.version {
					t.Errorf("%s: unexpected coordinate %q", name, dep.Raw)
				}
				if !strings.Contains(dep.Raw, tc.version) || dep.VersionConstraint != tc.version || dep.VERS != tc.vers {
					t.Errorf("%s: got %+v, want constraint %q and VERS %q", name, dep, tc.version, tc.vers)
				}
			}
		})
	}
}
