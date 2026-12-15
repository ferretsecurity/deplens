package analyze

import "testing"

func TestMiseLiteralTools(t *testing.T) {
	got, err := (miseParser{}).Analyze(".mise.toml", []byte(`[tools]
"pipx:ruff" = "latest"
"cargo:ruff" = "latest"
"github:Owner/Project" = "v1.2"
node = ["20","22"]
rust = {version = "stable"}
python = "{{env.PYTHON}}"
go = "system"
[tasks]
build = "1.2"
`))
	if err != nil || got.Analysis.Extraction != ExtractionPartial || len(got.Dependencies) != 3 {
		t.Fatal(got, err)
	}
	for i, typ := range []PackageType{"cargo", "generic", "pypi"} {
		d := got.Dependencies[i]
		if d.PackageType != typ || d.Attributes["backend"] == "" || d.Version != "" {
			t.Fatal(d)
		}
	}
	d := got.Dependencies[1]
	if d.Name != "Owner/Project" || d.VersionConstraint != "v1.2" || d.Attributes["backend"] != "github" {
		t.Fatal(d)
	}
}

func TestMiseRequiresTools(t *testing.T) {
	for _, src := range []string{"[tasks]\nnode='22'", "[tools]", "[env.tools]\nnode='22'"} {
		got, err := (miseParser{}).Analyze("mise.toml", []byte(src))
		if err != nil || got.Recognized || len(got.Dependencies) > 0 {
			t.Fatal(got, err)
		}
	}
}
