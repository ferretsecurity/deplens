package analyze

import (
	"path/filepath"
	"testing"
)

func TestScanGradleLiteralVersions(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "gradle", "literal-versions"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "build.gradle")
	if len(s.Dependencies) != 2 || s.Analysis.Extraction != ExtractionComplete {
		t.Fatalf("%+v", s)
	}
	codec := dependencyByName(t, s.Dependencies, "org.example:codec")
	if codec.VersionConstraint != "[2.4.0]" || codec.Raw != "org.example:codec:$codecVersion" {
		t.Fatalf("%+v", codec)
	}
	client := dependencyByName(t, s.Dependencies, "org.example:client")
	if client.VersionConstraint != "[1.3.0]" || client.Raw != "org.example:client:${apiVersion}" {
		t.Fatalf("%+v", client)
	}
}

func TestScanGradleBlockVersions(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "gradle", "block-versions"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "build.gradle")
	codec := dependencyByName(t, s.Dependencies, "org.example:codec")
	if codec.VersionConstraint != "[1.2.0]" || codec.SourceGroup != "implementation" {
		t.Fatalf("%+v", codec)
	}
	client := dependencyByName(t, s.Dependencies, "org.example:client")
	if client.VersionConstraint != "[2.0]" || client.SourceGroup != "constraints.api" || client.Raw != "org.example:client:${apiVersion}" {
		t.Fatalf("%+v", client)
	}
}
