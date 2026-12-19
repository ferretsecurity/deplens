package analyze

import (
	"fmt"

	"go.yaml.in/yaml/v4"
)

type pnpmWorkspaceConfig struct{}
type pnpmWorkspaceParser struct{}

func newPNPMWorkspaceParser(pnpmWorkspaceConfig) (sourceAnalyzer, error) {
	return pnpmWorkspaceParser{}, nil
}

func (pnpmWorkspaceParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	var workspace struct {
		Overrides map[string]yaml.Node `yaml:"overrides"`
	}
	if err := yaml.Unmarshal(content, &workspace); err != nil {
		return sourceAnalyzerResult{}, fmt.Errorf("parse pnpm workspace %q: %w", path, err)
	}
	if len(workspace.Overrides) == 0 {
		return sourceAnalyzerResult{Recognized: true, Analysis: identifiedAnalysis()}, nil
	}
	entries := make(map[string]any, len(workspace.Overrides))
	for selector, node := range workspace.Overrides {
		// Preserve numeric version spelling, including trailing zeros.
		switch node.ShortTag() {
		case "!!str", "!!int", "!!float":
			entries[selector] = node.Value
		default:
			entries[selector] = nil
		}
	}
	deps, messages := javascriptReplacements("overrides", entries)
	return semanticAnalyzerResult(deps, messages), nil
}
