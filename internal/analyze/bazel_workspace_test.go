package analyze

import "testing"

func TestBazelWorkspaceArchive(t *testing.T) {
	got, err := (bazelWorkspaceParser{}).Analyze("WORKSPACE", []byte(`
http_archive(
 name = "alias",
 urls = [
   "https://mirror.example.org/library.zip",
   "https://github.com/Org/library/archive/refs/tags/v1.2.3.zip",
   "https://github.com/Org/library/archive/v1.2.3.tar.gz",
 ],
)
http_archive(name = "dynamic", url = ARCHIVE)
`))
	if err != nil || len(got.Dependencies) != 1 || got.Analysis.Extraction != ExtractionPartial {
		t.Fatalf("%+v %v", got, err)
	}
	d := got.Dependencies[0]
	if d.Name != "Org/library" || d.Raw != "https://github.com/Org/library/archive/refs/tags/v1.2.3.zip" || d.Attributes["source_ref"] != "v1.2.3" || d.Attributes["source_url"] != d.Raw {
		t.Fatal(d)
	}
}

func TestBazelWorkspaceRejectsAmbiguousArchives(t *testing.T) {
	const url = `"https://github.com/org/library/archive/v1.zip"`
	for _, text := range []string{
		"http_archive(url=" + url + ", urls=[" + url + "])",
		"http_archive(url=" + url + ", url=" + url + ")",
		"http_archive(urls=[" + url + ", other])",
		"http_archive(urls=[" + url + ", 'https://github.com/org/library/archive/v2.zip'])",
		"http_archive(urls=[" + url + ", 'https://github.com/org/other/archive/v1.zip'])",
		"http_archive(url=" + url + ", **options)",
		"http_archive(url=" + url + " + suffix)",
		"other.http_archive(url=" + url + ")",
		"def helper():\n    http_archive(url=" + url + ")",
		"# http_archive(url=" + url + ")",
		`http_archive(url="https://github.com.example.org/org/library/archive/v1.zip")`,
		`http_archive(url="https://github.com/org/library/archive/refs/heads/main.zip")`,
	} {
		got, err := (bazelWorkspaceParser{}).Analyze("WORKSPACE", []byte(text))
		if err != nil || len(got.Dependencies) > 0 || got.Analysis.Extraction == ExtractionComplete {
			t.Fatalf("%s: %+v %v", text, got, err)
		}
	}
}

func TestBazelGitPins(t *testing.T) {
	load := "load(\"" + bazelGitRules + "\", \"new_git_repository\")\n"
	rule := "new_git_repository(name='lib', remote='https://github.com/example/lib', "
	commit := "commit='1234567890123456789012345678901234567890'"
	for _, input := range []string{rule + commit + ")", load + rule + "tag=variable)", load + rule + "commit='short')", load + rule + commit + ", tag='v2')", load + rule + "branch='main')"} {
		got, err := (bazelWorkspaceParser{}).Analyze("WORKSPACE", []byte(input))
		if err != nil || len(got.Dependencies) != 0 {
			t.Fatalf("%s: %+v %v", input, got, err)
		}
	}
	got, err := (bazelWorkspaceParser{}).Analyze("WORKSPACE", []byte(load+rule+commit+")"))
	if err != nil || len(got.Dependencies) != 1 || got.Dependencies[0].Attributes["source_ref_kind"] != "commit" {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestBazelGitBindings(t *testing.T) {
	const call = "(name='lib', remote='https://github.com/example/lib', tag='v1')"
	module := "repo = use_repo_rule('" + bazelGitRules + "', 'git_repository', dev_dependency=True)\nrepo" + call +
		"\nrepo = other\nrepo" + call + "\ngit_repository" + call
	got, err := (bazelModuleParser{}).Analyze("MODULE.bazel", []byte(module))
	if err != nil || len(got.Dependencies) != 1 || got.Dependencies[0].Scope != ScopeDevelopment {
		t.Fatalf("%+v %v", got, err)
	}

	macro := "load('" + bazelGitRules + "', 'git_repository')\ndef deps():\n    git_repository" + call
	got, err = (bazelArchiveMacroParser{}).Analyze("deps.bzl", []byte(macro))
	if err != nil || len(got.Dependencies) != 1 || got.Dependencies[0].Name != "example/lib" {
		t.Fatalf("%+v %v", got, err)
	}
}
