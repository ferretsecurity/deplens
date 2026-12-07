package analyze

import (
	"path/filepath"
	"testing"
)

func TestScanMavenPOMProfileOnlyDependencies(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "java", "maven-pom-profiles"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}
	source := sourceForPath(t, result, "pom.xml")
	if source.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete}) || len(source.Dependencies) != 2 {
		t.Fatalf("source = %+v", source)
	}
	for _, dependency := range source.Dependencies {
		if dependency.PackageType != "maven" || dependency.SourceGroup != "profiles.benchmark.dependencies" || dependency.Relationship != RelationshipDirect || dependency.VERS != "vers:maven/1.37" {
			t.Fatalf("dependency = %+v", dependency)
		}
		if dependency.Attributes["profile"] != "benchmark" || dependency.Attributes["conditional"] != "true" || dependency.Attributes["maven_activation"] != "<activeByDefault>true</activeByDefault>" {
			t.Fatalf("profile attributes = %+v", dependency.Attributes)
		}
	}
	if source.Dependencies[0].Name != "org.openjdk.jmh:jmh-core" || source.Dependencies[1].Name != "org.openjdk.jmh:jmh-generator-annprocess" {
		t.Fatalf("dependencies = %+v", source.Dependencies)
	}
}

func TestScanMavenPOMProfileManagementOnly(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "java", "maven-pom-profile-management"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}
	source := sourceForPath(t, result, "pom.xml")
	if source.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete}) || len(source.Dependencies) != 1 {
		t.Fatalf("source = %+v", source)
	}
	dependency := source.Dependencies[0]
	assertDependency(t, dependency, "org.example:platform", "[2.0]", "profiles.production.dependencyManagement", RelationshipInconclusive, ScopeBuild)
	if dependency.PackageType != "maven" || dependency.Attributes["profile"] != "production" || dependency.Attributes["conditional"] != "true" || dependency.Attributes["type"] != "pom" {
		t.Fatalf("dependency = %+v", dependency)
	}
}

func TestScanMavenPublishedPOM(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "java", "maven-published-pom"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}
	source := sourceForPath(t, result, "one-1.0.pom")
	if source.Detector != "java" || source.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete}) || len(source.Dependencies) != 1 {
		t.Fatalf("source = %+v", source)
	}
	dependency := source.Dependencies[0]
	assertDependency(t, dependency, "commons-io:commons-io", "[2.19.0]", "dependencies", RelationshipDirect, ScopeRuntime)
	if dependency.PackageType != "maven" || dependency.VERS != "vers:maven/2.19.0" {
		t.Fatalf("dependency = %+v", dependency)
	}
}

func TestScanMavenPOMBuildPlugins(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "java", "maven-pom-build-plugins"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	source := sourceForPath(t, result, "pom.xml")
	if source.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete}) || len(source.Dependencies) != 5 {
		t.Fatalf("source = %+v", source)
	}
	const compiler = "org.apache.maven.plugins:maven-compiler-plugin"
	want := map[string]struct {
		name, version string
		relationship  Relationship
	}{
		"build.plugins.dependencies": {"org.example:compiler-helper", "[1]", RelationshipDirect},
		"build.plugins":              {compiler, "", RelationshipDirect},
		"build.pluginManagement":     {compiler, "[3.14.0]", RelationshipInconclusive},
		"build.extensions":           {"org.example:build-extension", "[2]", RelationshipDirect},
		"reporting.plugins":          {"org.apache.maven.plugins:maven-javadoc-plugin", "", RelationshipDirect},
	}
	for _, dep := range source.Dependencies {
		expected, ok := want[dep.SourceGroup]
		if dep.SourceGroup == "build.plugins.dependencies" {
			if dep.Attributes["maven_plugin"] != compiler || dep.VERS != "vers:maven/1" {
				t.Fatalf("plugin dependency = %+v", dep)
			}
		} else if len(dep.Attributes) != 0 {
			t.Fatalf("attributes = %+v", dep.Attributes)
		}
		if !ok || dep.PackageType != "maven" {
			t.Fatalf("unexpected dependency = %+v", dep)
		}
		assertDependency(t, dep, expected.name, expected.version, dep.SourceGroup, expected.relationship, ScopeBuild)
		if expected.version == "" && (dep.Raw != dep.Name || dep.VERS != "") {
			t.Fatalf("versionless plugin = %+v", dep)
		}
		delete(want, dep.SourceGroup)
	}
}
