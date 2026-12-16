package analyze

import (
	"encoding/json"
	"regexp"
	"strings"
)

type devboxParser struct{}

func newDevboxParser(struct{}) (sourceAnalyzer, error) { return devboxParser{}, nil }

var devboxName = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_+.-]*$`)
var devboxFlake = regexp.MustCompile(`^(path:[a-zA-Z0-9_./+-]+|github:[a-zA-Z0-9_.-]+/[a-zA-Z0-9_.-]+(/[a-zA-Z0-9_./+-]+)?(\?dir=[a-zA-Z0-9_./+-]+)?)(#[a-zA-Z0-9_.+-]+)?$`)
var devboxVersion = regexp.MustCompile(`^[a-zA-Z0-9_~^<>=*][a-zA-Z0-9_.+~^<>=* -]*$`)

func (devboxParser) Analyze(_ string, content []byte) (sourceAnalyzerResult, error) {
	data, err := normalizeJSONC(content)
	var doc map[string]any
	if err != nil || json.Unmarshal(data, &doc) != nil {
		return sourceAnalyzerResult{}, nil
	}
	var deps []DependencyReference
	var warnings []string
	invalid := func() {
		if len(warnings) == 0 {
			warnings = append(warnings, "unresolved Devbox package")
		}
	}
	add := func(name, version string) {
		d := DependencyReference{Raw: name, Name: name, SourceGroup: "packages", OriginKind: OriginRegistry, PackageType: "generic", Scope: ScopeDevelopment, Relationship: RelationshipDirect}
		if devboxFlake.MatchString(name) && version == "" {
			source, _, _ := strings.Cut(name, "#")
			if path, ok := strings.CutPrefix(source, "path:"); ok {
				d.OriginKind = OriginPath
				d.Attributes = map[string]string{"source_path": path}
			} else {
				d.OriginKind = OriginGit
				d.Attributes = map[string]string{"source_url": source}
			}
		} else if !devboxName.MatchString(name) || version != "" && !devboxVersion.MatchString(version) {
			invalid()
			return
		} else if version != "" {
			d.Raw += "@" + version
			d.VersionConstraint = version
		}
		deps = append(deps, d)
	}
	switch packages := doc["packages"].(type) {
	case []any:
		for _, item := range packages {
			raw, ok := item.(string)
			name, version, hasVersion := strings.Cut(raw, "@")
			if !ok || hasVersion && version == "" {
				invalid()
				continue
			}
			add(name, version)
		}
	case map[string]any:
		for name, item := range packages {
			if options, ok := item.(map[string]any); ok {
				var present bool
				item, present = options["version"]
				if !present {
					item = ""
				}
			}
			version, ok := item.(string)
			if !ok {
				invalid()
				continue
			}
			add(name, version)
		}
	default:
		return sourceAnalyzerResult{}, nil
	}
	sortDependencyReferences(deps)
	return semanticAnalyzerResult(deps, warnings), nil
}
