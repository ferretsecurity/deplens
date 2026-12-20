package analyze

import (
	"bytes"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/distribution/reference"
)

type quadletParser struct{}

func newQuadletParser(struct{}) (sourceAnalyzer, error) { return quadletParser{}, nil }

var quadletUnitName = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.@-]*\.(build|image)$`)

func (quadletParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	section := map[string]string{".container": "Container", ".image": "Image", ".volume": "Volume"}[filepath.Ext(path)]
	if section == "" || bytes.IndexByte(content, 0) >= 0 {
		return sourceAnalyzerResult{}, nil
	}
	image, driver := quadletFields(content, section)
	if image == "" || (section == "Volume" && driver != "image") {
		return sourceAnalyzerResult{}, nil
	}

	var dep DependencyReference
	if quadletUnitName.MatchString(image) {
		dep = DependencyReference{Raw: image, Name: image, PackageType: "generic", OriginKind: OriginPath, Attributes: map[string]string{"source_path": image}}
	} else {
		var ok bool
		dep, ok = dockerImageDependency(image)
		if _, err := reference.Parse(image); err != nil || !ok {
			return semanticAnalyzerResult(nil, []string{"unresolved Quadlet image in " + section + ".Image"}), nil
		}
	}
	dep.SourceGroup = section + ".Image"
	dep.Scope = ScopeRuntime
	dep.Relationship = RelationshipDirect
	return semanticAnalyzerResult([]DependencyReference{dep}, nil), nil
}

func quadletFields(content []byte, section string) (image, driver string) {
	active, continued := false, false
	for line := range strings.SplitSeq(string(content), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		// A continuation of another directive cannot start an Image assignment.
		previous := continued
		continued = strings.HasSuffix(line, "\\")
		if previous || line == "" {
			continue
		}
		if strings.HasPrefix(line, "[") {
			active = line == "["+section+"]"
			continue
		}
		if !active {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		value = strings.TrimSpace(value)
		if len(value) >= 2 && (value[0] == '"' || value[0] == '\'') && value[0] == value[len(value)-1] {
			value = value[1 : len(value)-1]
		}
		switch strings.TrimSpace(key) {
		case "Image":
			image = value
		case "Driver":
			driver = value
		}
	}
	return image, driver
}
