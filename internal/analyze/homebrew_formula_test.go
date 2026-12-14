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
