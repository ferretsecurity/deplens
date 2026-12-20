package analyze

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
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

func TestScanMavenPOMNamedEntities(t *testing.T) {
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "pom.xml"), `<project>
  <groupId>example</groupId><artifactId>base</artifactId><version>1</version>
  <description>Base &mdash; shared dependencies</description>
  <properties><library.version>2.0</library.version></properties>
</project>`)
	mustWriteFile(t, filepath.Join(root, "child", "pom.xml"), `<project>
  <parent><groupId>example</groupId><artifactId>base</artifactId><version>1</version></parent>
  <artifactId>child</artifactId>
  <dependencies><dependency>
    <groupId>example</groupId><artifactId>library</artifactId><version>${library.version}</version>
  </dependency></dependencies>
  <build><plugins><plugin>
    <artifactId>maven-war-plugin</artifactId>
    <configuration><message>A &ndash; B</message></configuration>
  </plugin></plugins></build>
</project>`)
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	source := sourceForPath(t, result, "child/pom.xml")
	if source.Analysis.Extraction != ExtractionComplete || len(source.Diagnostics) != 0 {
		t.Fatalf("analysis = %+v, diagnostics = %+v", source.Analysis, source.Diagnostics)
	}
	assertDependency(t, dependencyByName(t, source.Dependencies, "example:library"),
		"example:library", "[2.0]", "dependencies", RelationshipDirect, ScopeRuntime)
}

func TestScanMavenPOMInheritedProperties(t *testing.T) {
	root := filepath.Join("..", "..", "testdata", "java", "maven-pom-inheritance")
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	source := sourceForPath(t, result, "modules/child/pom.xml")
	if source.Analysis.Extraction != ExtractionComplete || len(source.Diagnostics) != 0 || len(source.Dependencies) != 11 {
		t.Fatalf("source = %+v", source)
	}
	parent := dependencyByName(t, source.Dependencies, "example:modules")
	if parent.SourceGroup != "parent" || parent.Relationship != RelationshipDirect || parent.Scope != ScopeBuild || parent.VersionConstraint != "[1]" {
		t.Fatalf("parent = %+v", parent)
	}
	dep := dependencyByName(t, source.Dependencies, "example:child_2.12")
	if dep.VersionConstraint != "[2.0]" || dep.VERS != "vers:maven/2.0" || dep.Raw != "${project.groupId}:${consumer}_${scala.version}:${lib.version}" {
		t.Fatalf("inherited reference = %+v", dep)
	}
	profile := dependencyByName(t, source.Dependencies, "example:profile")
	if profile.VersionConstraint != "[3.0]" || profile.Attributes["conditional"] != "true" {
		t.Fatalf("profile reference = %+v", profile)
	}
	for _, ref := range source.Dependencies {
		var version, origin string
		switch ref.Name {
		case "example:managed":
			version, origin = "2.0", "company/parent.pom"
			if ref.SourceGroup == "profiles.alternative.dependencies" {
				version = "3.0"
			}
		case "example:nearest":
			version, origin = "5", "modules/pom.xml"
		default:
			continue
		}
		if ref.Raw != ref.Name || ref.VersionConstraint != "["+version+"]" || ref.VERS != "vers:maven/"+version || ref.Attributes["maven_managed_by"] != origin+"#dependencyManagement" {
			t.Fatalf("inherited management = %+v", ref)
		}
	}
}

func TestScanMavenPOMInheritedEmptyProperty(t *testing.T) {
	const parent = `<parent><groupId>example</groupId><artifactId>base</artifactId><version>1.3.0-SNAPSHOT</version></parent>`
	const middle = `<project>` + parent + `<artifactId>middle</artifactId>
  <dependencies>
    <dependency>
      <groupId>example</groupId><artifactId>bundle${suffix}_${scala.version}</artifactId><version>${project.version}</version>
    </dependency>
  </dependencies>
</project>`
	const child = `<parent><groupId>example</groupId><artifactId>middle</artifactId><version>1.3.0-SNAPSHOT</version></parent>`
	rules := mustLoadDefaultRules(t)
	for _, tc := range []struct {
		name, parentSuffix, childSuffix, wantName string
		extraction                                ExtractionState
	}{
		{"inherited empty", "<suffix/>", "", "example:bundle_2.12", ExtractionComplete},
		{"child empty override", "<suffix>3</suffix>", "<suffix/>", "example:bundle_2.12", ExtractionComplete},
		{"missing in chain", "", "", "example:bundle${suffix}_${scala.version}", ExtractionPartial},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			mustWriteFile(t, filepath.Join(root, "pom.xml"), `<project><groupId>example</groupId><artifactId>base</artifactId><version>1.3.0-SNAPSHOT</version>
  <properties><scala.version>2.12</scala.version>`+tc.parentSuffix+`</properties></project>`)
			mustWriteFile(t, filepath.Join(root, "middle/pom.xml"), middle)
			mustWriteFile(t, filepath.Join(root, "middle/child/pom.xml"), "<project>"+child+"<artifactId>child</artifactId><properties>"+tc.childSuffix+"</properties></project>")
			result, err := Scan(root, nil, rules)
			if err != nil {
				t.Fatal(err)
			}
			source := sourceForPath(t, result, "middle/child/pom.xml")
			dep := dependencyByName(t, source.Dependencies, tc.wantName)
			assertDependency(t, dep, tc.wantName, "[1.3.0-SNAPSHOT]", "inherited.dependencies", RelationshipDirect, ScopeRuntime)
			if dep.Attributes["maven_declared_in"] != "middle/pom.xml" || source.Analysis.Extraction != tc.extraction {
				t.Fatalf("dependency = %+v, analysis = %+v, diagnostics = %+v", dep, source.Analysis, source.Diagnostics)
			}
		})
	}
}

