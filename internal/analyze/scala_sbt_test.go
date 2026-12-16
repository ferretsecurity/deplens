package analyze

import (
	"path/filepath"
	"strings"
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
				{PackageType: "maven", Raw: "sample.xml%%codec@2.1.0", Name: "sample.xml:codec", VersionConstraint: "[2.1.0]", VERS: "vers:maven/2.1.0", SourceGroup: "libraryDependencies", OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeRuntime},
			},
		},
		{
			name:    "runtime and test dependencies",
			fixture: "sbt-runtime-and-test",
			want: []DependencyReference{
				{PackageType: "maven", Raw: "sample.logging%logger@1.4.14", Name: "sample.logging:logger", VersionConstraint: "[1.4.14]", VERS: "vers:maven/1.4.14", SourceGroup: "libraryDependencies", OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeRuntime},
				{PackageType: "maven", Raw: "sample.runtime%%engine@1.1.0", Name: "sample.runtime:engine", VersionConstraint: "[1.1.0]", VERS: "vers:maven/1.1.0", SourceGroup: "libraryDependencies", OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeRuntime},
				{PackageType: "maven", Raw: "sample.test%%checks@3.2.19", Name: "sample.test:checks", VersionConstraint: "[3.2.19]", VERS: "vers:maven/3.2.19", SourceGroup: "libraryDependencies", OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeTest},
			},
		},
		{
			name:    "Scala.js dependencies",
			fixture: "sbt-scalajs",
			want: []DependencyReference{
				{PackageType: "maven", Raw: "sample.js%%%dom@0.8.2", Name: "sample.js:dom", VersionConstraint: "[0.8.2]", VERS: "vers:maven/0.8.2", SourceGroup: "libraryDependencies", OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeRuntime},
				{PackageType: "maven", Raw: "sample.js%%%widgets@0.8.1", Name: "sample.js:widgets", VersionConstraint: "[0.8.1]", VERS: "vers:maven/0.8.1", SourceGroup: "libraryDependencies", OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeRuntime},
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

func TestSBTPluginLiterals(t *testing.T) {
	got, err := (scalaSBTBuildParser{}).Analyze("plugins.sbt", []byte(`
// addSbtPlugin("wrong" % "comment" % "1")
/* "wrong" % "comment" % "2" */
val example = """ "wrong" % "quoted" % "1" """
addSbtPlugin("wrong" % "computed" % "1" + suffix)
libraryDependencySchemes += "wrong" %% "scheme" % "always"
addSbtPlugin("org.example" % "plugin" % "2.3")
`))
	if err != nil || len(got.Dependencies) != 1 {
		t.Fatalf("plugins %+v %v", got, err)
	}
	d := got.Dependencies[0]
	if d.Name != "org.example:plugin" || d.Scope != ScopeBuild || d.SourceGroup != "addSbtPlugin" || d.VersionConstraint != "[2.3]" {
		t.Fatalf("plugin %+v", d)
	}
}

func TestSBTVersionProperty(t *testing.T) {
	parser := scalaSBTPropertiesParser{}
	got, err := parser.Analyze("build.properties", []byte("# sbt.version=9\nsbt.version=1.0\nsbt.version : 2.0.0-RC1\n"))
	if err != nil || len(got.Dependencies) != 1 || got.Dependencies[0].Version != "2.0.0-RC1" {
		t.Fatalf("properties %+v %v", got, err)
	}
	for _, text := range []string{"! sbt.version=9", "other.sbt.version=1.0", "sbt.version=${version}", "sbt.version=latest"} {
		got, err := parser.Analyze("build.properties", []byte(text))
		if err != nil || len(got.Dependencies) != 0 {
			t.Fatalf("%s: %+v %v", text, got, err)
		}
	}
}

func TestSBTScalaVersion(t *testing.T) {
	for _, tc := range []struct {
		body  string
		count int
	}{
		{`scalaVersion := "2.13.16"`, 1},
		{"scalaVersion := \"2.12.20\", // default\nscalaVersion := \"2.12.20\"", 1},
		{`scalaVersion := "2.13.16" + suffix`, 0},
		{`scalaVersion := scalaV`, 0},
		{`scalaVersion := "3.3.1"`, 0},
		{"/*\nscalaVersion := \"2.13.16\"\n*/", 0},
		{"val s = \"\"\"\nscalaVersion := \"2.13.16\"\n\"\"\"", 0},
		{"autoScalaLibrary := false\nscalaVersion := \"2.13.16\"", 0},
		{"scalaVersion := \"2.13.16\"\nThisBuild / scalaOrganization := \"example\"", 0},
		{"// autoScalaLibrary := false\nscalaVersion := \"2.13.16\"", 1},
	} {
		got, err := (scalaSBTBuildParser{}).Analyze("build.sbt", []byte(tc.body))
		if err != nil || len(got.Dependencies) != tc.count {
			t.Errorf("%q got %+v err %v", tc.body, got, err)
		}
	}
}

func TestSBTVersionValues(t *testing.T) {
	const bind = "val release = \"1.2.3\"\n"
	const use = `"example" % "library" % release`
	for _, tc := range []struct {
		name, src string
		want      int
	}{
		{"literal", bind + use, 1},
		{"typed", "final val release: String = \"1.2.3\" // comment\n" + use, 1},
		{"classifier", bind + use + ` % Provided classifier "shaded"`, 1},
		{"exclude", bind + use + ` % "test" excludeAll (rule)`, 1},
		{"indentation scope", "object A:\n  " + bind + "object B:\n  " + use, 0},
		{"forward", use + "\n" + bind, 0},
		{"sibling", "object A {\n" + bind + "}\nobject B {\n" + use + "\n}", 0},
		{"shadow", bind + "object A {\n" + bind + use + "\n}", 0},
		{"parameter", bind + "def other(release: String) = " + use, 0},
		{"lambda", bind + "items.map { release => " + use + " }", 0},
		{"mutable", "var release = \"1\"\n" + use, 0},
		{"interpolation", "val release = s\"1.$patch\"\n" + use, 0},
		{"computed", "val release = \"1\" + suffix\n" + use, 0},
		{"continued", bind + " + suffix\n" + use, 0},
		{"method", bind + use + ".value", 0},
		{"concatenation", bind + use + " + suffix", 0},
		{"scheme", bind + "libraryDependencySchemes += " + use, 0},
		{"example", "val doc = \"\"\"\n" + bind + use + "\n\"\"\"", 0},
		{"nested comment", "/*\n/* ignored */\n" + bind + use + "\n*/", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result, err := (scalaSBTBuildParser{}).Analyze("build.sbt", []byte(tc.src))
			if err != nil || len(result.Dependencies) != tc.want {
				t.Fatalf("%+v %v", result.Dependencies, err)
			}
		})
	}
}

func TestSBTSystemPropertyPlugin(t *testing.T) {
	const call = `addSbtPlugin("org.example" % "sbt-tool" % sys.props("tool.version"))`
	for _, s := range []string{"// " + call, "/*\n" + call + "\n*/", "val example = \"\"\"\n" + call + "\n\"\"\"", "object sys {}\n" + call, "import other.sys\n" + call, "def addSbtPlugin(x: Any) = ()\n" + call, "if (enabled)\n" + call, "val v = List(\n" + call + "\n)", call + " + suffix", `addSbtPlugin("org.example" % "tool" % sys.props(key))`, `addSbtPlugin("org.example" % "tool" % sys.props("key") + "-dev")`} {
		got, err := (scalaSBTBuildParser{}).Analyze("plugins.sbt", []byte(s))
		if err != nil || len(got.Dependencies) != 0 {
			t.Errorf("%s: %+v %v", s, got, err)
		}
	}
	got, err := (scalaSBTBuildParser{}).Analyze("plugins.sbt", []byte(call+"\n"+call))
	if err != nil || len(got.Dependencies) != 1 || got.Dependencies[0].Name != "org.example:sbt-tool" {
		t.Fatal(got, err)
	}
}

func TestSBTAutoPluginRejectsUnrelatedSettings(t *testing.T) {
	const plugin = `import sbt._
object BuildPlugin extends AutoPlugin {
  override def requires = plugins.JvmPlugin
  override val projectSettings = Seq(
    scalaVersion := sys.props("toolchain.scala")
  )
}`
	for _, body := range []string{
		"/*\n" + plugin + "\n*/", "val text = \"\"\"\n" + plugin + "\n\"\"\"",
		"object sys {}\n" + plugin,
		strings.Replace(plugin, "AutoPlugin", "Other", 1),
		strings.Replace(plugin, "projectSettings", "otherSettings", 1),
		strings.Replace(plugin, "plugins.JvmPlugin", "other", 1),
		strings.Replace(plugin, "scalaVersion :=", "// scalaVersion :=", 1),
		strings.Replace(plugin, "\"toolchain.scala\"", "key", 1),
		strings.TrimSuffix(plugin, "}"),
	} {
		got, err := (sbtAutoPluginParser{}).Analyze("BuildPlugin.scala", []byte(body))
		if err != nil || got.Recognized {
			t.Errorf("%s: %+v %v", body, got, err)
		}
	}
}

func TestSBTSymbolicModules(t *testing.T) {
	const module = `"org" %% "lib" % Versions.lib`
	for _, tc := range []struct {
		src   string
		count int
	}{
		{"private val client = " + module, 1},
		{"libraryDependencies += " + module, 1},
		{"libraryDependencies ++= base ++ Seq(" + module + `, "org" % "api" % apiVersion)`, 2},
		{"val testLibs = Seq(\n" + module + "\n)", 1},
		{"libraryDependencies ++= Seq(\nwrap(\n" + module + "\n)\n)", 0},
		{"libraryDependencies ++= Seq()\n" + module, 0},
		{"libraryDependencySchemes += " + module, 0},
		{"val scheme = \"org\" % \"api\" % VersionScheme.Always", 0},
		{"val overrides = Seq(\n" + module + "\n)", 0},
		{"val example = \"\"\"\nlibraryDependencies += " + module + "\n\"\"\"", 0},
		{"libraryDependencies += " + module + "(key)", 0},
		{"libraryDependencies += " + module + " + suffix", 0},
		{"/* libraryDependencies += " + module + " */", 0},
	} {
		got, err := (scalaSBTBuildParser{}).Analyze("build.sbt", []byte(tc.src))
		if err != nil || len(got.Dependencies) != tc.count {
			t.Errorf("%s: %+v %v", tc.src, got, err)
		}
	}
}
