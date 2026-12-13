package analyze

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

type dotnetDepsJSONParserConfig struct{}
type dotnetDepsJSONParser struct{}

type dotnetDepsJSONFile struct {
	RuntimeTarget struct {
		Name string `json:"name"`
	} `json:"runtimeTarget"`
	Targets   map[string]json.RawMessage `json:"targets"`
	Libraries map[string]json.RawMessage `json:"libraries"`
}

var dotnetDepsPackageKey = regexp.MustCompile(
	`^[\pL\p{Nd}_][\pL\p{Nd}_.-]*/[0-9]+(?:\.[0-9]+){0,3}` +
		`(?:-[0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*)?(?:\+[0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*)?$`,
)

func newDotnetDepsJSONParser(dotnetDepsJSONParserConfig) (sourceAnalyzer, error) {
	return dotnetDepsJSONParser{}, nil
}

func (dotnetDepsJSONParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	var file dotnetDepsJSONFile
	if err := json.Unmarshal(bytes.TrimPrefix(content, []byte("\xef\xbb\xbf")), &file); err != nil {
		var shapeError *json.UnmarshalTypeError
		if errors.As(err, &shapeError) {
			return sourceAnalyzerResult{}, nil
		}
		return sourceAnalyzerResult{}, fmt.Errorf("parse .NET dependency manifest %q: %w", path, err)
	}
	runtimeTarget := file.RuntimeTarget.Name
	if strings.TrimSpace(runtimeTarget) == "" || !bytes.HasPrefix(file.Targets[runtimeTarget], []byte("{")) || file.Libraries == nil {
		return sourceAnalyzerResult{}, nil
	}

	var dependencies []DependencyReference
	var incomplete []string
	for _, key := range sortedStringKeys(file.Libraries) {
		var library map[string]json.RawMessage
		if err := json.Unmarshal(file.Libraries[key], &library); err != nil {
			continue
		}
		var libraryType string
		if err := json.Unmarshal(library["type"], &libraryType); err != nil || libraryType != "package" {
			continue
		}
		if !dotnetDepsPackageKey.MatchString(key) {
			incomplete = append(incomplete, fmt.Sprintf("libraries key %q: expected a NuGet package ID and exact version", key))
			continue
		}
		name, version, _ := strings.Cut(key, "/")
		dependencies = append(dependencies, DependencyReference{
			Raw:         key,
			Name:        name,
			Version:     version,
			SourceGroup: "libraries",
		})
	}
	return semanticAnalyzerResult(dependencies, incomplete), nil
}
