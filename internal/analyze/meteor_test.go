package analyze

import "testing"

func TestMeteorLiteralCalls(t *testing.T) {
	const describe = "Package.describe({});\n"
	const call = "Npm.depends({fake:'1'});"
	for _, input := range []string{
		call, describe + "// " + call, describe + "/* " + call + " */",
		describe + "const text = \"" + call + "\";", describe + "function f() {" + call + "}",
		describe + "Npm.depends(deps);", describe + "Npm.depends({a: version});",
		describe + "Npm.depends({[name]: '1'});", describe + "Npm.depends({ ...deps });",
	} {
		got, err := (meteorParser{}).Analyze("package.js", []byte(input))
		if err != nil || len(got.Dependencies) != 0 {
			t.Fatal(input, got, err)
		}
	}
	got, err := (meteorParser{}).Analyze("package.js", []byte(describe+`Npm.depends(/* comment */ {a: 'git+https://example.org/a.git#v1'}); Npm.depends({b:'2'});`))
	if err != nil || len(got.Dependencies) != 2 || got.Dependencies[0].OriginKind != OriginGit || got.Dependencies[1].Name != "b" {
		t.Fatal(got, err)
	}
}

func TestMeteorMixedEntries(t *testing.T) {
	input := []byte("Package.describe({}); Npm.depends({chalk: '5.3.0', dynamic: version});")
	got, err := (meteorParser{}).Analyze("package.js", input)
	if err != nil || len(got.Dependencies) != 1 || got.Dependencies[0].Name != "chalk" || got.Analysis.Extraction != ExtractionPartial {
		t.Fatal(got, err)
	}
}