func TestScanMavenInheritedDependencies(t *testing.T) {
	root := filepath.Join("..", "..", "testdata", "java", "maven-pom-inheritance")
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		path, release, sharedVersion, sharedOrigin, baseVersion, managedBy string
	}{
		{"modules/empty/pom.xml", "[1.0]", "[4]", "modules/pom.xml", "", ""},
		{"modules/child/pom.xml", "[2.0]", "[7]", "", "[8]", "modules/child/pom.xml#dependencyManagement"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			source := sourceForPath(t, result, tc.path)
			if source.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete}) {
				t.Fatalf("analysis = %+v, diagnostics = %+v", source.Analysis, source.Diagnostics)
			}
			const base = "company/parent.pom"
			type declaration struct {
				raw, version, origin, managedBy string
				scope                           DependencyScope
			}
			want := map[string]declaration{
				"example:base-only":    {"example:base-only", tc.baseVersion, base, tc.managedBy, ScopeTest},
				"example:shared:tests": {"example:shared:${release}", tc.release, base, "", ScopeRuntime},
				"example:shared:pom":   {"example:shared:1", "[1]", base, "", ScopeRuntime},
				"example:shared":       {"example:shared:" + strings.Trim(tc.sharedVersion, "[]"), tc.sharedVersion, tc.sharedOrigin, "", ScopeRuntime},
			}
			for _, ref := range source.Dependencies {
				if ref.SourceGroup != "inherited.dependencies" && !(ref.SourceGroup == "dependencies" && ref.Name == "example:shared") {
					continue
				}
				key := ref.Name
				if classifier := ref.Attributes["classifier"]; classifier != "" {
					key += ":" + classifier
				}
				if typ := ref.Attributes["type"]; typ != "" {
					key += ":" + typ
				}
				got := declaration{ref.Raw, ref.VersionConstraint, ref.Attributes["maven_declared_in"], ref.Attributes["maven_managed_by"], ref.Scope}
				if expected, ok := want[key]; !ok || got != expected || ref.Relationship != RelationshipDirect || (ref.SourceGroup == "inherited.dependencies") != (got.origin != "") {
					t.Fatalf("effective %s = %+v, want %+v", key, ref, expected)
				}
				delete(want, key)
			}
			if len(want) > 0 {
				t.Fatalf("missing dependencies = %+v", want)
			}
		})
	}
}

