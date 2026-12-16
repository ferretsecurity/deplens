package analyze

import (
	"net/url"
	"regexp"
	"strings"
)

type mavenWrapperConfig struct{}
type mavenWrapperParser struct{}

func newMavenWrapperParser(mavenWrapperConfig) (sourceAnalyzer, error) {
	return mavenWrapperParser{}, nil
}

var mavenWrapperProperty = regexp.MustCompile(`^wrapperUrl(?:[ \t]*[=:][ \t]*|[ \t]+)(.*)$`)
var mavenWrapperVersionProperty = regexp.MustCompile(`^wrapperVersion(?:[ \t]*[=:][ \t]*|[ \t]+)(.*)$`)
var mavenWrapperVersion = regexp.MustCompile(`^[0-9]+(?:\.[0-9]+)+(?:-[a-zA-Z0-9]+(?:[.-][a-zA-Z0-9]+)*)?$`)

func (mavenWrapperParser) Analyze(_ string, content []byte) (sourceAnalyzerResult, error) {
	var deps []DependencyReference
	var notes []string
	for _, prop := range []struct {
		key     string
		pattern *regexp.Regexp
	}{{"distributionUrl", wrapperDistributionProperty}, {"wrapperUrl", mavenWrapperProperty}} {
		raw := strings.ReplaceAll(javaProperty(content, prop.pattern), `\:`, ":")
		if prop.key == "wrapperUrl" && raw == "" {
			version := javaProperty(content, mavenWrapperVersionProperty)
			if mavenWrapperVersion.MatchString(version) {
				deps = append(deps, DependencyReference{
					Name: "org.apache.maven.wrapper:maven-wrapper", Raw: version, Version: version,
					SourceGroup: "wrapperVersion", Scope: ScopeBuild, Relationship: RelationshipDirect,
				})
			}
		}
		if raw == "" {
			continue
		}
		name, version := mavenWrapperCoordinate(prop.key, raw)
		if name == "" {
			notes = append(notes, prop.key+" does not identify a supported Maven artifact URL")
			continue
		}
		deps = append(deps, DependencyReference{Raw: raw, Name: name, Version: version, SourceGroup: prop.key, Scope: ScopeBuild, Relationship: RelationshipDirect, OriginKind: OriginURL, Attributes: map[string]string{"source_url": raw}})
	}
	if len(deps) == 0 && len(notes) == 0 {
		return sourceAnalyzerResult{Recognized: true, Analysis: identifiedAnalysis()}, nil
	}
	return semanticAnalyzerResult(deps, notes), nil
}

func mavenWrapperCoordinate(key, raw string) (string, string) {
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.Hostname() == "" || (u.Scheme != "https" && u.Scheme != "http") || strings.ContainsAny(raw, "$?#\\") {
		return "", ""
	}
	parts := strings.Split(u.Path, "/")
	if key == "distributionUrl" && strings.EqualFold(u.Hostname(), "archive.apache.org") && len(parts) == 7 {
		version := parts[4]
		major, _, _ := strings.Cut(version, ".")
		if mavenWrapperVersion.MatchString(version) && u.EscapedPath() == "/dist/maven/maven-"+major+"/"+version+"/binaries/apache-maven-"+version+"-bin.zip" {
			return "org.apache.maven:apache-maven", version
		}
	}
	if len(parts) < 3 {
		return "", ""
	}
	version := parts[len(parts)-2]
	if !mavenWrapperVersion.MatchString(version) {
		return "", ""
	}
	for _, artifact := range []struct{ key, group, name, suffix string }{
		{"distributionUrl", "org.apache.maven", "apache-maven", "-bin.zip"},
		{"wrapperUrl", "org.apache.maven.wrapper", "maven-wrapper", ".jar"},
		{"wrapperUrl", "io.takari", "maven-wrapper", ".jar"},
	} {
		if key != artifact.key {
			continue
		}
		suffix := "/" + strings.ReplaceAll(artifact.group, ".", "/") + "/" + artifact.name + "/" + version + "/" + artifact.name + "-" + version + artifact.suffix
		if strings.HasSuffix(u.Path, suffix) {
			return artifact.group + ":" + artifact.name, version
		}
	}
	return "", ""
}
