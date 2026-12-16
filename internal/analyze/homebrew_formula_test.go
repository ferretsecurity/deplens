package analyze

import "testing"

func TestFormulaSourceArchives(t *testing.T) {
	for _, tc := range []struct{ url, name, version string }{
		{"https://github.com/org/project/archive/v1.3.2.tar.gz", "org/project", "v1.3.2"},
		{"https://github.com/org/project/releases/download/2.3/tool.tar.xz", "org/project", "2.3"},
		{"https://registry.npmjs.org/@demo/my-cli/-/my-cli-1.0.2.tgz", "@demo/my-cli", "1.0.2"},
		{"https://github.com.example/org/project/archive/v1.0.tar.gz", "", ""},
	} {
		got, ok := formulaSource(tc.url)
		if !ok || got.Name != tc.name || got.Version != tc.version || got.Relationship != RelationshipInconclusive {
			t.Errorf("%s: %+v", tc.url, got)
		}
	}
}
func TestHomebrewFormulaSkipsDynamicAndNestedURLs(t *testing.T) {
	got, err := (homebrewFormulaParser{}).Analyze("tool.rb", []byte(`class Tool < Formula
  url "https://example.com/#{version}/tool.tar.gz"
  resource "data" do
    url "https://github.com/org/other/archive/1.0.zip"
  end
  depends_on "toolchain" => :build
end`))
	if err != nil || len(got.Dependencies) != 1 || got.Dependencies[0].Name != "toolchain" || got.Analysis.Extraction != ExtractionPartial {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestFormulaRegistryArchives(t *testing.T) {
	const base = "https://files.pythonhosted.org/packages/aa/bb/012345678901234567890123456789012345678901234567890123456789/"
	for _, tc := range []struct {
		url           string
		kind          PackageType
		name, version string
	}{
		{base + "Example_tool.core-1.2.3.tar.gz", "pypi", "example-tool-core", "1.2.3"},
		{"https://static.crates.io/crates/my-tool/my-tool-2.0.1.crate", "cargo", "my-tool", "2.0.1"},
		{base + "name-latest.tar.gz", "", "", ""},
		{base + "name-1.2.zip", "", "", ""},
		{base + "name%2Ftool-1.2.tar.gz", "", "", ""},
		{"https://files.pythonhosted.org/packages/ab/cd/short/tool-1.0.tar.gz", "", "", ""},
		{"https://static.crates.io/crates/tool/other-1.2.3.crate", "", "", ""},
		{"https://static.crates.io.evil.example/crates/tool/tool-1.2.3.crate", "", "", ""},
		{"https://static.crates.io/crates/tool/tool-1.2.crate", "", "", ""},
	} {
		d, ok := formulaSource(tc.url)
		if !ok || d.PackageType != tc.kind || d.Name != tc.name || d.Version != tc.version || d.Raw != tc.url || d.Attributes["source_url"] != tc.url {
			t.Errorf("%s: %+v", tc.url, d)
		}
	}
}

func TestFormulaStableURLScope(t *testing.T) {
	result, err := (homebrewFormulaParser{}).Analyze("tool.rb", []byte(`class Tool < Formula
  stable do
    resource "data" do
      url "https://github.com/org/data/archive/1.0.zip"
    end
    url "https://github.com/org/tool/archive/2.0.zip"
  end
  head do
    url "https://github.com/org/dev/archive/3.0.zip"
  end
  test do
    stable do
      url "https://github.com/org/test/archive/4.0.zip"
    end
  end
end`))
	if err != nil || len(result.Dependencies) != 1 || result.Dependencies[0].Name != "org/tool" {
		t.Fatalf("%+v %v", result, err)
	}
}
