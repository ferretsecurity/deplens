package analyze

import (
	"path/filepath"
	"testing"
)

func TestScalaSBTBuildFixturesExtractDependencies(t *testing.T) {
	tests := []struct {
		name    string
		fixture string
		want    []DependencyReference
	}{
		{
			name:    "cross version dependency",
			fixture: "sbt-cross-version",
			want: []DependencyReference{
				{PackageType: "maven", Raw: "sample.xml%%codec@2.1.0", Name: "sample.xml:codec", VersionConstraint: "2.1.0", VERS: "vers:maven/2.1.0", SourceGroup: "libraryDependencies", OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeRuntime},
			},
		},
		{
			name:    "runtime and test dependencies",
			fixture: "sbt-runtime-and-test",
			want: []DependencyReference{
				{PackageType: "maven", Raw: "sample.logging%logger@1.4.14", Name: "sample.logging:logger", VersionConstraint: "1.4.14", VERS: "vers:maven/1.4.14", SourceGroup: "libraryDependencies", OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeRuntime},
				{PackageType: "maven", Raw: "sample.runtime%%engine@1.1.0", Name: "sample.runtime:engine", VersionConstraint: "1.1.0", VERS: "vers:maven/1.1.0", SourceGroup: "libraryDependencies", OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeRuntime},
				{PackageType: "maven", Raw: "sample.test%%checks@3.2.19", Name: "sample.test:checks", VersionConstraint: "3.2.19", VERS: "vers:maven/3.2.19", SourceGroup: "libraryDependencies", OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeTest},
			},
		},
		{
			name:    "Scala.js dependencies",
			fixture: "sbt-scalajs",
			want: []DependencyReference{
				{PackageType: "maven", Raw: "sample.js%%%dom@0.8.2", Name: "sample.js:dom", VersionConstraint: "0.8.2", VERS: "vers:maven/0.8.2", SourceGroup: "libraryDependencies", OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeRuntime},
				{PackageType: "maven", Raw: "sample.js%%%widgets@0.8.1", Name: "sample.js:widgets", VersionConstraint: "0.8.1", VERS: "vers:maven/0.8.1", SourceGroup: "libraryDependencies", OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeRuntime},
			},
		},
	}

	ruleset := mustLoadDefaultRules(t)
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			result, err := Scan(filepath.Join("..", "..", "testdata", "scala", test.fixture), nil, ruleset)
			if err != nil {
				t.Fatalf("Scan: %v", err)
			}
			source := sourceForPath(t, result, "build.sbt")
			if source.Detector != "scala-sbt-build" || source.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete}) {
				t.Fatalf("source = %+v", source)
			}
			if !equalDependencies(source.Dependencies, test.want) {
				t.Fatalf("dependencies = %#v, want %#v", source.Dependencies, test.want)
			}
		})
	}
}

func TestScalaSBTBuildWithoutDependenciesIsAbsent(t *testing.T) {
	ruleset := mustLoadDefaultRules(t)
	result, err := Scan(filepath.Join("..", "..", "testdata", "scala", "sbt-build"), nil, ruleset)
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}
	source := sourceForPath(t, result, "build.sbt")
	if source.Analysis != (SourceAnalysis{Presence: PresenceAbsent, Extraction: ExtractionComplete}) || len(source.Dependencies) != 0 {
		t.Fatalf("source = %+v", source)
	}
}

func TestScalaSBTConfigurations(t *testing.T) {
	for _, tc := range []struct {
		configuration string
		scope         DependencyScope
	}{
		{"Test", ScopeTest}, {`"test"`, ScopeTest}, {"Compile", ScopeRuntime}, {"Runtime", ScopeRuntime}, {"", ScopeRuntime}, {"TestCustom", ScopeRuntime},
	} {
		t.Run(tc.configuration, func(t *testing.T) {
			root := t.TempDir()
			content := `libraryDependencies += "org.apache.derby" % "derby" % "10.4.1.3"`
			if tc.configuration != "" {
				content += " % " + tc.configuration
			}
			mustWriteFile(t, filepath.Join(root, "build.sbt"), content)
			result, err := Scan(root, nil, mustLoadDefaultRules(t))
			if err != nil {
				t.Fatal(err)
			}
			source := sourceForPath(t, result, "build.sbt")
			if len(source.Dependencies) != 1 {
				t.Fatalf("source = %+v", source)
			}
			dependency := source.Dependencies[0]
			if dependency.Scope != tc.scope || dependency.VersionConstraint != "10.4.1.3" || dependency.VERS != "vers:maven/10.4.1.3" {
				t.Fatalf("dependency = %+v, want scope %q", dependency, tc.scope)
			}
		})
	}
}

