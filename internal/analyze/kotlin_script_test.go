package analyze

import "testing"

func TestKotlinScriptHeader(t *testing.T) {
	const annotation = `@file:DependsOn("a:b:1")`
	for _, body := range []string{
		"// " + annotation, "/* outer /* nested */\n" + annotation + "\n*/",
		"val s = \"\"\"\n" + annotation + "\n\"\"\"",
		`@file:DependsOn("a:b:$version")`, `@file:DependsOn("a:b:" + version)`,
		`@file:DependsOn("file.jar", options = arrayOf("a:b:1"))`,
		`@file:Repository("a:b:1")`, `@file:DependsOn("a::1")`, `@file:DependsOn("a:b:1"`,
	} {
		got, err := (kotlinScriptParser{}).Analyze("test.main.kts", []byte(body))
		if err != nil || got.Recognized || len(got.Dependencies) != 0 {
			t.Fatal(body, got, err)
		}
	}
	got, err := (kotlinScriptParser{}).Analyze("test.main.kts", []byte("\uFEFF/* a /* b */ c */\r\n"+`@file:DependsOn("a:b:1","c:d:2",options=arrayOf("e:f:3","x:y:4"))`))
	if err != nil || len(got.Dependencies) != 2 || got.Dependencies[1].Name != "c:d" {
		t.Fatal(got, err)
	}
}

func TestKotlinScriptVersionSyntax(t *testing.T) {
	got, err := (kotlinScriptParser{}).Analyze("test.main.kts", []byte(`@file:DependsOn("a:b:(4.11,4.12]", "c:d:1.3@pom")
import org.example.Type
/*`))
	if err != nil || len(got.Dependencies) != 2 || got.Dependencies[0].VersionConstraint != "(4.11,4.12]" || got.Dependencies[1].VersionConstraint != "1.3" || got.Dependencies[1].Attributes["extension"] != "pom" {
		t.Fatal(got, err)
	}
}
