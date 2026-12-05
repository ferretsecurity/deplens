package analyze

import (
	"path/filepath"
	"testing"
)

func TestScanGradleVerificationMetadata(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "java", "gradle-verification"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	source := sourceForPath(t, result, "gradle/verification-metadata.xml")
	if source.Detector != "java-gradle-verification-metadata" || source.Form != FormChecksumFile || source.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete}) || len(source.Dependencies) != 1 {
		t.Fatalf("unexpected source: %+v", source)
	}
	dep := source.Dependencies[0]
	if dep.Name != "org.vafer:jdependency" || dep.Version != "2.11" || dep.PackageType != "maven" || dep.Relationship != RelationshipInconclusive {
		t.Fatalf("unexpected component: %+v", dep)
	}
}
