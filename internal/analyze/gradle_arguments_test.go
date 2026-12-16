package analyze

import "testing"

func TestGradleCallArguments(t *testing.T) {
	script := `
 def engine = 'org.example:engine:3.+'
 dependencies {
   implementation engine
   def bom = platform('org.example:bom:1.0')
   testImplementation bom
   add("compileOnly", "org.example:processor:4.2")
   implementation 'org.example:one',
     'org.example:two:2.1'
 }
 resolutionStrategy.force(
   'org.example:core:1.2',
   'org.example:util:1.3'
 )
 `
	result, err := (gradleBuildParser{}).Analyze("build.gradle", []byte(script))
	if err != nil || len(result.Dependencies) != 7 {
		t.Fatalf("%+v %v", result, err)
	}
	for _, name := range []string{"engine", "bom", "processor", "one", "two", "core", "util"} {
		dependencyByName(t, result.Dependencies, "org.example:"+name)
	}
	if d := dependencyByName(t, result.Dependencies, "org.example:processor"); d.SourceGroup != "compileOnly" || d.Scope != ScopeBuild || d.VersionConstraint != "[4.2]" {
		t.Fatal(d)
	}
	if d := dependencyByName(t, result.Dependencies, "org.example:util"); d.Relationship != RelationshipInconclusive {
		t.Fatal(d)
	}
}

func TestGradleAmbiguousArguments(t *testing.T) {
	for _, file := range []string{"build.gradle", "build.gradle.kts"} {
		for _, script := range []string{
			`resolutionStrategy { force("bad:conflict:1", "bad:conflict:2") }`,
			`dependencies { add("bad:config:1", value) }`,
			`dependencies { add("implementation", "bad:prefix:1" + suffix) }`,
			`dependencies { other.add("implementation", "bad:receiver:1") }`,
			`dependencies { implementation(local, nested("bad:nested:1")) }`,
			`def a = "bad:old:1"
a = other
dependencies {
 implementation a
}`,
			`val a = "bad:shadowed:1"
dependencies {
 val a = "bad:local:2"
 implementation(a)
}`,
			`tasks {
 val a = "bad:sibling:1"
}
dependencies {
 implementation(a)
}`,
			`// project.dependencies.add("implementation", "bad:comment:1")`,
		} {
			got, err := (gradleBuildParser{}).Analyze(file, []byte(script))
			if err != nil || len(got.Dependencies) != 0 {
				t.Errorf("%s %q: %+v %v", file, script, got, err)
			}
		}
	}
}
