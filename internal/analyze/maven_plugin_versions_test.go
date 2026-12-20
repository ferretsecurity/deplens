package analyze

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

func mavenPluginVersionInputs(processor, item string) string {
	return `<build><plugins>
 <plugin><artifactId>maven-compiler-plugin</artifactId><configuration><annotationProcessorPaths><path>` + processor + `</path></annotationProcessorPaths></configuration></plugin>
 <plugin><artifactId>maven-dependency-plugin</artifactId><executions><execution><configuration><artifactItems><artifactItem>` + item + `</artifactItem></artifactItems></configuration></execution></executions></plugin>
 </plugins></build>`
}

func TestMavenPluginInputVersions(t *testing.T) {
	const ga = `<groupId>example</groupId><artifactId>tool</artifactId>`
	for _, tc := range []struct {
		name, managed, project, input, processor, item, processorOrigin, itemOrigin string
	}{
		{name: "management", managed: `<version>${revision}</version>`, processor: "[2]", item: "[2]", processorOrigin: "dependencyManagement", itemOrigin: "dependencyManagement"},
		{name: "project precedence", managed: `<version>1</version>`, project: `<version>3</version>`, processor: "[1]", item: "[3]", processorOrigin: "dependencyManagement", itemOrigin: "dependencies"},
		{name: "project only", project: `<version>3</version>`, item: "[3]", itemOrigin: "dependencies"},
		{name: "versionless project", managed: `<version>1</version>`, project: `<scope>test</scope>`, processor: "[1]", item: "[1]", processorOrigin: "dependencyManagement", itemOrigin: "dependencyManagement"},
		{name: "explicit input", managed: `<version>1</version>`, project: `<version>3</version>`, input: `<version>4</version>`, processor: "[4]", item: "[4]"},
		{name: "unresolved input", managed: `<version>1</version>`, project: `<version>3</version>`, input: `<version>${missing}</version>`, processor: "${missing}", item: "${missing}"},
		{name: "type mismatch", managed: `<type>pom</type><version>1</version>`, project: `<type>pom</type><version>3</version>`},
		{name: "classifier mismatch", managed: `<classifier>tests</classifier><version>1</version>`, project: `<classifier>tests</classifier><version>3</version>`},
		{name: "matching identity", managed: `<type>test-jar</type><classifier>tests</classifier><version>[1,3)</version>`, input: `<type>test-jar</type><classifier>tests</classifier>`, processor: "[1,3)", item: "[1,3)", processorOrigin: "dependencyManagement", itemOrigin: "dependencyManagement"},
		{name: "unresolved management", managed: `<version>${missing}</version>`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			model := `<properties><revision>2</revision></properties>`
			if tc.managed != "" {
				model += `<dependencyManagement><dependencies><dependency>` + ga + tc.managed + `</dependency></dependencies></dependencyManagement>`
			}
			if tc.project != "" {
				model += `<dependencies><dependency>` + ga + tc.project + `</dependency></dependencies>`
			}
			result, err := (mavenPOMParser{}).Analyze("pom.xml", []byte(`<project>`+model+mavenPluginVersionInputs(ga+tc.input, ga+tc.input)+`</project>`))
			if err != nil {
				t.Fatal(err)
			}
			found := 0
			for _, ref := range result.Dependencies {
				var version, origin string
				switch ref.SourceGroup {
				case "build.plugins.annotationProcessorPaths":
					version, origin = tc.processor, tc.processorOrigin
				case "build.plugins.artifactItems":
					version, origin = tc.item, tc.itemOrigin
				default:
					continue
				}
				found++
				if origin != "" {
					origin = "pom.xml#" + origin
				}
				raw := "example:tool"
				if strings.Contains(tc.input, "<version>") {
					raw += ":" + strings.TrimSuffix(strings.Split(tc.input, "<version>")[1], "</version>")
				}
				if ref.VersionConstraint != version || ref.Raw != raw || ref.Attributes["maven_managed_by"] != origin || ref.Scope != ScopeBuild {
					t.Errorf("input = %+v, want version %q, raw %q, origin %q", ref, version, raw, origin)
				}
			}
			if found != 2 {
				t.Fatalf("found %d inputs: %+v", found, result.Dependencies)
			}
		})
	}
}

