package analyze

import "testing"

func TestFormulaSourceArchives(t *testing.T) {
	for _, tc := range []struct{ url, name, version string }{
		{"https://github.com/org/project/archive/v1.3.2.tar.gz", "org/project", "v1.3.2"},
		{"https://github.com/org/project/releases/download/2.3/tool.tar.xz", "org/project", "2.3"},
		{"https://registry.npmjs.org/@demo/my-cli/-/my-cli-1.0.2.tgz", "@demo/my-cli", "1.0.2"},
		{"https://github.com.example/org/project/archive/v1.0.tar.gz", "", ""},
	} {
		got, ok := formulaSource(tc.url, "", false)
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
		d, ok := formulaSource(tc.url, "", false)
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

func TestFormulaReleaseIdentity(t *testing.T) {
	for _, tc := range []struct{ file, class, url string }{
		{"other.rb", "Tool", "https://example.org/tool-2.0.zip"},
		{"tool.rb", "Other", "https://example.org/tool-2.0.zip"},
		{"tool.rb", "Tool", "https://example.org/other-2.0.zip"},
		{"tool.rb", "Tool", "https://example.org/tool-2.0-rc.zip"},
		{"tool.rb", "Tool", "https://example.org/tool-2.0.zip/"},
		{"tool.rb", "Tool", "https://example.org/tool-2.0.zip?download"},
		{"tool.rb", "Tool", "https://example.org/tool-2.0.zip#hash"},
		{"tool.rb", "Tool", "https://static.crates.io/tool-2.0.zip"},
	} {
		result, err := (homebrewFormulaParser{}).Analyze(tc.file, []byte("class "+tc.class+" < Formula\n  url \""+tc.url+"\"\nend"))
		if err != nil || len(result.Dependencies) != 1 {
			t.Fatal(result, err)
		}
		d := result.Dependencies[0]
		if d.Name != "" || d.Version != "" || d.Raw != tc.url {
			t.Fatal(tc, d)
		}
	}
}

func TestFormulaRequirementPreamble(t *testing.T) {
	const preamble = `require "language/perl"
class ToolRequirement < Requirement
  url "https://example.org/tool-9.9.zip"
`
	const body = `class Tool < Formula
  url "https://example.org/tool-1.0.zip"
end`
	for _, prefix := range []string{preamble, "other_call()\n", "require dynamic\n"} {
		result, err := (homebrewFormulaParser{}).Analyze("tool.rb", []byte(prefix+body))
		if err != nil || result.Recognized {
			t.Fatal(result, err)
		}
	}
	result, err := (homebrewFormulaParser{}).Analyze("tool.rb", []byte(preamble+"end\n"+body))
	if err != nil || len(result.Dependencies) != 1 || result.Dependencies[0].Version != "1.0" {
		t.Fatal(result, err)
	}
}

func TestFormulaReleaseArchiveVariants(t *testing.T) {
	for _, tc := range []struct{ formula, archive string }{
		{"tiny-tool", "Tiny-Tool-1.2.3.tar.gz"},
		{"tool", "tool_1.2.3.orig.tar.xz"},
		{"tool", "tool_v1.2.3.zip"},
		{"tool", "tool-v1.2.3.tar.bz2"},
		{"tool", "tool-1.2.3-Source.tar.gz"},
		{"tool", "tool-1.2.3.src.tgz"},
		{"tool", "tool-1.2.3-src.zip"},
		{"tool", "tool-everywhere-src-1.2.3.tar.xz"},
		{"tool-everywhere-src", "tool-everywhere-src-1.2.3.tar.xz"},
	} {
		raw := "https://example.org/releases/" + tc.archive
		d, ok := formulaSource(raw, tc.formula, false)
		if !ok || d.Name != tc.formula || d.Version != "1.2.3" || d.Raw != raw || d.Attributes["source_url"] != raw {
			t.Errorf("%+v: %+v", tc, d)
		}
	}
	for _, file := range []string{"toolbox-1.2.tar.gz", "tool_1.2.orig.tar.gz?download", "Tool-v2.0.zip#hash", "tool_1.2-beta.zip", "tool-v1.zip", "tool-1.2.3-bin.zip", "tool-1.2-rc.tar.gz", "tool_v1.2.tar.gz/", "tool%5F1.2.tar.gz", "tool_1.2.zip.sig"} {
		d, ok := formulaSource("https://example.org/"+file, "tool", false)
		if !ok || d.Name != "" || d.Version != "" {
			t.Errorf("%s: %+v", file, d)
		}
	}
}

func TestFormulaArchiveIdentityWithoutVersion(t *testing.T) {
	for _, raw := range []string{
		"https://example.org/Tiny-Tool-1.4rc5.tar.gz",
		"https://example.org/1.2/tiny-tool-1.2-bin.zip",
		"https://www.apache.org/dyn/closer.lua?path=tools/apache-tiny-tool-1.2-bin.tar.gz",
		"https://codeberg.org/org/tiny-tool/archive/v1.2.tar.gz",
		"https://git.sr.ht/~owner/tiny-tool/archive/1.2.3-1.tar.gz",
		"https://files.pythonhosted.org/packages/aa/bb/012345678901234567890123456789012345678901234567890123456789/tiny-tool-1.2.tar.gz",
	} {
		d, ok := formulaSource(raw, "tiny-tool", true)
		if !ok || d.Name != "tiny-tool" || d.Version != "" || d.Raw != raw {
			t.Errorf("%s: %+v", raw, d)
		}
	}
	for _, raw := range []string{
		"https://example.org/tiny-tool-1.4rc5.tar.gz#mirror",
		"https://example.org/tiny-tool-1.4rc5.tar.gz?download",
		"https://www.apache.org/dyn/closer.lua?path=../tiny-tool-1.2.zip",
		"https://www.apache.org/dyn/closer.lua?path=x&path=tiny-tool-1.2.zip",
		"https://codeberg.org/org/other/archive/v1.2.tar.gz",
		"https://git.sr.ht/~owner/tiny-tool/archive/main.tar.gz",
		"https://files.pythonhosted.org/packages/tiny-tool-1.2.tar.gz",
	} {
		d, ok := formulaSource(raw, "tiny-tool", true)
		if !ok || d.Name != "" || d.Version != "" {
			t.Errorf("%s: %+v", raw, d)
		}
	}
}

func TestFormulaChecksumScope(t *testing.T) {
	const checksum = "  sha256 \"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\""
	for _, lines := range [][]string{
		nil, {"  sha256 \"short\""}, {"  " + checksum}, {"  resource \"extra\" do", checksum},
		{"  url \"https://example.org/other\"", checksum},
	} {
		if formulaHasChecksum(lines, "  ") {
			t.Errorf("unexpected checksum for %q", lines)
		}
	}
	if !formulaHasChecksum([]string{"  mirror \"https://example.org/mirror\"", checksum}, "  ") {
		t.Fatal("missing checksum after mirror")
	}
	d, ok := formulaSource("https://example.org/tool-1.0.2a.tar.gz", "tool", false)
	if !ok || d.Name != "" || d.Version != "" {
		t.Fatalf("ambiguous archive without checksum: %+v", d)
	}
}
