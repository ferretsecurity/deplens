package analyze

import (
	"path/filepath"
	"testing"
)

func TestScanMavenLatin1Parent(t *testing.T) {
	root := t.TempDir()
	const header = `<?xml version="1.0" encoding="ISO-8859-1"?>`
	mustWriteFile(t, filepath.Join(root, "pom.xml"), header+
		"<project><groupId>example</groupId><artifactId>parent</artifactId><version>1</version>"+
		"<properties><library>caf\xe9</library></properties></project>")
	mustWriteFile(t, filepath.Join(root, "child/pom.xml"), header+`<project>
	  <parent><groupId>example</groupId><artifactId>parent</artifactId><version>1</version></parent>
	  <artifactId>child</artifactId><dependencies><dependency>
	    <groupId>demo</groupId><artifactId>${library}</artifactId><version>2.0</version>
	  </dependency></dependencies></project>`)
	got, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	child := sourceForPath(t, got, "child/pom.xml")
	if child.Analysis.Extraction != ExtractionComplete || len(child.Dependencies) != 2 {
		t.Fatal(child)
	}
	d := dependencyByName(t, child.Dependencies, "demo:café")
	assertDependency(t, d, d.Name, "2.0", "dependencies", RelationshipDirect, ScopeRuntime)
}

func TestMavenUnknownEncoding(t *testing.T) {
	_, err := (mavenPOMParser{}).Analyze("pom.xml", []byte(`<?xml version="1.0" encoding="unknown-encoding"?><project/>`))
	if err == nil {
		t.Fatal("expected a decoding error")
	}
}