func TestMavenPluginInputVersionProfiles(t *testing.T) {
	const ga = `<groupId>example</groupId><artifactId>tool</artifactId>`
	const management = `<dependencyManagement><dependencies><dependency>` + ga + `<version>${revision}</version></dependency></dependencies></dependencyManagement>`
	const project = `<dependencies><dependency>` + ga + `<version>${revision}</version></dependency></dependencies>`
	plugins := mavenPluginVersionInputs(ga, ga)
	pom := `<project><properties><revision>1</revision></properties>` + management + project + plugins + `<profiles>
 <profile><id>one</id><properties><revision>2</revision></properties>` + management + project + plugins + `</profile>
 <profile><id>two</id>` + plugins + `</profile></profiles></project>`
	result, err := (mavenPOMParser{}).Analyze("pom.xml", []byte(pom))
	if err != nil {
		t.Fatal(err)
	}
	found := 0
	for _, ref := range result.Dependencies {
		if !strings.HasSuffix(ref.SourceGroup, ".annotationProcessorPaths") && !strings.HasSuffix(ref.SourceGroup, ".artifactItems") {
			continue
		}
		found++
		version, prefix := "[1]", ""
		if ref.Attributes["profile"] == "one" {
			version, prefix = "[2]", "profiles.one."
		}
		section := "dependencyManagement"
		if strings.HasSuffix(ref.SourceGroup, ".artifactItems") {
			section = "dependencies"
		}
		if ref.VersionConstraint != version || ref.Attributes["maven_managed_by"] != "pom.xml#"+prefix+section {
			t.Errorf("input = %+v, want version %q, origin %q", ref, version, "pom.xml#"+prefix+section)
		}
		if strings.HasPrefix(ref.SourceGroup, "profiles.") && ref.Attributes["conditional"] != "true" {
			t.Errorf("missing conditional: %+v", ref)
		}
	}
	if found != 6 {
		t.Fatalf("found %d inputs", found)
	}
}

func TestMavenPluginInputVersionInheritance(t *testing.T) {
	const ga = `<groupId>example</groupId><artifactId>tool</artifactId>`
	for _, local := range []bool{false, true} {
		t.Run(fmt.Sprint(local), func(t *testing.T) {
			root := t.TempDir()
			mustWriteFile(t, filepath.Join(root, "pom.xml"), `<project><groupId>example</groupId><artifactId>base</artifactId><version>1</version><properties><revision>2</revision></properties><dependencyManagement><dependencies><dependency>`+ga+`<version>${revision}</version></dependency></dependencies></dependencyManagement><dependencies><dependency>`+ga+`<version>3</version></dependency></dependencies></project>`)
			override := ""
			if local {
				override = `<dependencies><dependency>` + ga + `</dependency></dependencies>`
			}
			mustWriteFile(t, filepath.Join(root, "child", "pom.xml"), `<project><parent><groupId>example</groupId><artifactId>base</artifactId><version>1</version></parent><artifactId>child</artifactId>`+override+mavenPluginVersionInputs(ga, ga)+`</project>`)
			result, err := Scan(root, nil, mustLoadDefaultRules(t))
			if err != nil {
				t.Fatal(err)
			}
			source := sourceForPath(t, result, "child/pom.xml")
			found := 0
			for _, ref := range source.Dependencies {
				version, origin := "[2]", "pom.xml#dependencyManagement"
				switch ref.SourceGroup {
				case "build.plugins.annotationProcessorPaths":
				case "build.plugins.artifactItems":
					if !local {
						version, origin = "[3]", "pom.xml#dependencies"
					}
				default:
					continue
				}
				found++
				if ref.VersionConstraint != version || ref.Attributes["maven_managed_by"] != origin {
					t.Errorf("input = %+v, want version %q origin %q", ref, version, origin)
				}
			}
			if found != 2 {
				t.Fatalf("found %d inputs", found)
			}
		})
	}
}
