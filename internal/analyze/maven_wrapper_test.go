package analyze

import "testing"

func TestMavenWrapperCoordinates(t *testing.T) {
	const base = "https://mirror.example/io/takari/maven-wrapper/"
	got, err := (mavenWrapperParser{}).Analyze("", []byte("wrapperUrl=ignore\nwrapperUrl : "+base+"0.5.6/\\\n maven-wrapper-0.5.6.jar"))
	if err != nil || len(got.Dependencies) != 1 || got.Dependencies[0].Name != "io.takari:maven-wrapper" || got.Dependencies[0].Version != "0.5.6" {
		t.Fatalf("%+v %v", got, err)
	}
	for _, value := range []string{base + "0.5.5/maven-wrapper-0.5.6.jar", base + "${v}/maven-wrapper-${v}.jar", "https://name:secret@example.org/io/takari/maven-wrapper/0.5.6/maven-wrapper-0.5.6.jar", base + "0.5.6/maven-wrapper-0.5.6.jar?token=abc"} {
		got, err := (mavenWrapperParser{}).Analyze("", []byte("wrapperUrl="+value))
		if err != nil || len(got.Dependencies) != 0 || got.Analysis.Extraction != ExtractionUnsupported {
			t.Fatalf("%+v %v", got, err)
		}
	}
}