func TestScanMavenPOMParentLookup(t *testing.T) {
	const group = "<groupId>example</groupId>"
	const artifact = "<artifactId>base</artifactId>"
	const version = "<version>1</version>"
	const gav = group + artifact + version
	const properties = "<properties><suffix>2.12</suffix></properties>"
	const management = "<dependencyManagement><dependencies><dependency>" + group + "<artifactId>probe</artifactId><version>7</version></dependency></dependencies></dependencyManagement>"
	const declared = "<dependencies><dependency>" + group + "<artifactId>base-only</artifactId></dependency></dependencies>"
	const parent = "<project>" + gav + properties + management + declared + "</project>"
	rules := mustLoadDefaultRules(t)
	for _, tc := range []struct {
		name, relativePath, parentPath, content string
		resolved                                bool
	}{
		{"directory", "<relativePath>../base</relativePath>", "base/pom.xml", parent, true},
		{"disabled", "<relativePath/>", "pom.xml", parent, false},
		{"missing", "", "", "", false},
		{"wrong group", "", "pom.xml", "<project><groupId>other</groupId>" + artifact + version + properties + management + declared + "</project>", false},
		{"wrong artifact", "", "pom.xml", "<project>" + group + "<artifactId>other</artifactId>" + version + properties + management + declared + "</project>", false},
		{"wrong version", "", "pom.xml", "<project>" + group + artifact + "<version>2</version>" + properties + management + declared + "</project>", false},
		{"malformed", "", "pom.xml", parent[:len(parent)-1], false},
		{"outside", "<relativePath>../../external.xml</relativePath>", "../external.xml", parent, false},
		{"excluded", "<relativePath>../excluded/parent.xml</relativePath>", "excluded/parent.xml", parent, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := filepath.Join(t.TempDir(), "scan")
			if tc.parentPath != "" {
				mustWriteFile(t, filepath.Join(root, tc.parentPath), tc.content)
			}
			child := "<project><parent>" + gav + tc.relativePath + "</parent><artifactId>child</artifactId>" +
				"<dependencies><dependency>" + group + "<artifactId>lib_${suffix}</artifactId></dependency>" +
				"<dependency>" + group + "<artifactId>probe</artifactId></dependency></dependencies></project>"
			mustWriteFile(t, filepath.Join(root, "child", "pom.xml"), child)
			result, err := Scan(root, []string{"excluded"}, rules)
			if err != nil {
				t.Fatal(err)
			}
			source := sourceForPath(t, result, "child/pom.xml")
			probe := dependencyByName(t, source.Dependencies, "example:probe")
			wantConstraint := ""
			if tc.resolved {
				wantConstraint = "[7]"
			}
			if probe.VersionConstraint != wantConstraint {
				t.Fatalf("managed version = %q, want %q", probe.VersionConstraint, wantConstraint)
			}
			if tc.resolved {
				dependencyByName(t, source.Dependencies, "example:lib_2.12")
				dependencyByName(t, source.Dependencies, "example:base-only")
				if source.Analysis.Extraction != ExtractionComplete || len(source.Diagnostics) != 0 {
					t.Fatalf("source = %+v", source)
				}
			} else {
				dependencyByName(t, source.Dependencies, "example:lib_${suffix}")
				if source.Analysis.Extraction != ExtractionPartial || len(source.Diagnostics) == 0 || len(source.Dependencies) != 3 {
					t.Fatalf("source = %+v", source)
				}
			}
		})
	}
}

func TestScanMavenPOMParentSymlinkScope(t *testing.T) {
	rules := mustLoadDefaultRules(t)
	for _, target := range []string{"../outside.xml", "excluded/parent.xml"} {
		t.Run(target, func(t *testing.T) {
			root := filepath.Join(t.TempDir(), "scan")
			const gav = "<groupId>example</groupId><artifactId>base</artifactId><version>1</version>"
			mustWriteFile(t, filepath.Join(root, target), "<project>"+gav+"<properties><v>9</v></properties></project>")
			mustWriteFile(t, filepath.Join(root, "pom.xml"), "<project><parent>"+gav+"<relativePath>link.xml</relativePath></parent>"+
				"<dependencies><dependency><groupId>example</groupId><artifactId>lib</artifactId><version>${v}</version></dependency></dependencies></project>")
			if err := os.Symlink(target, filepath.Join(root, "link.xml")); err != nil {
				t.Skipf("symlink unavailable: %v", err)
			}
			result, err := Scan(root, []string{"excluded"}, rules)
			if err != nil {
				t.Fatal(err)
			}
			source := sourceForPath(t, result, "pom.xml")
			dep := dependencyByName(t, source.Dependencies, "example:lib")
			if dep.VersionConstraint != "${v}" || source.Analysis.Extraction != ExtractionPartial {
				t.Fatalf("followed symlink to %s: %+v", target, source)
			}
		})
	}
}

func TestScanMavenPOMParentCycle(t *testing.T) {
	root := t.TempDir()
	for _, link := range []struct{ child, parent string }{{"one", "two"}, {"two", "one"}} {
		pom := "<project><artifactId>" + link.child + "</artifactId><parent><groupId>example</groupId><artifactId>" + link.parent +
			"</artifactId><version>1</version><relativePath>../" + link.parent + "</relativePath></parent>" +
			"<dependencies><dependency><groupId>example</groupId><artifactId>" + link.child + "-lib</artifactId><version>1</version></dependency></dependencies></project>"
		mustWriteFile(t, filepath.Join(root, link.child, "pom.xml"), pom)
	}
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"one/pom.xml", "two/pom.xml"} {
		source := sourceForPath(t, result, path)
		dep := dependencyByName(t, source.Dependencies, "example:"+filepath.Dir(path)+"-lib")
		if len(source.Dependencies) != 2 || dep.VersionConstraint != "[1]" || source.Analysis.Extraction != ExtractionPartial || len(source.Diagnostics) != 1 {
			t.Fatalf("cyclic parent chain = %+v", source)
		}
	}
}

