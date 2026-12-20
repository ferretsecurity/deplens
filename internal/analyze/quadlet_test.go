package analyze

import (
	"strings"
	"testing"
)

func TestQuadletFields(t *testing.T) {
	digest := "sha256:" + strings.Repeat("a", 64)
	got, err := (quadletParser{}).Analyze("tool.container", []byte("[Container]\r\nImage=old\r\nImage = 'org/tool:v3@"+digest+"'\n[Service]\nImage=unrelated"))
	if err != nil || len(got.Dependencies) != 1 {
		t.Fatal(got, err)
	}
	d := got.Dependencies[0]
	if d.Name != "org/tool" || d.Version != "v3" || d.Attributes["digest"] != digest || d.SourceGroup != "Container.Image" || d.Scope != ScopeRuntime || d.Relationship != RelationshipDirect {
		t.Fatal(d)
	}
	for _, name := range []string{"cache.build", "base.image"} {
		got, err = (quadletParser{}).Analyze("job.container", []byte("[Container]\nImage="+name))
		if err != nil || len(got.Dependencies) != 1 || got.Dependencies[0].OriginKind != OriginPath || got.Dependencies[0].Attributes["source_path"] != name {
			t.Fatal(name, got, err)
		}
	}
}

func TestQuadletBoundaries(t *testing.T) {
	for _, s := range []string{"[Unit]\nImage=alpine", "[Container]\n# Image=x\n;Image=y", "[Container]\nImage=foo\nImage=", "[Container]\nExec=echo \\\n# comment\nImage=not-a-dependency", "[Container]\nImage=x\x00"} {
		got, err := (quadletParser{}).Analyze("test.container", []byte(s))
		if err != nil || got.Recognized {
			t.Fatal(s, got, err)
		}
	}
	for _, raw := range []string{"$IMAGE", "foo:%i", "bad image", "image@sha256:abc", "\"open", "foo:\\"} {
		got, err := (quadletParser{}).Analyze("test.image", []byte("[Image]\nImage="+raw))
		if err != nil || len(got.Dependencies) != 0 || got.Analysis.Extraction != ExtractionUnsupported || len(got.Diagnostics) != 1 {
			t.Fatal(raw, got, err)
		}
	}
}
