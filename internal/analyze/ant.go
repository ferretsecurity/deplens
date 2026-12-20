package analyze

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"regexp"
	"strings"
)

type antParser struct{}

func newAntParser(antMatcherConfig) (sourceAnalyzer, error) { return antParser{}, nil }

const antMavenNamespace = "antlib:org.apache.maven.artifact.ant"

var antCoordinatePart = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.-]*$`)

// Ant tasks are identified by their namespace, independent of the chosen prefix.
// Only dependency elements directly inside the supported Maven tasks count.
func antDependencyGroup(parents []xml.Name) string {
	if len(parents) < 2 || parents[0] != (xml.Name{Local: "project"}) {
		return ""
	}
	parents = parents[1:]
	if parents[0] == (xml.Name{Local: "target"}) {
		parents = parents[1:]
	}
	if len(parents) == 0 || parents[0].Space != antMavenNamespace {
		return ""
	}
	switch parents[0].Local {
	case "dependencies":
		if len(parents) == 1 {
			return "dependencies"
		}
	case "pom":
		if len(parents) == 1 {
			return "dependencies"
		}
		if len(parents) == 2 && parents[1] == (xml.Name{Local: "dependencyManagement"}) {
			return "dependencyManagement"
		}
	}
	return ""
}

func antAttributes(element xml.StartElement) map[string]string {
	values := map[string]string{}
	for _, a := range element.Attr {
		if a.Name.Space != "" {
			continue
		}
		if _, duplicate := values[a.Name.Local]; duplicate {
			return nil
		}
		values[a.Name.Local] = strings.TrimSpace(a.Value)
	}
	return values
}

func antDependency(el xml.StartElement) (mavenDependency, bool) {
	a := antAttributes(el)
	if !antCoordinatePart.MatchString(a["groupId"]) || !antCoordinatePart.MatchString(a["artifactId"]) {
		return mavenDependency{}, false
	}
	return mavenDependency{
		mavenCoordinate: mavenCoordinate{GroupID: a["groupId"], ArtifactID: a["artifactId"], Version: a["version"]},
		Scope:           a["scope"], Type: a["type"], Classifier: a["classifier"], Optional: a["optional"],
	}, true
}

func (antParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	fallback := sourceAnalyzerResult{Recognized: true, Analysis: identifiedAnalysis()}
	if !bytes.Contains(content, []byte(antMavenNamespace)) {
		return fallback, nil
	}
	decoder := xml.NewDecoder(bytes.NewReader(content))
	var stack []xml.Name
	var direct, managed []mavenDependency
	var incomplete []string
	props := mavenInterpolationProperties{}
	rootSeen := false
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return sourceAnalyzerResult{}, fmt.Errorf("parse Ant build %q: %w", path, err)
		}
		switch el := token.(type) {
		case xml.StartElement:
			if len(stack) == 0 {
				if rootSeen {
					return sourceAnalyzerResult{}, fmt.Errorf("multiple roots in Ant build %q", path)
				}
				rootSeen = true
			}
			parents := stack
			stack = append(stack, el.Name)
			switch el.Name {
			case xml.Name{Local: "property"}:
				if len(parents) != 1 || parents[0] != (xml.Name{Local: "project"}) {
					continue
				}
				attrs := antAttributes(el)
				key, value := attrs["name"], attrs["value"]
				if key != "" {
					_, duplicate := props[key]
					props[key] = mavenPropertyValue{text: value, available: !duplicate && value != "" && !strings.Contains(value, "$")}
				}
			case xml.Name{Local: "dependency"}:
				group := antDependencyGroup(parents)
				if group == "" {
					continue
				}
				dep, ok := antDependency(el)
				if !ok {
					incomplete = append(incomplete, "Ant Maven dependency requires literal groupId and artifactId")
					continue
				}
				if group == "dependencyManagement" {
					managed = append(managed, dep)
				} else {
					direct = append(direct, dep)
				}
			}
		case xml.EndElement:
			stack = stack[:len(stack)-1]
		}
	}
	if len(direct)+len(managed)+len(incomplete) == 0 {
		return fallback, nil
	}
	deps, incomplete := appendMavenDependencies(nil, incomplete, direct, "dependencies", RelationshipDirect, "", props, nil)
	deps, incomplete = appendMavenDependencies(deps, incomplete, managed, "dependencyManagement", RelationshipInconclusive, "", props, nil)
	sortDependencyReferences(deps)
	return semanticAnalyzerResult(deps, incomplete), nil
}
