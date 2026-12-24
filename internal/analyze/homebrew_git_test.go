package analyze

import (
	"path/filepath"
	"testing"
)

func TestHomebrewGitSources(t *testing.T) {
	const revision = "0123456789abcdef0123456789abcdef01234567"
	for _, tc := range []struct{ url, name, typ string }{
		{"https://github.com/acme/Tool.git", "acme/Tool", "github"},
		{"https://git.example.org/team/tools/tool.git", "git.example.org/team/tools/tool", "generic"},
	} {
		body := "class Tool < Formula\n  url \"" + tc.url + "\",\n      tag: \"release/v1.2\",\n      revision: \"" + revision + "\"\nend"
		got, err := (homebrewFormulaParser{}).Analyze("tool.rb", []byte(body))
		if err != nil || len(got.Dependencies) != 1 {
			t.Fatal(got, err)
		}
		d := got.Dependencies[0]
		if d.Name != tc.name || d.Version != "release/v1.2" || d.Raw != tc.url || string(d.PackageType) != tc.typ || d.OriginKind != OriginGit || d.Attributes["source_ref"] != revision || d.Attributes["source_ref_kind"] != "revision" || d.Attributes["source_url"] != tc.url {
			t.Fatal(d)
		}
	}
}

func TestHomebrewGitRejectAmbiguousSources(t *testing.T) {
	const rev = "0123456789abcdef0123456789abcdef01234567"
	for _, source := range []string{
		`"https://github.com/acme/tool.git", tag: "v1", revision: "123"`,
		`"https://github.com/acme/tool.git", tag: "#{version}", revision: "` + rev + `"`,
		`"https://github.com/acme/tool.git", branch: "main", revision: "` + rev + `"`,
		`"https://github.com/acme/tool.git", tag: "v1", revision: "` + rev + `" + suffix`,
		`"https://github.com/acme/tool/archive/refs/tags/rel/../v1.zip"`,
		`"https://github.com/acme/tool/archive/refs/tags/rel//v1.zip"`,
		`"https://github.com/acme/tool/archive/refs/tags/rel/v1.zip?download"`,
		`"https://github.com/acme/tool/archive/rel/v1.zip"`,
	} {
		got, err := (homebrewFormulaParser{}).Analyze("tool.rb", []byte("class Tool < Formula\n  url "+source+"\nend"))
		if err != nil || len(got.Dependencies) != 1 || got.Dependencies[0].Name != "" || got.Dependencies[0].Version != "" {
			t.Errorf("%s: %+v %v", source, got, err)
		}
	}
}

func TestScanHomebrewNestedTag(t *testing.T) {
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "Formula", "tool.rb"), `class Tool < Formula
  stable do
    url "https://github.com/acme/tool/archive/refs/tags/releases/cli/v2.1.tar.gz"
    resource "other" do
      url "https://github.com/acme/other/archive/refs/tags/releases/cli/v2.1.zip"
    end
  end
end`)
	got, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil || len(got.Sources) != 1 || len(got.Sources[0].Dependencies) != 1 {
		t.Fatal(got, err)
	}
	d := got.Sources[0].Dependencies[0]
	if d.Name != "acme/tool" || d.Version != "releases/cli/v2.1" {
		t.Fatal(d)
	}
}
