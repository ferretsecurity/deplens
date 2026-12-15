package analyze

import "testing"

func TestSkbuildSetupImports(t *testing.T) {
	for _, test := range []struct {
		source string
		want   int
	}{
		{"from skbuild import setup\nsetup()", 1},
		{"from skbuild import (setup as build,)\nbuild()", 1},
		{"import skbuild as sk\nsk.setup()", 1},
		{"import skbuild\nif __name__ == '__main__':\n    skbuild.setup()", 1},
		{"import skbuild\nskbuild.setup=other\nskbuild.setup()", 0},
		{"from skbuild import setup\nsetup=other\nsetup()", 0},
		{"from skbuild import setup\nfrom unrelated import setup\nsetup()", 0},
		{"setup()\nfrom skbuild import setup", 0},
		{"from skbuild import setup\ndef unused():\n    setup()", 0},
		{"from .skbuild import setup\nsetup()", 0},
		{"from skbuild import setup\nother.setup()", 0},
		{"from skbuild import setup\nfrom other import *\nsetup()", 0},
		{"from skbuild import *\nsetup()", 0},
		{"# from skbuild import setup\nsetup()", 0},
		{"from skbuild import setup\nsetup(", 0},
	} {
		if got := pythonImportedSetupCalls([]byte(test.source), "skbuild"); len(got) != test.want {
			t.Errorf("%q: got %v, want %d", test.source, got, test.want)
		}
	}
}
