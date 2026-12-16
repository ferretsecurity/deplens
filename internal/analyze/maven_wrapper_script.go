package analyze

import (
	"bytes"
	"path/filepath"
	"strings"
)

type mavenWrapperScriptParser struct{}

func newMavenWrapperScriptParser(struct{}) (sourceAnalyzer, error) {
	return mavenWrapperScriptParser{}, nil
}

func (mavenWrapperScriptParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	if !bytes.Contains(content, []byte("maven-wrapper.properties")) {
		return sourceAnalyzerResult{}, nil
	}
	prefix := "# "
	if filepath.Base(path) == "mvnw.cmd" {
		prefix = "@REM "
	}
	// Apache uses the same "batch script" label in the shell and Windows launchers.
	prefix += "Apache Maven Wrapper startup batch script, version "
	var dep DependencyReference
	for range 40 {
		if len(content) == 0 {
			break
		}
		line, rest, _ := bytes.Cut(content, []byte("\n"))
		content = rest
		raw := strings.TrimRight(string(line), " \t\r")
		version, found := strings.CutPrefix(raw, prefix)
		if !found {
			continue
		}
		if dep.Name != "" || !mavenWrapperVersion.MatchString(version) {
			return sourceAnalyzerResult{}, nil
		}
		dep = DependencyReference{Raw: raw, Name: "org.apache.maven.wrapper:maven-wrapper", Version: version, SourceGroup: "wrapper-script", Scope: ScopeBuild, Relationship: RelationshipDirect}
	}
	if dep.Name == "" {
		return sourceAnalyzerResult{}, nil
	}
	return semanticAnalyzerResult([]DependencyReference{dep}, nil), nil
}
