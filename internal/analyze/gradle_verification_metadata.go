package analyze

import (
	"encoding/xml"
	"fmt"
	"strings"
)

type gradleVerificationMetadataConfig struct{}
type gradleVerificationMetadataParser struct{}

func newGradleVerificationMetadataParser(gradleVerificationMetadataConfig) (sourceAnalyzer, error) {
	return gradleVerificationMetadataParser{}, nil
}

func (gradleVerificationMetadataParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	var metadata struct {
		XMLName    xml.Name
		Components []struct {
			Group   string `xml:"group,attr"`
			Name    string `xml:"name,attr"`
			Version string `xml:"version,attr"`
		} `xml:"components>component"`
	}
	if err := xml.Unmarshal(content, &metadata); err != nil {
		return sourceAnalyzerResult{}, fmt.Errorf("parse Gradle verification metadata %q: %w", path, err)
	}
	if metadata.XMLName.Local != "verification-metadata" {
		return sourceAnalyzerResult{}, nil
	}
	dependencies := make([]DependencyReference, 0, len(metadata.Components))
	var incomplete []string
	for _, component := range metadata.Components {
		group, name, version := strings.TrimSpace(component.Group), strings.TrimSpace(component.Name), strings.TrimSpace(component.Version)
		if group == "" || name == "" || version == "" {
			incomplete = []string{"component missing group, name, or version"}
			continue
		}
		coordinate := group + ":" + name
		dependencies = append(dependencies, DependencyReference{
			Raw:          coordinate + "@" + version,
			Name:         coordinate,
			Version:      version,
			Relationship: RelationshipInconclusive,
		})
	}
	sortDependencyReferences(dependencies)
	return semanticAnalyzerResult(dependencies, incomplete), nil
}
