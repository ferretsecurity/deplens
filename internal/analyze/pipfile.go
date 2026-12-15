package analyze

import "regexp"

func newPipfileParser(struct{}) (sourceAnalyzer, error) {
	return newTOMLParserWithTableEntry(tomlMatcherConfig{
		TableQueries: []string{"*"},
		ExcludeKeys:  []string{"source", "requires", "scripts", "pipenv"},
	}, parsePipfileEntry)
}

var pipfileName = regexp.MustCompile(`^[a-zA-Z0-9](?:[a-zA-Z0-9._-]*[a-zA-Z0-9])?$`)
var pipfileConstraint = regexp.MustCompile(`^(?:\*|(?:===|==|!=|~=|<=|>=|<|>)?\s*[vV]?[0-9][a-zA-Z0-9.*+!_-]*(?:\s*,\s*(?:===|==|!=|~=|<=|>=|<|>)\s*[vV]?[0-9][a-zA-Z0-9.*+!_-]*)*)$`)

func parsePipfileEntry(dep *DependencyReference, key string, value any) {
	version, ok := value.(string)
	if !ok || !pipfileName.MatchString(key) || !pipfileConstraint.MatchString(version) {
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
	dep.Name = key
	dep.VersionConstraint = version
	dep.Relationship = RelationshipDirect
	dep.OriginKind = OriginRegistry
}
