package analyze

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
)

type miseParser struct{}

func newMiseParser(struct{}) (sourceAnalyzer, error) { return miseParser{}, nil }

var miseToolName = regexp.MustCompile(`^@?[a-zA-Z0-9_][a-zA-Z0-9_.+-]*(?:/[a-zA-Z0-9_][a-zA-Z0-9_.+-]*)*$`)
var literalToolToken = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_+.-]*$`)

func (miseParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	var config map[string]any
	if err := toml.Unmarshal(content, &config); err != nil {
		return sourceAnalyzerResult{}, fmt.Errorf("parse mise file %q: %w", path, err)
	}
	tools, _ := config["tools"].(map[string]any)
	if len(tools) == 0 {
		return sourceAnalyzerResult{}, nil
	}
	aliases, _ := config["tool_alias"].(map[string]any)
	var deps []DependencyReference
	var notes []string
	for _, key := range slices.Sorted(maps.Keys(tools)) {
		selector, _ := tools[key].(string)
		field := key
		if table, ok := tools[key].(map[string]any); ok {
			selector, _ = table["version"].(string)
			for _, override := range []string{"path", "ref", "url", "prefix", "source"} {
				if _, exists := table[override]; exists {
					selector = ""
					break
				}
			}
			field += ".version"
		}
		target := key
		if alias, exists := aliases[key]; exists {
			if value, ok := alias.(string); ok {
				target = value
			} else if _, ok := alias.(map[string]any); !ok {
				target = ""
			}
		}
		backend, name, qualified := strings.Cut(target, ":")
		if !qualified {
			name = target
			backend = ""
		}
		if !miseToolName.MatchString(name) || !literalToolToken.MatchString(selector) || selector == "system" || (qualified && !literalToolToken.MatchString(backend)) {
			if len(notes) == 0 {
				notes = append(notes, "Some mise tools lack a supported literal name or version selector")
			}
			continue
		}
		dep := DependencyReference{Raw: fmt.Sprintf("%s = %q", field, selector), Name: name, VersionConstraint: selector, PackageType: "generic", SourceGroup: "tools", Scope: ScopeBuild, Relationship: RelationshipDirect}
		if qualified {
			dep.Attributes = map[string]string{"backend": backend}
			switch backend {
			case "npm", "cargo", "conda", "gem", "pypi":
				dep.PackageType = PackageType(backend)
			case "pipx":
				dep.PackageType = "pypi"
			case "go":
				dep.PackageType = "golang"
			}
		}
		if target != key {
			ensureDependencyAttribute(&dep, "declared_name", key)
		}
		deps = append(deps, dep)
	}
	return semanticAnalyzerResult(deps, notes), nil
}
