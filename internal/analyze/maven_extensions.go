package analyze

import (
	"encoding/xml"
	"fmt"
)

type mavenExtensionsConfig struct{}
type mavenExtensionsParser struct{}

func newMavenExtensionsParser(mavenExtensionsConfig) (sourceAnalyzer, error) {
	return mavenExtensionsParser{}, nil
}

func (mavenExtensionsParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	var doc struct {
		XMLName    xml.Name
		Extensions []mavenCoordinate `xml:"extension"`
	}
	if err := unmarshalMavenPOM(content, &doc); err != nil {
		return sourceAnalyzerResult{}, fmt.Errorf("parse Maven extensions %q: %w", path, err)
	}
	if doc.XMLName.Local != "extensions" {
		return sourceAnalyzerResult{}, nil
	}
	var deps []DependencyReference
	var notes []string
	for _, ext := range doc.Extensions {
		deps, notes = appendMavenReference(deps, notes, ext, DependencyReference{SourceGroup: "extensions", Scope: ScopeBuild, Relationship: RelationshipDirect}, nil)
	}
	return semanticAnalyzerResult(deps, notes), nil
}
