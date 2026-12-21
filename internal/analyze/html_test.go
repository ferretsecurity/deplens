package analyze

import "testing"

func TestCDNJSRejectsUnrelatedURLs(t *testing.T) {
	for _, raw := range []string{
		"https://cdnjs.cloudflare.com.example/ajax/libs/lib/1.2/app.js",
		"https://other@cdnjs.cloudflare.com/ajax/libs/lib/1/app.js",
		"https://cdnjs.cloudflare.com/ajax/libs/lib/{{version}}/app.js",
		"https://cdnjs.cloudflare.com/ajax/libs/lib/1/../app.js",
		"https://cdnjs.cloudflare.com/ajax/libs/lib/1/",
		"file://cdnjs.cloudflare.com/ajax/libs/lib/1/app.js",
	} {
		if _, ok := cdnjsDependency(raw); ok {
			t.Errorf("accepted %q", raw)
		}
	}
}

func TestHTMLAssetSelection(t *testing.T) {
	got, err := (htmlExternalScriptsParser{}).Analyze("index.html", []byte(`
 <!-- <script src="https://cdnjs.cloudflare.com/ajax/libs/ignored/2/app.js"></script> -->
 <script data-src="https://example.com/ignored.js"></script>
 <link rel="icon" href="https://cdnjs.cloudflare.com/ajax/libs/ignored/2/app.ico">
 <link rel="stylesheet" href="https://example.com/site.css">
 <script src="https://example.com/app.js"></script>
 <script type="module">import "https://cdnjs.cloudflare.com/ajax/libs/lib/1.2.3/module.js"</script>`))
	if err != nil || len(got.Dependencies) != 2 {
		t.Fatalf("%+v %v", got, err)
	}
	if got.Dependencies[0].Raw != "https://example.com/app.js" || got.Dependencies[0].Name != "" || got.Dependencies[1].Name != "lib" {
		t.Fatalf("%+v", got)
	}
}

func TestHTMLImportMapPreservesURL(t *testing.T) {
	const markup = `<script type="importmap">{"imports":{"lib":"HTTPS://example.com/lib.js"}}</script>`
	got, err := (htmlExternalScriptsParser{}).Analyze("index.html", []byte(markup))
	if err != nil || len(got.Dependencies) != 1 || got.Dependencies[0].Raw != "HTTPS://example.com/lib.js" {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestHTMLConditionalComments(t *testing.T) {
	const script = `<script src="https://example.com/legacy.js"></script>`
	for _, tc := range []struct {
		html  string
		count int
	}{
		{"<!--[if IE]>" + script + "<![endif]-->", 1},
		{"<!--[if LTE ie 5.5 ]>" + script + "<![ENDIF]-->", 1},
		{"<!--[if lt IE]>" + script + "<![endif]-->", 0},
		{"<!--[if IE 8]>" + script + "<![endif]-->", 1},
		{"<!--[if gt IE 8]><!-->" + script + "<!--<![endif]-->", 1},
		{"<!--[if preview]>" + script + "<![endif]-->", 0},
		{"<!--[if IE]>" + script + "-->", 0},
		{"<!--[if IE]>" + script + "<![endif]", 0},
		{"<!-- " + script + " -->", 0},
		{"<textarea><!--[if IE]>" + script + "<![endif]--></textarea>", 0},
	} {
		got, err := (htmlExternalScriptsParser{}).Analyze("index.html", []byte(tc.html))
		if err != nil || len(got.Dependencies) != tc.count {
			t.Errorf("%s: got %+v, %v", tc.html, got, err)
		}
	}
}

func TestHTMLModuleImportsIgnoreJavaScriptCommentsAndStrings(t *testing.T) {
	for _, body := range []string{
		`// import "https://example.com/fake.js";`,
		`/* import "https://example.com/fake.js"; */`,
		`const example = 'import "https://example.com/fake.js"';`,
		"const example = `import 'https://example.com/fake.js'`;",
		`const regex = /import "https:\/\/example.com\/fake.js"/;`,
	} {
		got, err := (htmlExternalScriptsParser{}).Analyze("index.html", []byte(`<script type="module">`+body+`</script>`))
		if err != nil || got.Recognized || len(got.Dependencies) != 0 {
			t.Errorf("%s: Analyze = %+v, %v", body, got, err)
		}
	}
}

func TestHTMLModuleImportsPreserveRealURLs(t *testing.T) {
	const body = `
// import "https://example.com/fake.js"
/* import "https://example.com/fake2.js" */
const example = 'import "https://example.com/fake3.js"';
import "https://example.com/side.js";
import value from 'https://example.com/default.js';
import /* comment */ { other } from "https://example.com/named.js";
import * as ns from "https://example.com/namespace.js";
`
	got, err := (htmlExternalScriptsParser{}).Analyze("index.html", []byte(`<script type="module">`+body+`</script>`))
	if err != nil || len(got.Dependencies) != 4 {
		t.Fatalf("Analyze = %+v, %v", got, err)
	}
	for i, name := range []string{"side", "default", "named", "namespace"} {
		if got.Dependencies[i].Raw != "https://example.com/"+name+".js" {
			t.Errorf("dependency %d = %+v", i, got.Dependencies[i])
		}
	}
}
