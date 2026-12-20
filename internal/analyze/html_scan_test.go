package analyze

import (
	"path/filepath"
	"testing"
)

func TestScanCDNJSAssets(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "html", "cdnjs"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "index.html")
	if len(s.Dependencies) != 2 || s.Detector != "html-external-scripts" {
		t.Fatalf("%+v", s)
	}
	font := dependencyByName(t, s.Dependencies, "font-awesome")
	if font.Version != "6.7.2" || font.OriginKind != OriginURL || font.Scope != ScopeRuntime || font.SourceGroup != "cdnjs" {
		t.Fatalf("%+v", font)
	}
	js := dependencyByName(t, s.Dependencies, "jquery")
	if js.Version != "3.7.1" || js.Raw != "https://cdnjs.cloudflare.com/ajax/libs/jquery/3.7.1/jquery.min.js?cache=1" || js.Attributes["source_url"] != js.Raw {
		t.Fatalf("%+v", js)
	}
}

func TestScanHTMLConditionalAssets(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "html", "conditional"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "index.html")
	if len(s.Dependencies) != 2 || s.Detector != "html-external-scripts" {
		t.Fatalf("%+v", s)
	}
	for name, version := range map[string]string{"html5shiv": "3.7.3", "github-fork-ribbon-css": "0.2.0"} {
		dep := dependencyByName(t, s.Dependencies, name)
		if dep.Version != version || dep.SourceGroup != "cdnjs" || dep.Attributes["source_url"] != dep.Raw {
			t.Fatalf("%+v", dep)
		}
	}
}
