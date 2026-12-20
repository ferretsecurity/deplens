package analyze

import "testing"

func TestPipfileEntry(t *testing.T) {
	for _, v := range []string{"*", "==1.2.*", ">=1.2, <2", "1.2.3", "~=1.2.3rc1"} {
		d := DependencyReference{Raw: "original", SourceGroup: "packages"}
		parsePipfileEntry(&d, "My_Package", v)
		if d.Name != "My_Package" || d.VersionConstraint != v || d.Raw != "original" || d.Version != "" || d.Scope != ScopeRuntime || d.OriginKind != OriginRegistry || d.Relationship != RelationshipDirect {
			t.Fatal(d)
		}
	}
	for _, v := range []any{"", "file:///tmp/package", "${VERSION}", "../src", "==", "git+https://example.org/pkg", true, map[string]any{"path": "../src"}} {
		d := DependencyReference{SourceGroup: "packages"}
		parsePipfileEntry(&d, "demo", v)
		if d.Name != "" || d.VersionConstraint != "" {
			t.Fatal(d)
		}
	}
}

func TestGenericTOMLStaysRaw(t *testing.T) {
	p, err := newTOMLQueryParser(tomlMatcherConfig{TableQueries: []string{"*"}})
	if err != nil {
		t.Fatal(err)
	}
	got, err := p.Analyze("Pipfile", []byte("[packages]\nexample='==2'"))
	if err != nil || len(got.Dependencies) != 1 || got.Dependencies[0].Name != "" || got.Dependencies[0].Raw != `example = "==2"` {
		t.Fatal(got, err)
	}
}

func TestPipfileInlineRegistryGuards(t *testing.T) {
	for _, field := range []string{`path = "../pkg"`, `git = "https://example.org/pkg"`, `file = "pkg.whl"`, `editable = true`, `version_other = "*"`, `extras = "cli"`, `extras = ["test", 1]`, `extras = ["a,b"]`, `index = "${INDEX}"`, `markers = "not valid"`, `markers = "sys_platform == 'win32'", sys_platform = "== 'linux'"`} {
		p, err := newPipfileParser(struct{}{})
		if err != nil {
			t.Fatal(err)
		}
		result, err := p.Analyze("Pipfile", []byte("[packages]\ndemo = {version='==1', "+field+"}"))
		if err != nil || len(result.Dependencies) != 1 {
			t.Fatal(field, result, err)
		}
		d := result.Dependencies[0]
		if d.Raw == "" || d.Name != "" || d.VersionConstraint != "" || len(d.Attributes) > 0 || d.OriginKind != "" {
			t.Fatal(field, d)
		}
	}
}
