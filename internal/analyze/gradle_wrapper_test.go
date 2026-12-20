package analyze

import "testing"

func TestGradleDistributionProperties(t *testing.T) {
	got, err := (gradleWrapperParser{}).Analyze("gradle-wrapper.properties", []byte(`distributionUrl=https://mirror.example/gradle-7.5-bin.zip
distributionUrl : https\://mirror.example/distributions/\
  gradle-8.2-rc-2-all.zip
# distributionUrl=https://mirror.example/gradle-4.0-bin.zip
`))
	if err != nil || len(got.Dependencies) != 1 || got.Dependencies[0].Version != "8.2-rc-2" {
		t.Fatalf("%+v %v", got, err)
	}
	for _, value := range []string{"https://example.org/app-1.0-bin.zip", "https://example.org/gradle-${VERSION}-all.zip", "https://name:secret@example.org/gradle-1.0-bin.zip"} {
		got, err := (gradleWrapperParser{}).Analyze("gradle-wrapper.properties", []byte("distributionUrl="+value))
		if err != nil || len(got.Dependencies) != 0 || got.Analysis.Extraction != ExtractionUnsupported {
			t.Fatalf("%+v %v", got, err)
		}
	}
}
