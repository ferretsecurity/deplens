package analyze

import (
	"path/filepath"
	"testing"
)

func TestScanMavenWrapper(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "java", "maven-tool"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, ".mvn/wrapper/maven-wrapper.properties")
	if s.Detector != "java-maven-wrapper" || len(s.Dependencies) != 2 {
		t.Fatalf("%+v", s)
	}
	want := map[string]string{"org.apache.maven:apache-maven": "3.9.9", "org.apache.maven.wrapper:maven-wrapper": "3.3.2"}
	for _, d := range s.Dependencies {
		if want[d.Name] != d.Version || d.Version == "" || d.PackageType != "maven" || d.Scope != ScopeBuild || d.Attributes["source_url"] != d.Raw {
			t.Fatalf("%+v", d)
		}
		delete(want, d.Name)
	}
}

func TestScanMavenWrapperScriptOnlyProperties(t *testing.T) {
	result, err := Scan("../../testdata/java/maven-tool/script-only", nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, ".mvn/wrapper/maven-wrapper.properties")
	if len(s.Dependencies) != 2 || s.Analysis.Extraction != ExtractionComplete {
		t.Fatal(s)
	}
	d := dependencyByName(t, s.Dependencies, "org.apache.maven.wrapper:maven-wrapper")
	if d.Version != "3.3.4" || d.Raw != d.Version || d.PackageType != "maven" || d.SourceGroup != "wrapperVersion" || d.Scope != ScopeBuild || d.Relationship != RelationshipDirect || d.Attributes["source_url"] != "" {
		t.Fatal(d)
	}
	if dependencyByName(t, s.Dependencies, "org.apache.maven:apache-maven").Version != "3.9.9" {
		t.Fatal(s)
	}
}

func TestScanMavenArchiveDistribution(t *testing.T) {
	result, err := Scan("../../testdata/java/maven-archive", nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, ".mvn/wrapper/maven-wrapper.properties")
	if len(s.Dependencies) != 1 || s.Analysis.Extraction != ExtractionComplete {
		t.Fatal(s)
	}
	d := dependencyByName(t, s.Dependencies, "org.apache.maven:apache-maven")
	const url = "https://archive.apache.org/dist/maven/maven-3/3.9.3/binaries/apache-maven-3.9.3-bin.zip"
	if d.Version != "3.9.3" || d.Raw != url || d.Attributes["source_url"] != url || d.SourceGroup != "distributionUrl" || d.Scope != ScopeBuild || d.Relationship != RelationshipDirect {
		t.Fatal(d)
	}
}
