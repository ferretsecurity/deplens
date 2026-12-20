package analyze

import "testing"

func TestAsdfSelectors(t *testing.T) {
	got, err := (asdfParser{}).Analyze("", []byte("# node 22\r\n python\t3.12 3.11 system # fallback\r\ngolang ref:main path:/tmp/go\nnodejs ${NODE}\njava openjdk-17.0.2\n"))
	if err != nil || got.Analysis.Extraction != ExtractionPartial || len(got.Dependencies) != 3 {
		t.Fatal(got, err)
	}
	for i, raw := range []string{"python 3.12", "python 3.11", "java openjdk-17.0.2"} {
		if got.Dependencies[i].Raw != raw {
			t.Fatal(got)
		}
	}
}

func TestAsdfNoLiteralTools(t *testing.T) {
	got, err := (asdfParser{}).Analyze("", []byte("nodejs system\n# ruby 3\npython\n./tool 1\n"))
	if err != nil || len(got.Dependencies) != 0 || got.Analysis.Presence != PresenceAbsent {
		t.Fatal(got, err)
	}
}
