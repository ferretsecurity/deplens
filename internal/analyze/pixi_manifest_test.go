package analyze

import "testing"

func TestPixiManifest(t *testing.T) {
	result, err := (pixiManifestParser{}).Analyze("pixi.toml", []byte(`
[dependencies]
python = "=3.11"
[feature.test.target.linux-64.pypi-dependencies]
pytest = {version = "==8.1.1"}
[package.host-dependencies]
cmake = {channel = "conda-forge", version = ">=3"}
[tasks.foo.dependencies]
fake = "*"
`))
	if err != nil {
		t.Fatal(err)
	}
	d := result.Dependencies
	if len(d) != 3 || d[0].PackageType != "conda" || d[0].VersionConstraint != "=3.11" ||
		d[1].PackageType != "pypi" || d[1].VersionConstraint != "==8.1.1" || d[1].SourceGroup != "feature.test.target.linux-64.pypi-dependencies" ||
		d[2].Scope != ScopeBuild || d[2].Attributes["channel"] != "conda-forge" {
		t.Fatalf("%+v", d)
	}
}

func TestPixiInvalidEntries(t *testing.T) {
	result, err := (pixiManifestParser{}).Analyze("pixi.toml", []byte(`
[dependencies]
ok = { path = "../ok" }
bad = { git = "a", path = "b" }
invalid = {version = 1}
"bad name" = "*"
empty = {}
`))
	if err != nil || len(result.Dependencies) != 1 || result.Dependencies[0].OriginKind != OriginPath || result.Analysis.Extraction != ExtractionPartial {
		t.Fatalf("%+v %v", result, err)
	}
}
