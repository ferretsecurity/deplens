package analyze

import "testing"

func TestTypstImports(t *testing.T) {
	for _, test := range []struct{ text, raw string }{
		{"\ufeff  #import \"@preview/a-b:0.1.2\" as lib\r\n", "@preview/a-b:0.1.2"},
		{`#import "../lib.typ": *`, "../lib.typ"},
		{`#include "/part.typ" // trailing comment`, "/part.typ"},
		{`#import "./local.typ";`, "./local.typ"},
	} {
		got, err := (typstParser{}).Analyze("entry.typ", []byte(test.text))
		if err != nil || len(got.Dependencies) != 1 || got.Dependencies[0].Raw != test.raw {
			t.Errorf("%s: %+v %v", test.text, got, err)
		}
	}
}

func TestTypstIgnoresExamplesAndComputedPaths(t *testing.T) {
	const hidden = `#import "@preview/hidden:1.2.3"`
	for _, text := range []string{
		"// " + hidden, "/* outer /* nested */\n" + hidden + "\n*/",
		"```typ\n" + hidden + "\n```", "\x60\n" + hidden + "\n\x60",
		"#let example = \"text\n" + hidden + "\n\"",
		`\#include "wrong.typ"`, `#include "a.typ" + suffix`, `#import module`,
		`#import "@preview/foo:latest"`, `#import "@preview/foo:1.2"`,
		`#import "@test/foo:1.2.3"`, `#include "@preview/foo:1.2.3"`, `#include "https://example.com/a.typ"`,
	} {
		got, err := (typstParser{}).Analyze("ignored.typ", []byte(text))
		if err != nil || got.Recognized || len(got.Dependencies) > 0 {
			t.Errorf("%q: %+v %v", text, got, err)
		}
	}
}

func TestTypstResumesAfterRawAndComments(t *testing.T) {
	text := "/*\n/* inner */\n*/\n```\n`\n#import \"hidden.typ\"\n```\n#import \"actual.typ\""
	got, err := (typstParser{}).Analyze("main.typ", []byte(text))
	if err != nil || len(got.Dependencies) != 1 || got.Dependencies[0].Raw != "actual.typ" {
		t.Fatalf("%+v %v", got, err)
	}
}
