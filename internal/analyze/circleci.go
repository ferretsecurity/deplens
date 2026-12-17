package analyze

import (
	"fmt"
	"path/filepath"
	"regexp"

	"github.com/distribution/reference"
	"go.yaml.in/yaml/v4"
)

type circleCIParser struct{}

func newCircleCIParser(struct{}) (sourceAnalyzer, error) { return circleCIParser{}, nil }

var circleOrb = regexp.MustCompile(`^([a-z0-9][a-z0-9_-]*/[a-z0-9][a-z0-9_-]*)@([a-zA-Z0-9][a-zA-Z0-9_.-]*)$`)
var circleOrbVersion = regexp.MustCompile(`^[0-9]+(\.[0-9]+){0,2}$`)

func (circleCIParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	var incomplete []string
	var root map[string]any
	if err := yaml.Unmarshal(content, &root); err != nil {
		// Some configs repeat merge keys or merge unrelated step lists.
		// Recover only unambiguous declarations and preserve the diagnostic.
		root = circlePartialConfig(content)
		if root == nil {
			return sourceAnalyzerResult{}, fmt.Errorf("parse CircleCI config %q: %w", path, err)
		}
		incomplete = append(incomplete, fmt.Sprintf("partial CircleCI config: %v", err))
	}
	switch fmt.Sprint(root["version"]) {
	case "2", "2.0", "2.1":
	default:
		return sourceAnalyzerResult{}, nil
	}
	var deps []DependencyReference
	orbs, _ := asStringMap(root["orbs"])
	for _, alias := range sortedAnyMapKeys(orbs) {
		value := orbs[alias]
		if _, ok := asStringMap(value); ok {
			continue // Inline orb definition.
		}
		raw, _ := value.(string)
		m := circleOrb.FindStringSubmatch(raw)
		if m == nil {
			incomplete = append(incomplete, "unresolved CircleCI orb "+alias)
			continue
		}
		d := DependencyReference{Raw: raw, Name: m[1], SourceGroup: "orbs." + alias, PackageType: "generic", OriginKind: OriginRegistry, Scope: ScopeBuild, Relationship: RelationshipDirect}
		if circleOrbVersion.MatchString(m[2]) {
			d.VersionConstraint = m[2]
		} else {
			incomplete = append(incomplete, "unsupported CircleCI orb selector for "+alias)
		}
		deps = append(deps, d)
	}
	for _, section := range []string{"jobs", "executors"} {
		entries, _ := asStringMap(root[section])
		for _, name := range sortedAnyMapKeys(entries) {
			entry, _ := asStringMap(entries[name])
			docker, present := entry["docker"]
			if !present {
				continue
			}
			group := section + "." + name + ".docker"
			images, ok := docker.([]any)
			if !ok {
				incomplete = append(incomplete, "unresolved CircleCI Docker list in "+group)
				continue
			}
			for i, item := range images {
				image, _ := asStringMap(item)
				raw, _ := image["image"].(string)
				field := fmt.Sprintf("%s[%d].image", group, i)
				d, ok := dockerImageDependency(raw)
				if _, err := reference.Parse(raw); err != nil || !ok {
					incomplete = append(incomplete, "unresolved CircleCI image in "+field)
					continue
				}
				d.SourceGroup = field
				d.Scope = ScopeBuild
				d.Relationship = RelationshipDirect
				deps = append(deps, d)
			}
		}
	}
	if base := filepath.Base(path); base != "config.yml" && base != "config.yaml" {
		// A standalone orb list can be an example rather than a pipeline.
		hasPipeline := false
		for _, section := range []string{"jobs", "executors", "commands", "workflows"} {
			if entries, ok := asStringMap(root[section]); ok && len(entries) > 0 {
				hasPipeline = true
				break
			}
		}
		if len(deps) == 0 || !hasPipeline {
			return sourceAnalyzerResult{}, nil
		}
	}
	sortDependencyReferences(deps)
	return semanticAnalyzerResult(deps, incomplete), nil
}

func circlePartialConfig(content []byte) map[string]any {
	var doc struct {
		Version   string
		Orbs      map[string]any
		Jobs      map[string]yaml.Node
		Executors map[string]yaml.Node
	}
	if yaml.Unmarshal(content, &doc) != nil {
		return nil
	}
	root := map[string]any{"version": doc.Version, "orbs": doc.Orbs}
	for section, entries := range map[string]map[string]yaml.Node{"jobs": doc.Jobs, "executors": doc.Executors} {
		result := map[string]any{}
		for name, entry := range entries {
			if entry.Kind != yaml.MappingNode {
				continue
			}
			var direct, inherited []*yaml.Node
			for i := 0; i < len(entry.Content); i += 2 {
				key, value := entry.Content[i], entry.Content[i+1]
				if key.Value == "docker" {
					direct = append(direct, value)
				}
				if key.ShortTag() == "!!merge" {
					var defaults map[string]yaml.Node
					if value.Decode(&defaults) != nil {
						inherited = append(inherited, nil)
						continue
					}
					if node, ok := defaults["docker"]; ok {
						inherited = append(inherited, &node)
					}
				}
			}
			if len(direct) == 0 {
				direct = inherited
			}
			var images []any
			if len(direct) == 1 && direct[0] != nil && direct[0].Decode(&images) == nil {
				result[name] = map[string]any{"docker": images}
			}
		}
		root[section] = result
	}
	return root
}
