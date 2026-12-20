package analyze

import "testing"

func TestScanTypstImports(t *testing.T) {
	result, err := Scan("../../testdata/typst", nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Sources) != 1 {
		t.Fatalf("sources: %+v", result.Sources)
	}
	s := sourceForPath(t, result, "main.typ")
	if s.Detector != "typst-imports" || len(s.Dependencies) != 3 {
		t.Fatalf("source: %+v", s)
	}
	for _, d := range s.Dependencies {
		if d.PackageType != "generic" || d.Scope != ScopeBuild || d.Relationship != RelationshipDirect {
			t.Fatalf("metadata: %+v", d)
		}
		switch d.Raw {
		case "@preview/example:1.2.3":
			if d.Name != "preview/example" || d.SourceGroup != "import" || d.Version != "1.2.3" || d.OriginKind != OriginRegistry {
				t.Fatalf("package: %+v", d)
			}
		case "lib.typ", "chapters/intro.typ":
			group := "import"
			if d.Raw == "chapters/intro.typ" {
				group = "include"
			}
			if d.Name != "" || d.Version != "" || d.OriginKind != OriginPath || d.Attributes["source_path"] != d.Raw || d.SourceGroup != group {
				t.Fatalf("path: %+v", d)
			}
		default:
			t.Fatalf("group: %+v", d)
		}
	}
}
