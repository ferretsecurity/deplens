package analyze

import "testing"

func TestGalaxyRequirements(t *testing.T) {
	got, err := (ansibleParser{}).Analyze("requirements.yml", []byte(`
roles:
 - src: example.web
   name: alias
   version: 2.10
 - src: https://example.org/a.git
   name: example.wrong
   scm: git
collections:
 - community.general
 - name: example.local
   type: dir
 - name: example.template
   version: "{{ version }}"
`))
	if err != nil || got.Analysis.Extraction != ExtractionPartial || len(got.Dependencies) != 3 {
		t.Fatalf("%+v %v", got, err)
	}
	role, git, c := got.Dependencies[0], got.Dependencies[1], got.Dependencies[2]
	if git.Name != "https://example.org/a.git" || git.OriginKind != OriginGit || git.Attributes["source_ref"] != "" {
		t.Fatal(git)
	}
	if role.Name != "example.web" || role.VersionConstraint != "2.10" || role.SourceGroup != "roles" || c.Name != "community.general" || c.SourceGroup != "collections" {
		t.Fatalf("%+v", got)
	}
	unrelated, err := (ansibleParser{}).Analyze("galaxy.yml", []byte("dependencies: {example.wrong: 1}"))
	if err != nil || unrelated.Recognized {
		t.Fatalf("%+v %v", unrelated, err)
	}
}

func TestGalaxyGitRoleList(t *testing.T) {
	got, err := (ansibleParser{}).Analyze("requirements.yaml", []byte(`
- name: local_alias
  src: git+https://example.org/org/repo.git
  version: v1.2.3
`))
	if err != nil || len(got.Dependencies) != 1 {
		t.Fatalf("%+v %v", got, err)
	}
	d := got.Dependencies[0]
	if d.Name != "https://example.org/org/repo.git" || d.Raw != "git+"+d.Name || d.Attributes["source_url"] != d.Name || d.Attributes["source_ref"] != "v1.2.3" || d.Version != "" || d.VersionConstraint != "" {
		t.Fatal(d)
	}
}

func TestGalaxyGitInvalid(t *testing.T) {
	got, err := (ansibleParser{}).Analyze("requirements.yml", []byte(`
roles:
 - {src: https://example.org/repo, scm: hg}
 - {src: git+https://example.org/repo, scm: svn}
 - {src: "https://example.org/{{ repo }}", scm: git}
 - {src: https://example.org/repo, scm: git, version: "{{ version }}"}
 - {src: https://user:pass@example.org/repo, scm: git}
 - {src: "https://example.org/repo?key=value", scm: git}
 - {name: https://example.org/repo, scm: git}
collections:
 - {name: example.bad, type: git}
 - {name: file://host/path, type: git}
 - {name: https://example.org/repo, type: dir}
`))
	if err != nil || len(got.Dependencies) != 0 || len(got.Diagnostics) != 10 {
		t.Fatalf("%+v %v", got, err)
	}
}
