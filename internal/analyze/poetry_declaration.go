package analyze

import (
	"net/url"
	"strings"
)

const (
	poetryMainGroup   = "tool.poetry.dependencies"
	poetryLegacyGroup = "tool.poetry.dev-dependencies"
	poetryGroupPrefix = "tool.poetry.group."
)

func isPoetryDeclarationGroup(group string) bool {
	return group == poetryMainGroup || group == poetryLegacyGroup ||
		(strings.HasPrefix(group, poetryGroupPrefix) && strings.HasSuffix(group, ".dependencies"))
}

func parsePoetryDeclaration(dependency *DependencyReference, name string, value any, document map[string]any) {
	if strings.EqualFold(name, "python") || !pyRequirementNamePattern.MatchString(name) {
		return
	}
	parsed := *dependency
	scope := poetryDeclarationScope(parsed.SourceGroup, document)
	switch value := value.(type) {
	case string:
		if _, valid := parsePoetryConstraint(value); !valid {
			return
		}
		parsed.OriginKind = OriginRegistry
		parsed.VersionConstraint = value
	case map[string]any:
		if !readPoetryDeclaration(&parsed, value) {
			return
		}
		if optional, _ := value["optional"].(bool); optional {
			scope = ScopeOptional
		}
	default:
		return
	}
	parsed.Name = name
	parsed.Relationship = RelationshipDirect
	parsed.Scope = scope
	*dependency = parsed
}

func poetryDeclarationScope(sourceGroup string, document map[string]any) DependencyScope {
	if sourceGroup == poetryMainGroup {
		return ScopeRuntime
	}
	group, named := strings.CutPrefix(sourceGroup, poetryGroupPrefix)
	if named {
		group = strings.TrimSuffix(group, ".dependencies")
		if optional, _ := pyprojectValue(document, "tool", "poetry", "group", group, "optional").(bool); optional {
			return ScopeOptional
		}
		switch group {
		case "main":
			return ScopeRuntime
		case "test", "tests":
			return ScopeTest
		case "build":
			return ScopeBuild
		}
	}
	return ScopeDevelopment
}

func readPoetryDeclaration(dependency *DependencyReference, fields map[string]any) bool {
	for _, origin := range []struct {
		field, attribute string
		kind             OriginKind
	}{
		{"git", "source_url", OriginGit},
		{"url", "source_url", OriginURL},
		{"path", "source_path", OriginPath},
		{"file", "source_path", OriginPath},
		{"source", "registry", OriginRegistry},
	} {
		value, exists := fields[origin.field]
		if !exists {
			continue
		}
		target, ok := value.(string)
		if dependency.OriginKind != "" || !ok || !validPoetrySource(origin.kind, target) {
			return false
		}
		dependency.OriginKind = origin.kind
		ensureDependencyAttribute(dependency, origin.attribute, target)
	}
	if dependency.OriginKind == "" {
		dependency.OriginKind = OriginRegistry
	}

	for _, ref := range []struct{ field, kind string }{
		{"rev", "revision"}, {"tag", "tag"}, {"branch", "branch"},
	} {
		value, exists := fields[ref.field]
		if !exists {
			continue
		}
		target, ok := value.(string)
		if dependency.OriginKind != OriginGit || dependency.Attributes["source_ref"] != "" || !ok || strings.TrimSpace(target) == "" {
			return false
		}
		ensureDependencyAttribute(dependency, "source_ref", target)
		ensureDependencyAttribute(dependency, "source_ref_kind", ref.kind)
	}

	if version, exists := fields["version"]; exists {
		constraint, ok := version.(string)
		if !ok || strings.TrimSpace(constraint) == "" {
			return false
		}
		if dependency.OriginKind == OriginRegistry {
			if _, valid := parsePoetryConstraint(constraint); !valid {
				return false
			}
			dependency.VersionConstraint = constraint
		}
	}
	if dependency.OriginKind == OriginRegistry && dependency.VersionConstraint == "" {
		return false
	}

	for _, attribute := range []struct{ field, key string }{
		{"markers", "marker"}, {"python", "python"}, {"platform", "platform"},
	} {
		if value, exists := fields[attribute.field]; exists {
			text, ok := value.(string)
			if !ok {
				return false
			}
			if text != "" {
				ensureDependencyAttribute(dependency, attribute.key, text)
			}
		}
	}
	return true
}

func validPoetrySource(kind OriginKind, target string) bool {
	if strings.TrimSpace(target) == "" || strings.ContainsAny(target, "\x00\r\n") {
		return false
	}
	switch kind {
	case OriginPath:
		return !strings.Contains(target, "://")
	case OriginRegistry:
		return true
	}
	if strings.ContainsAny(target, " \t") {
		return false
	}
	parsed, err := url.Parse(target)
	if err == nil && parsed.Scheme != "" {
		if parsed.Hostname() != "" {
			return true
		}
		if kind == OriginGit && (parsed.Scheme == "file" || parsed.Scheme == "git+file") && strings.HasPrefix(parsed.Path, "/") {
			return true
		}
	}
	if kind == OriginGit {
		host, path, ok := strings.Cut(target, ":")
		user, hostname, hasUser := strings.Cut(host, "@")
		return ok && hasUser && user != "" && hostname != "" && path != "" && !strings.ContainsAny(host, "/\\")
	}
	return false
}
