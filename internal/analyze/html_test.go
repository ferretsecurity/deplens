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
