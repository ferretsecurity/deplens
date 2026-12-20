package analyze

import "testing"

func TestMavenExtensionsShape(t *testing.T) {
	const ext = `<extension><groupId>org.example</groupId><artifactId>demo</artifactId><version>1</version></extension>`
	for _, tc := range []struct {
		xml        string
		recognized bool
		count      int
	}{
		{"<extensions>" + ext + "</extensions>", true, 1},
		{"<project>" + ext + "</project>", false, 0},
		{"<extensions><nested>" + ext + "</nested></extensions>", true, 0},
		{"<extensions><extension><artifactId>demo</artifactId></extension></extensions>", true, 0},
	} {
		got, err := (mavenExtensionsParser{}).Analyze("extensions.xml", []byte(tc.xml))
		if err != nil || got.Recognized != tc.recognized || len(got.Dependencies) != tc.count {
			t.Errorf("%s: %+v %v", tc.xml, got, err)
		}
	}
	if _, err := (mavenExtensionsParser{}).Analyze("extensions.xml", []byte("<extensions>")); err == nil {
		t.Fatal("expected invalid XML error")
	}
}
