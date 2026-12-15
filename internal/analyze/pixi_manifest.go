package analyze

import (
	"fmt"
	"strings"

	"github.com/BurntSushi/toml"
)

type pixiManifestParser struct{}

func newPixiManifestParser(struct{}) (sourceAnalyzer, error) { return pixiManifestParser{}, nil }

func (pixiManifestParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	var document map[string]any
	if err := toml.Unmarshal(content, &document); err != nil {
		return sourceAnalyzerResult{}, fmt.Errorf("parse Pixi manifest %q: %w", path, err)
	}
	deps, messages := pixiDependencies(document, "")
	return semanticAnalyzerResult(deps, messages), nil
}

// Pixi uses the same tables in pixi.toml and under tool.pixi in pyproject.toml.
// Only visit dependency sections in known contexts, never task or environment data.
func pixiDependencies(document map[string]any, prefix string) ([]DependencyReference, []string) {
	var deps []DependencyReference
	var messages []string
	read := func(block map[string]any, base string, packageBlock bool) {
		sections := []string{"dependencies", "pypi-dependencies", "host-dependencies", "build-dependencies"}
		if packageBlock {
			sections = []string{"run-dependencies", "host-dependencies", "build-dependencies"}
		}
		for _, section := range sections {
			group := appendTOMLSection(base, section)
			raw, exists := block[section]
			if !exists {
				continue
			}
			entries, ok := raw.(map[string]any)
			if !ok {
				messages = append(messages, group+": expected a package table")
				continue
			}
			for _, name := range sortedStringKeys(entries) {
				dep, ok := pixiDependency(name, entries[name], group, section)
				if !ok {
					messages = append(messages, group+": unsupported package declaration for "+name)
					continue
				}
				deps = append(deps, dep)
			}
		}
	}
	readTargets := func(block map[string]any, base string, packageBlock bool) {
		read(block, base, packageBlock)
		targets, _ := block["target"].(map[string]any)
		for _, target := range sortedStringKeys(targets) {
			data, _ := targets[target].(map[string]any)
			read(data, appendTOMLSection(base, "target."+target), packageBlock)
		}
	}
	readTargets(document, prefix, false)
	features, _ := document["feature"].(map[string]any)
	for _, feature := range sortedStringKeys(features) {
		data, _ := features[feature].(map[string]any)
		readTargets(data, appendTOMLSection(prefix, "feature."+feature), false)
	}
	if pkg, ok := document["package"].(map[string]any); ok {
		readTargets(pkg, appendTOMLSection(prefix, "package"), true)
	}
	return deps, messages
}

func pixiDependency(name string, value any, group, section string) (DependencyReference, bool) {
	if name == "" || strings.ContainsAny(name, " \t\n\r/") {
		return DependencyReference{}, false
	}
	dep := DependencyReference{Name: name, PackageType: "conda", Scope: ScopeRuntime, Relationship: RelationshipDirect, OriginKind: OriginRegistry, SourceGroup: group}
	if section == "pypi-dependencies" {
		dep.PackageType = "pypi"
	}
	if section == "host-dependencies" || section == "build-dependencies" {
		dep.Scope = ScopeBuild
	}
	switch spec := value.(type) {
	case string:
		dep.VersionConstraint = strings.TrimSpace(spec)
		if dep.VersionConstraint == "" {
			return DependencyReference{}, false
		}
	case map[string]any:
		if v, ok := spec["version"]; ok {
			version, ok := v.(string)
			if !ok || strings.TrimSpace(version) == "" {
				return DependencyReference{}, false
			}
			dep.VersionConstraint = strings.TrimSpace(version)
		}
		for _, field := range []string{"channel", "build", "index", "git", "url", "path"} {
			if raw, exists := spec[field]; exists {
				s, ok := raw.(string)
				if !ok || strings.TrimSpace(s) == "" {
					return DependencyReference{}, false
				}
				if (field == "git" || field == "url" || field == "path") && dep.OriginKind != OriginRegistry {
					return DependencyReference{}, false
				}
				if dep.Attributes == nil {
					dep.Attributes = map[string]string{}
				}
				dep.Attributes[field] = s
				switch field {
				case "git":
					dep.OriginKind = OriginGit
				case "url":
					dep.OriginKind = OriginURL
				case "path":
					dep.OriginKind = OriginPath
				}
			}
		}
		if dep.VersionConstraint == "" && len(dep.Attributes) == 0 {
			return DependencyReference{}, false
		}
	default:
		return DependencyReference{}, false
	}
	serialized, ok := serializeTOMLValue(value)
	dep.Raw = name + " = " + serialized
	return dep, ok
}
