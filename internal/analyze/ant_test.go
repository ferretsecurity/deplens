package analyze

import "testing"

func TestAntMavenTaskScope(t *testing.T) {
	const dep = `<dependency groupId="org.example" artifactId="codec" version="1"/>`
	for _, body := range []string{dep, `<dependencies>` + dep + `</dependencies>`, `<other:dependencies>` + dep + `</other:dependencies>`, `<m:pom><plugin>` + dep + `</plugin></m:pom>`, `<m:dependencies><x:dependency groupId="g" artifactId="a"/></m:dependencies>`} {
		result, err := (antParser{}).Analyze("build.xml", []byte(`<project xmlns:other="urn:other" xmlns:x="urn:x" xmlns:m="antlib:org.apache.maven.artifact.ant">`+body+`</project>`))
		if err != nil || !result.Recognized || result.Analysis != identifiedAnalysis() || len(result.Dependencies) > 0 {
			t.Fatalf("%s: %+v %v", body, result, err)
		}
	}
}

func TestAntMavenUnresolvedProperties(t *testing.T) {
	const prop = `<property name="rev" value="1"/>`
	for _, body := range []string{"", prop + prop, `<target>` + prop + `</target>`, `<property name="rev" value="${dynamic}"/>`} {
		result, err := (antParser{}).Analyze("build.xml", []byte(`<project xmlns:m="antlib:org.apache.maven.artifact.ant">`+body+`<m:pom><dependency groupId="g" artifactId="a" version="${rev}"/><dependency groupId="g" artifactId="${name}"/></m:pom></project>`))
		if err != nil || len(result.Dependencies) != 1 || result.Analysis.Extraction != ExtractionPartial || result.Dependencies[0].VersionConstraint != "${rev}" {
			t.Fatalf("%s: %+v %v", body, result, err)
		}
	}
}
