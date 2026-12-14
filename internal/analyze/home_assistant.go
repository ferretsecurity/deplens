package analyze

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
)

type homeAssistantConfig struct{}
type homeAssistantParser struct{}

func newHomeAssistantParser(homeAssistantConfig) (sourceAnalyzer, error) {
	return homeAssistantParser{}, nil
}

func (homeAssistantParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	var manifest struct {
		Domain       string            `json:"domain"`
		Name         string            `json:"name"`
		Requirements []json.RawMessage `json:"requirements"`
	}
	if json.Unmarshal(content, &manifest) != nil || manifest.Domain == "" || manifest.Domain != filepath.Base(filepath.Dir(path)) || strings.TrimSpace(manifest.Name) == "" || manifest.Requirements == nil {
		return sourceAnalyzerResult{}, nil
	}
	var deps []DependencyReference
	var incomplete []string
	for i, item := range manifest.Requirements {
		var raw string
		if err := json.Unmarshal(item, &raw); err != nil {
			incomplete = append(incomplete, fmt.Sprintf("requirements[%d] must be a string", i))
			continue
		}
		dep, err := parsePythonRequirement(raw)
		if err != nil {
			incomplete = append(incomplete, fmt.Sprintf("requirements[%d]: %v", i, err))
			continue
		}
		dep.SourceGroup = "requirements"
		deps = append(deps, dep)
	}
	return semanticAnalyzerResult(deps, incomplete), nil
}
