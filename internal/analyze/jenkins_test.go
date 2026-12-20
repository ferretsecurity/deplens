package analyze

import "testing"

func TestJenkinsPlugins(t *testing.T) {
	const location = "https://example.org/plugins/tool.hpi"
	for name, src := range map[string]string{
		"plugins.txt": "  git:2.1 # pinned\r\ntool:::" + location + "\n",
		"plugins.yml": "plugins:\n- artifactId: git\n  source: {version: '2.1'}\n- artifactId: tool\n  source: {url: " + location + "}\n",
	} {
		got, err := (jenkinsParser{}).Analyze(name, []byte(src))
		if err != nil || len(got.Dependencies) != 2 || got.Analysis.Extraction != ExtractionComplete {
			t.Fatal(got, err)
		}
		git, tool := got.Dependencies[0], got.Dependencies[1]
		if git.Raw != "git:2.1" || git.VersionConstraint != "2.1" || git.Version != "" || git.OriginKind != OriginRegistry || tool.OriginKind != OriginURL || tool.Attributes["source_url"] != location || tool.VersionConstraint != "" {
			t.Fatal(got)
		}
	}
}

func TestJenkinsNumericSelector(t *testing.T) {
	got, err := (jenkinsParser{}).Analyze("plugins.yaml", []byte("plugins:\n- artifactId: git\n  source: {version: 2.10}"))
	if err != nil || got.Analysis.Extraction != ExtractionPartial || len(got.Dependencies) != 1 || got.Dependencies[0].VersionConstraint != "" || got.Dependencies[0].Name != "git" {
		t.Fatal(got, err)
	}
}

func TestUnrelatedPluginLists(t *testing.T) {
	for _, src := range []string{"# git:2.3", "1:fragment\ngit:1", "vim:tw=78:ts=8:", "git:$VERSION", "tool:::file:///tmp/x", "foo:bar", "git:2\nnot a declaration", "git:::https://"} {
		got, err := (jenkinsParser{}).Analyze("plugins.txt", []byte(src))
		if err != nil || got.Recognized {
			t.Fatal(src, got, err)
		}
	}
}

func TestJenkinsOmitsURLCredentials(t *testing.T) {
	const location = "https://user:password@example.org/tool.hpi"
	for path, input := range map[string]string{
		"plugins.txt": "git:2.1\ntool:::" + location,
		"plugins.yml": "plugins:\n- artifactId: git\n- artifactId: tool\n  source: {url: " + location + "}",
	} {
		got, err := (jenkinsParser{}).Analyze(path, []byte(input))
		if err != nil || len(got.Dependencies) != 2 || got.Analysis.Extraction != ExtractionPartial {
			t.Fatal(got, err)
		}
		tool := got.Dependencies[1]
		if tool.Raw != "tool" || tool.OriginKind != OriginURL || tool.Attributes["source_url"] != "" {
			t.Fatal(tool)
		}
	}
}