func TestScanMavenPOMParentDepth(t *testing.T) {
	root := t.TempDir()
	const leafDep = "<dependencies><dependency><groupId>example</groupId><artifactId>lib</artifactId><version>${release}</version></dependency></dependencies>"
	for depth := 0; depth <= maxMavenParentDepth+1; depth++ {
		pom := fmt.Sprintf("<project><groupId>example</groupId><artifactId>p%d</artifactId><version>1</version>", depth)
		if depth == 0 {
			pom += "<properties><release>9</release></properties>"
		} else {
			pom += fmt.Sprintf("<parent><groupId>example</groupId><artifactId>p%[1]d</artifactId><version>1</version><relativePath>../p%[1]d</relativePath></parent>", depth-1)
		}
		if depth >= maxMavenParentDepth {
			pom += leafDep
		}
		mustWriteFile(t, filepath.Join(root, fmt.Sprintf("p%d", depth), "pom.xml"), pom+"</project>")
	}
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	for depth, want := range map[int]string{maxMavenParentDepth: "[9]", maxMavenParentDepth + 1: "${release}"} {
		source := sourceForPath(t, result, fmt.Sprintf("p%d/pom.xml", depth))
		if dep := dependencyByName(t, source.Dependencies, "example:lib"); dep.VersionConstraint != want {
			t.Fatalf("depth %d: got %q, want %q", depth, dep.VersionConstraint, want)
		}
	}
}

func TestScanMavenManagedVersionWithSharedParentVersion(t *testing.T) {
	const ga = "<groupId>example</groupId><artifactId>base</artifactId>"
	const dep = "<groupId>example</groupId><artifactId>lib</artifactId>"
	rules := mustLoadDefaultRules(t)
	for _, tc := range []struct{ name, version, parent, child, requested, want string }{
		{"parent revision", "${revision}", "<revision>1</revision>", "", "${revision}", "[2]"},
		{"conflicting revision", "${revision}", "<revision>1</revision>", "<revision>3</revision>", "${revision}", ""},
		{"empty revision override", "${revision}", "<revision>1</revision>", "<revision/>", "${revision}", ""},
		{"unresolved revision", "${revision}", "", "", "${revision}", ""},
		{"from parent", "${release}", "<release>1</release>", "", "${release}", "[2]"},
		{"conflicting property", "${release}", "<release>1</release>", "<release>3</release>", "${release}", ""},
		{"chained property", "${release}", "<release>${base.version}</release><base.version>1</base.version>", "", "${release}", "[2]"},
		{"conflicting chained property", "${release}", "<release>${base.version}</release><base.version>1</base.version>", "<base.version>3</base.version>", "${release}", ""},
		{"unresolved property", "${release}", "", "", "${release}", ""},
		{"different expression", "${release}", "<release>1</release><other>1</other>", "", "${other}", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			mustWriteFile(t, filepath.Join(root, "pom.xml"), "<project>"+ga+"<version>"+tc.version+"</version><properties>"+tc.parent+"</properties>"+
				"<dependencyManagement><dependencies><dependency>"+dep+"<version>2</version></dependency></dependencies></dependencyManagement></project>")
			mustWriteFile(t, filepath.Join(root, "child/pom.xml"), "<project><parent>"+ga+"<version>"+tc.requested+"</version></parent><artifactId>child</artifactId><properties>"+tc.child+"</properties>"+
				"<dependencies><dependency>"+dep+"</dependency></dependencies></project>")
			result, err := Scan(root, nil, rules)
			if err != nil {
				t.Fatal(err)
			}
			source := sourceForPath(t, result, "child/pom.xml")
			ref := dependencyByName(t, source.Dependencies, "example:lib")
			if ref.VersionConstraint != tc.want {
				t.Fatalf("managed version = %q, want %q", ref.VersionConstraint, tc.want)
			}
			if tc.want != "" {
				if ref.Attributes["maven_managed_by"] != "pom.xml#dependencyManagement" || source.Analysis.Extraction != ExtractionComplete || len(source.Diagnostics) != 0 {
					t.Fatalf("resolved parent = %+v", source)
				}
			} else if source.Analysis.Extraction != ExtractionPartial || len(source.Diagnostics) == 0 {
				t.Fatalf("unavailable parent = %+v", source)
			}
		})
	}
}

