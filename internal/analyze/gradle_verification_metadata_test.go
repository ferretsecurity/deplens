package analyze

import "testing"

func TestGradleVerificationMetadata(t *testing.T) {
	for _, tc := range []struct {
		name, content string
		recognized    bool
		analysis      SourceAnalysis
	}{
		{"trust only", `<verification-metadata><configuration><trusted-artifacts><trust group="g" name="a" version="1"/></trusted-artifacts></configuration></verification-metadata>`, true, SourceAnalysis{PresenceAbsent, ExtractionComplete}},
		{"missing version", `<verification-metadata><components><component group="g" name="a"/><component group="g" name="b" version="2"/></components></verification-metadata>`, true, SourceAnalysis{PresencePresent, ExtractionPartial}},
		{"different root", `<project><components><component group="g" name="a" version="1"/></components></project>`, false, SourceAnalysis{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result, err := (gradleVerificationMetadataParser{}).Analyze("verification-metadata.xml", []byte(tc.content))
			if err != nil || result.Recognized != tc.recognized || result.Analysis != tc.analysis {
				t.Fatalf("Analyze = %+v, %v", result, err)
			}
		})
	}
}
