package analyze

import (
	"path/filepath"
	"regexp"
	"strings"
)

type scalaSBTBuildMatcherConfig struct{}

type scalaSBTBuildParser struct{}

var scalaSBTDependencyDeclaration = regexp.MustCompile(`"([^"\r\n]+)"\s*(%%%|%%|%)\s*"([^"\r\n]+)"\s*%\s*"([^"\r\n]+)"(?:\s*%\s*"([^"\r\n]+)")?`)

var sbtScalaVersion = regexp.MustCompile(`(?m)^[ \t]*(?:ThisBuild[ \t]*/[ \t]*)?(scalaVersion)[ \t]*:=[ \t]*"(2\.[0-9]+\.[0-9]+(?:[-+][\w.-]+)?)"[ \t]*[,;]?[ \t]*\r?$`)
var sbtLibraryOverride = regexp.MustCompile(`\b(?:autoScalaLibrary|scalaOrganization|scalaHome|manageScalaInstance)\s*:=`)

func newScalaSBTBuildParser(scalaSBTBuildMatcherConfig) (sourceAnalyzer, error) {
	return scalaSBTBuildParser{}, nil
}

func (scalaSBTBuildParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	cleaned, code, err := jvmBuildLexicalContent(path, string(content), "sbt build")
	if err != nil {
		return sourceAnalyzerResult{}, err
	}

	dependencies := make([]DependencyReference, 0)
	seen := make(map[string]struct{})
	plugins := filepath.Base(path) == "plugins.sbt"
	for _, loc := range scalaSBTDependencyDeclaration.FindAllStringSubmatchIndex(cleaned, -1) {
		// The percent operator must be executable code, not text in a quoted example.
		if code[loc[4]] != '%' || strings.HasPrefix(strings.TrimLeft(cleaned[loc[1]:], " \t"), "+") {
			continue
		}
		group, artifact, version := cleaned[loc[2]:loc[3]], cleaned[loc[6]:loc[7]], cleaned[loc[8]:loc[9]]
		if strings.ContainsAny(group+artifact+version, "$\\{}") {
			continue
		}
		config := ""
		if loc[10] >= 0 {
			config = cleaned[loc[10]:loc[11]]
		}
		dependency := scalaSBTDependency(group, cleaned[loc[4]:loc[5]], artifact, version, config)
		if plugins {
			dependency.Scope = ScopeBuild
			start := strings.LastIndexByte(cleaned[:loc[0]], '\n') + 1
			prefix := strings.TrimSpace(cleaned[start:loc[0]])
			if strings.HasPrefix(prefix, "libraryDependencySchemes") {
				continue
			}
			if strings.HasPrefix(prefix, "addSbtPlugin") {
				dependency.SourceGroup = "addSbtPlugin"
			}
		}
		key := dependency.Raw + "\x00" + string(dependency.Scope)
		dependencies = appendUniqueDependency(dependencies, seen, key, dependency)
	}

	// Scala 2 builds normally include scala-library. A custom distribution or
	// library setting makes that inference unsafe without evaluating the build.
	if filepath.Base(path) == "build.sbt" && !sbtLibraryOverride.MatchString(code) {
		for _, loc := range sbtScalaVersion.FindAllStringSubmatchIndex(cleaned, -1) {
			if code[loc[2]:loc[3]] != "scalaVersion" {
				continue
			}
			v := cleaned[loc[4]:loc[5]]
			dep := DependencyReference{
				Name: "org.scala-lang:scala-library", Raw: strings.TrimRight(strings.TrimSpace(cleaned[loc[0]:loc[1]]), ",;"),
				VersionConstraint: normalizeMavenManifestConstraint(v), SourceGroup: "scalaVersion",
				Scope: ScopeRuntime, OriginKind: OriginRegistry, Relationship: RelationshipInconclusive,
			}
			dependencies = appendUniqueDependency(dependencies, seen, "scalaVersion:"+v, dep)
		}
	}
	sortDependencyReferences(dependencies)
	return semanticAnalyzerResult(dependencies, nil), nil
}

func scalaSBTDependency(group, crossVersion, artifact, version, configuration string) DependencyReference {
	scope := ScopeRuntime
	if strings.Contains(strings.ToLower(configuration), "test") {
		scope = ScopeTest
	}

	return DependencyReference{
		Raw:               group + crossVersion + artifact + "@" + version,
		Name:              group + ":" + artifact,
		VersionConstraint: normalizeMavenManifestConstraint(version),
		SourceGroup:       "libraryDependencies",
		OriginKind:        OriginRegistry,
		Relationship:      RelationshipDirect,
		Scope:             scope,
	}
}

type scalaSBTPropertiesConfig struct{}
type scalaSBTPropertiesParser struct{}

func newScalaSBTPropertiesParser(scalaSBTPropertiesConfig) (sourceAnalyzer, error) {
	return scalaSBTPropertiesParser{}, nil
}

var sbtVersionProperty = regexp.MustCompile(`^sbt\.version(?:[ \t]*[=:][ \t]*|[ \t]+)(.*)$`)
var sbtLiteralVersion = regexp.MustCompile(`^[0-9]+(?:\.[0-9]+)+(?:[-+][A-Za-z0-9._-]+)?$`)

func (scalaSBTPropertiesParser) Analyze(_ string, content []byte) (sourceAnalyzerResult, error) {
	v := javaProperty(content, sbtVersionProperty)
	if v == "" {
		return sourceAnalyzerResult{Recognized: true, Analysis: identifiedAnalysis()}, nil
	}
	if !sbtLiteralVersion.MatchString(v) {
		return semanticAnalyzerResult(nil, []string{"sbt.version is not a literal version"}), nil
	}
	dep := DependencyReference{PackageType: "generic", Name: "sbt", Version: v, Raw: "sbt.version=" + v, SourceGroup: "sbt.version", Scope: ScopeBuild, Relationship: RelationshipDirect}
	return semanticAnalyzerResult([]DependencyReference{dep}, nil), nil
}