func TestScanMavenMissingGrandparentKeepsParentDependencies(t *testing.T) {
	root := t.TempDir()
	const group = "<groupId>example</groupId>"
	const version = "<version>1</version>"
	const parent = "<parent>" + group + "<artifactId>base</artifactId>" + version + "</parent>"
	mustWriteFile(t, filepath.Join(root, "pom.xml"), "<project>"+parent+"<artifactId>middle</artifactId>"+
		"<dependencies><dependency>"+group+"<artifactId>lib</artifactId></dependency></dependencies></project>")
	mustWriteFile(t, filepath.Join(root, "child/pom.xml"), "<project><parent>"+group+"<artifactId>middle</artifactId>"+version+"</parent><artifactId>app</artifactId></project>")
	mustWriteFile(t, filepath.Join(root, "empty/pom.xml"), "<project>"+parent+"<artifactId>empty</artifactId></project>")
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	child := sourceForPath(t, result, "child/pom.xml")
	if child.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionPartial}) || len(child.Dependencies) != 2 || len(child.Diagnostics) == 0 {
		t.Fatalf("child = %+v", child)
	}
	if ref := child.Dependencies[0]; ref.Name != "example:lib" || ref.Attributes["maven_declared_in"] != "pom.xml" {
		t.Fatalf("inherited reference = %+v", ref)
	}
	empty := sourceForPath(t, result, "empty/pom.xml")
	dependencyByName(t, empty.Dependencies, "example:base")
	if empty.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionPartial}) || len(empty.Dependencies) != 1 || len(empty.Diagnostics) == 0 {
		t.Fatalf("unavailable parent = %+v", empty)
	}
}

func TestScanMavenCompilerExecutionProcessor(t *testing.T) {
	result, err := Scan("../../testdata/java/maven-inputs/processors", nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	dep := dependencyByName(t, sourceForPath(t, result, "pom.xml").Dependencies, "example:processor")
	if dep.SourceGroup != "build.plugins.annotationProcessorPaths" || dep.Relationship != RelationshipDirect || dep.Scope != ScopeBuild || dep.VersionConstraint != "[1.0]" || dep.Raw != "example:processor:${project.version}" {
		t.Fatal(dep)
	}
}

func TestScanMavenDependencyExecutionArtifact(t *testing.T) {
	result, err := Scan("../../testdata/java/maven-inputs/artifacts", nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"example:bundle:": "[1.0]", "example:bundle:sources": "[3]", "example:tool:": "[4]"}
	for _, dep := range sourceForPath(t, result, "pom.xml").Dependencies {
		if dep.SourceGroup != "build.plugins.artifactItems" {
			continue
		}
		key := dep.Name + ":" + dep.Attributes["classifier"]
		version, ok := want[key]
		if !ok || dep.VersionConstraint != version || dep.Relationship != RelationshipDirect || dep.Scope != ScopeBuild {
			t.Fatal(dep)
		}
		if key == "example:bundle:" {
			if dep.Raw != "example:bundle:${project.version}" || dep.Attributes["maven_managed_by"] != "" {
				t.Fatal(dep)
			}
		} else if dep.Attributes["maven_managed_by"] != "pom.xml#dependencies" {
			t.Fatal(dep)
		}
		delete(want, key)
	}
	if len(want) != 0 {
		t.Fatal(want)
	}
}

func TestScanNamedMavenPOM(t *testing.T) {
	result, err := Scan("../../testdata/java/maven-inputs/named", nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "release.bundle.pom.xml")
	if s.Detector != "java" || len(s.Dependencies) != 1 || s.Analysis.Extraction != ExtractionComplete {
		t.Fatal(s)
	}
	d := s.Dependencies[0]
	if d.Name != "example:codec" || d.PackageType != "maven" || d.VersionConstraint != "[2.3]" || d.VERS != "vers:maven/2.3" {
		t.Fatal(d)
	}
}

func TestScanNamedMavenPOMBoundaries(t *testing.T) {
	root := t.TempDir()
	for _, file := range []string{"notpom.xml", "example.pom.xml.bak", ".pom.xml", "example.pomx.xml", "pom.xml.disabled"} {
		mustWriteFile(t, filepath.Join(root, file), "<project><modelVersion>4.0.0</modelVersion></project>")
	}
	mustWriteFile(t, filepath.Join(root, "broken.pom.xml"), "<project>")
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Sources) != 1 {
		t.Fatal(result.Sources)
	}
	s := sourceForPath(t, result, "broken.pom.xml")
	if s.Analysis.Extraction != ExtractionFailed || len(s.Dependencies) != 0 || len(s.Diagnostics) == 0 {
		t.Fatal(s)
	}
}
