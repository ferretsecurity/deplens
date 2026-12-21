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
	if err != nil || got.Analysis.Extraction != ExtractionPartial || len(got.Dependencies) != 4 {
		t.Fatal(got, err)
	}
	for i, typ := range []PackageType{"cargo", "generic", "pypi"} {
		d := got.Dependencies[i]
		if d.PackageType != typ || d.Attributes["backend"] == "" || d.Version != "" {
			t.Fatal(d)
		}
	}
	rust := dependencyByName(t, got.Dependencies, "rust")
	if rust.VersionConstraint != "stable" || rust.Raw != `rust.version = "stable"` || rust.Version != "" {
		t.Fatal(rust)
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

func TestMiseTableSelectorBoundaries(t *testing.T) {
	got, err := (miseParser{}).Analyze("mise.toml", []byte(`[tools]
dynamic = { version = "${VERSION}" }
numeric = { version = 22 }
systemtool = { version = "system" }
local = { version = "1", path = "./tool" }
remote = { version = "1", url = "https://example.org" }
branch = { version = "1", ref = "main" }
other = { version = "1", source = "local" }
prefix = { version = "1", prefix = "2" }
missing = { profile = "minimal" }
[tools.rust]
version = "1.90.0"
components = "clippy"
[settings.demo]
version = "1"
`))
	if err != nil || got.Analysis.Extraction != ExtractionPartial || len(got.Dependencies) != 1 || got.Dependencies[0].Name != "rust" || got.Dependencies[0].VersionConstraint != "1.90.0" {
		t.Fatal(got, err)
	}
}

func TestMiseBackendAlias(t *testing.T) {
	got, err := (miseParser{}).Analyze("mise.toml", []byte(`[tool_alias]
myruff = "pipx:ruff"
unused = "npm:unused"
[tools]
myruff = "0.12.1"
"cargo:ruff" = "0.1.0"
`))
	if err != nil || got.Analysis.Extraction != ExtractionComplete || len(got.Dependencies) != 2 {
		t.Fatalf("%+v: %v", got, err)
	}
	d := got.Dependencies[1]
	if d.Name != "ruff" || d.PackageType != "pypi" || d.Attributes["backend"] != "pipx" || d.Attributes["declared_name"] != "myruff" || d.Raw != `myruff = "0.12.1"` {
		t.Fatalf("%+v", d)
	}
	if got.Dependencies[0].PackageType != "cargo" {
		t.Fatalf("%+v", got.Dependencies[0])
	}
}

func TestMiseUnsupportedBackendAlias(t *testing.T) {
	for _, target := range []string{`"{{env.BACKEND}}:ruff"`, `"pipx:ruff[extras=test]"`, `true`} {
		got, err := (miseParser{}).Analyze("mise.toml", []byte("[tool_alias]\nmyruff = "+target+"\n[tools]\nmyruff = '1.0'\nnode = '22'\n"))
		if err != nil || got.Analysis.Extraction != ExtractionPartial || len(got.Dependencies) != 1 || got.Dependencies[0].Name != "node" {
			t.Fatalf("%+v: %v", got, err)
		}
	}
}
