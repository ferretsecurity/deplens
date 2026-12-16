package analyze

import (
	"regexp"
	"strings"
)

func newPipfileParser(struct{}) (sourceAnalyzer, error) {
	return newTOMLParserWithTableEntry(tomlMatcherConfig{
		TableQueries: []string{"*"},
		ExcludeKeys:  []string{"source", "requires", "scripts", "pipenv"},
	}, parsePipfileEntry)
}

var pipfileName = regexp.MustCompile(`^[a-zA-Z0-9](?:[a-zA-Z0-9._-]*[a-zA-Z0-9])?$`)
var pipfileConstraint = regexp.MustCompile(`^(?:\*|(?:===|==|!=|~=|<=|>=|<|>)?\s*[vV]?[0-9][a-zA-Z0-9.*+!_-]*(?:\s*,\s*(?:===|==|!=|~=|<=|>=|<|>)\s*[vV]?[0-9][a-zA-Z0-9.*+!_-]*)*)$`)

func parsePipfileEntry(dep *DependencyReference, key string, value any) {
	version, _ := value.(string)
	var attrs map[string]string
	if table, ok := value.(map[string]any); ok {
		version, _ = table["version"].(string)
		attrs, ok = pipfileAttributes(table)
		if !ok {
			return
		}
	}
	if !pipfileName.MatchString(key) || !pipfileConstraint.MatchString(version) {
		return
	}
	switch dep.SourceGroup {
	case "packages":
		dep.Scope = ScopeRuntime
	case "dev-packages":
		dep.Scope = ScopeDevelopment
	default:
		return
	}
	dep.Attributes = attrs
	dep.Name = key
	dep.VersionConstraint = version
	dep.Relationship = RelationshipDirect
	dep.OriginKind = OriginRegistry
}

// Unknown fields can change the origin of an entry. Keep those entries raw.
func pipfileAttributes(table map[string]any) (map[string]string, bool) {
	attrs := make(map[string]string)
	for field, value := range table {
		text, _ := value.(string)
		switch field {
		case "version":
			continue
		case "extras":
			items, ok := value.([]any)
			if !ok {
				return nil, false
			}
			var extras []string
			for _, item := range items {
				extra, _ := item.(string)
				if !pipfileName.MatchString(extra) {
					return nil, false
				}
				extras = append(extras, extra)
			}
			if len(extras) > 0 {
				attrs["extras"] = strings.Join(extras, ",")
			}
		case "index":
			if !pipfileName.MatchString(text) {
				return nil, false
			}
			attrs["index"] = text
		case "markers", "sys_platform":
			if field == "sys_platform" {
				text = "sys_platform " + text
			}
			if attrs["marker"] != "" || validatePEP508Marker(text) != nil {
				return nil, false
			}
			attrs["marker"] = text
		default:
			return nil, false
		}
	}
	return attrs, true
}
