package analyze

import (
	"strings"
	"testing"
)

func TestMavenWrapperScriptBanner(t *testing.T) {
	const banner = "# Apache Maven Wrapper startup batch script, version "
	const props = "\nproperties=.mvn/wrapper/maven-wrapper.properties"
	parser := mavenWrapperScriptParser{}
	for _, body := range []string{
		banner + "3.3.4", banner + "$VERSION" + props, banner + "3.3.4 extra" + props,
		"echo " + banner + "3.3.4" + props, strings.Repeat("\n", 40) + banner + "3.3.4" + props,
		banner + "3.3.4\n" + banner + "3.3.3" + props, "distributionUrl=https://example.org/apache-maven-3.9.9-bin.zip" + props,
	} {
		got, err := parser.Analyze("mvnw", []byte(body))
		if err != nil || got.Recognized || len(got.Dependencies) != 0 {
			t.Fatal(body, got, err)
		}
	}
}