func TestScalaSBTVersionReferences(t *testing.T) {
	for _, tc := range []struct{ name, declaration, expression, version string }{
		{"literal val", `val derbyVersion = "10.4.1.3"`, "derbyVersion", "10.4.1.3"},
		{"lazy val", `lazy val derbyVersion = "10.4.1.3"`, "derbyVersion", "10.4.1.3"},
		{"computed val", `val derbyVersion = "10.4" + ".1.3"`, "derbyVersion", ""},
		{"unknown", "", "derbyVersion", ""},
		{"concatenated reference", `val derbyVersion = "10.4.1.3"`, `derbyVersion + ".1"`, ""},
		{"called reference", `val derbyVersion = "10.4.1.3"`, `derbyVersion(0)`, ""},
		{"method call", `val derbyVersion = "10.4.1.3"`, "derbyVersion.toString", ""},
		{"duplicate name", "val derbyVersion = \"10.4.1.3\"\nobject Other {\n val derbyVersion = \"2.0\"\n}", "derbyVersion", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			mustWriteFile(t, filepath.Join(root, "build.sbt"), tc.declaration+"\nlibraryDependencies += \"org.apache.derby\" % \"derby\" % "+tc.expression+" % Test\n")
			result, err := Scan(root, nil, mustLoadDefaultRules(t))
			if err != nil {
				t.Fatal(err)
			}
			source := sourceForPath(t, result, "build.sbt")
			extraction := ExtractionComplete
			if tc.version == "" {
				extraction = ExtractionPartial
			}
			if source.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: extraction}) || len(source.Dependencies) != 1 {
				t.Fatalf("source = %+v", source)
			}
			dep := source.Dependencies[0]
			if dep.Name != "org.apache.derby:derby" || dep.VersionConstraint != tc.version || dep.Scope != ScopeTest {
				t.Fatalf("dependency = %+v", dep)
			}
		})
	}
}

func TestScalaSBTVersionWithDependencyModifiers(t *testing.T) {
	result, err := (scalaSBTBuildParser{}).Analyze("build.sbt", []byte(`libraryDependencies += "g" % "a" % "1.2" exclude("unwanted", "artifact")
libraryDependencies += "g" % "b" % "1.2";
`))
	if err != nil || len(result.Dependencies) != 2 || result.Analysis.Extraction != ExtractionComplete {
		t.Fatal(result, err)
	}
	for _, dep := range result.Dependencies {
		if dep.VersionConstraint != "1.2" {
			t.Fatal(dep)
		}
	}
}

func TestSBTModuleConsumers(t *testing.T) {
	result, err := Scan("../../testdata/scala/sbt-consumed", nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "build.sbt")
	if len(s.Dependencies) != 2 {
		t.Fatal(s.Dependencies)
	}
	dependencyByName(t, s.Dependencies, "org.example:used")
	dependencyByName(t, s.Dependencies, "org.example:direct")
}

func TestSBTUnusedValues(t *testing.T) {
	const input = `val unused = "g" % "unused" % "1"
val selected = "g" % "selected" % "2"
val text = "libraryDependencies += unused"
libraryDependencies += selected
println(unused)
val more = "g" % "other" % "3"
`
	r, err := (scalaSBTBuildParser{}).Analyze("build.sbt", []byte(input))
	if err != nil || len(r.Dependencies) != 1 || r.Dependencies[0].Name != "g:selected" {
		t.Fatal(r, err)
	}
}

func TestSBTPlugins(t *testing.T) {
	result, err := Scan("../../testdata/scala/sbt-plugin-versions", nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "project/plugins.sbt")
	if len(s.Dependencies) != 2 || s.Analysis.Extraction != ExtractionPartial || len(s.Diagnostics) != 1 {
		t.Fatal(s)
	}
	for _, d := range s.Dependencies {
		if d.PackageType != "maven" || d.Scope != ScopeBuild || d.SourceGroup != "addSbtPlugin" {
			t.Fatal(d)
		}
	}
	check := dependencyByName(t, s.Dependencies, "org.example:sbt-check")
	tool := dependencyByName(t, s.Dependencies, "org.example:sbt-tool")
	if check.VersionConstraint != "2.0" || tool.VersionConstraint != "" || tool.Version != "" || tool.VERS != "" {
		t.Fatal(s)
	}
}
func TestSBTPluginBoundaries(t *testing.T) {
	const body = `// addSbtPlugin("g" % "comment" % "1")
val unused = "g" % "unused" % "1"
libraryDependencies += "g" % "library" % "1"
addSbtPlugin(other("g" % "wrapped" % "1"))
addSbtPlugin(
 "g" % "explicit" % "1"
)
`
	r, err := (scalaSBTBuildParser{plugins: true}).Analyze("plugins.sbt", []byte(body))
	if err != nil || len(r.Dependencies) != 1 || r.Dependencies[0].Name != "g:explicit" {
		t.Fatal(r, err)
	}
}
