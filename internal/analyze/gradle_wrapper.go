package analyze

import (
	"net/url"
	"path"
	"regexp"
	"strings"
)

type gradleWrapperConfig struct{}
type gradleWrapperParser struct{}

func newGradleWrapperParser(gradleWrapperConfig) (sourceAnalyzer, error) {
	return gradleWrapperParser{}, nil
}

var wrapperDistributionProperty = regexp.MustCompile(`^distributionUrl(?:[ \t]*[=:][ \t]*|[ \t]+)(.*)$`)
var gradleDistributionName = regexp.MustCompile(`^gradle-([0-9]+(?:\.[0-9]+)+(?:-[a-zA-Z0-9.]+(?:-[a-zA-Z0-9.]+)*)?)-(?:all|bin)\.zip$`)

func (gradleWrapperParser) Analyze(_ string, content []byte) (sourceAnalyzerResult, error) {
	raw := strings.ReplaceAll(javaProperty(content, wrapperDistributionProperty), `\:`, ":")
	if raw == "" {
		return sourceAnalyzerResult{Recognized: true, Analysis: identifiedAnalysis()}, nil
	}
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || strings.Contains(raw, "$") {
		return semanticAnalyzerResult(nil, []string{"distributionUrl is not a literal HTTP(S) distribution URL"}), nil
	}
	match := gradleDistributionName.FindStringSubmatch(path.Base(u.Path))
	if match == nil {
		return semanticAnalyzerResult(nil, []string{"distributionUrl does not identify a Gradle distribution version"}), nil
	}
	dep := DependencyReference{Raw: raw, Name: "gradle", Version: match[1], SourceGroup: "distributionUrl", Scope: ScopeBuild, Relationship: RelationshipDirect, OriginKind: OriginURL, Attributes: map[string]string{"source_url": raw}}
	return semanticAnalyzerResult([]DependencyReference{dep}, nil), nil
}

func javaProperty(content []byte, property *regexp.Regexp) string {
	var raw, pending string
	for _, line := range strings.Split(string(content), "\n") {
		line = strings.TrimSpace(line)
		if pending == "" && (strings.HasPrefix(line, "#") || strings.HasPrefix(line, "!")) {
			continue
		}
		line = pending + line
		pending = ""
		if strings.HasSuffix(line, `\`) && !strings.HasSuffix(line, `\\`) {
			pending = strings.TrimSuffix(line, `\`)
			continue
		}
		if match := property.FindStringSubmatch(line); match != nil {
			raw = match[1]
		}
	}
	return raw
}
