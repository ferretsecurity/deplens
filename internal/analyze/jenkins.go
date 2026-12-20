package analyze

import (
	"net/url"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v4"
)

type jenkinsParser struct{}

func newJenkinsParser(struct{}) (sourceAnalyzer, error) { return jenkinsParser{}, nil }

var jenkinsPluginID = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9._-]*$`)
var jenkinsVersion = regexp.MustCompile(`^(?:latest|experimental|[0-9][a-zA-Z0-9._+-]*)$`)

type jenkinsPlugin struct {
	ID     string `yaml:"artifactId"`
	Source struct {
		Version any    `yaml:"version"`
		URL     string `yaml:"url"`
	} `yaml:"source"`
}

func (jenkinsParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	var manifest struct {
		Plugins []jenkinsPlugin `yaml:"plugins"`
	}
	if strings.HasSuffix(path, ".txt") {
		// Many unrelated projects also use plugins.txt. Require a consistent list.
		for line := range strings.SplitSeq(string(content), "\n") {
			text, _, _ := strings.Cut(line, "#")
			text = strings.TrimSpace(text)
			if text == "" {
				continue
			}
			id, selector, ok := strings.Cut(text, ":")
			if !ok {
				return sourceAnalyzerResult{}, nil
			}
			plugin := jenkinsPlugin{ID: id}
			if location, found := strings.CutPrefix(selector, "::"); found && location != "" {
				plugin.Source.URL = location
			} else if jenkinsVersion.MatchString(selector) {
				plugin.Source.Version = selector
			} else {
				return sourceAnalyzerResult{}, nil
			}
			manifest.Plugins = append(manifest.Plugins, plugin)
		}
	} else if err := yaml.Unmarshal(content, &manifest); err != nil {
		return sourceAnalyzerResult{}, nil
	}
	if len(manifest.Plugins) == 0 {
		return sourceAnalyzerResult{}, nil
	}
	var deps []DependencyReference
	var notes []string
	for _, p := range manifest.Plugins {
		if !jenkinsPluginID.MatchString(p.ID) {
			return sourceAnalyzerResult{}, nil
		}
		d := DependencyReference{Raw: p.ID, Name: p.ID, SourceGroup: "plugins", Scope: ScopeBuild, Relationship: RelationshipDirect, OriginKind: OriginRegistry}
		if location := p.Source.URL; location != "" {
			u, err := url.Parse(location)
			if err != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") || p.Source.Version != nil {
				return sourceAnalyzerResult{}, nil
			}
			d.OriginKind = OriginURL
			if u.User != nil {
				notes = append(notes, "Omitted Jenkins plugin URL with embedded credentials")
			} else {
				d.Raw += ":::" + location
				d.Attributes = map[string]string{"source_url": location}
			}
		} else if p.Source.Version != nil {
			if v, ok := p.Source.Version.(string); ok && jenkinsVersion.MatchString(v) {
				d.Raw += ":" + v
				d.VersionConstraint = v
			} else if len(notes) == 0 {
				notes = append(notes, "Some Jenkins plugin versions are not literal string selectors")
			}
		}
		deps = append(deps, d)
	}
	return semanticAnalyzerResult(deps, notes), nil
}
