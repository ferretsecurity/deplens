package analyze

import "testing"

func TestBazelMavenLiteralArtifacts(t *testing.T) {
	const load = "load('@rules_jvm_external//:defs.bzl', 'maven_install')\n"
	const call = "maven_install(artifacts=['a:b:1'])"
	for _, src := range []string{call, load + "other." + call, load + "maven_install=custom\n" + call, load + "maven_install(artifacts=['a:b:1']+more)", load + "maven_install(artifacts=['a:b:1'], **args)", load + "maven_install(artifacts=['a:b:1'], artifacts=[])", load + "# " + call, load + "maven_install(repositories=['a:b:1'])"} {
		result, err := (bazelWorkspaceParser{}).Analyze("WORKSPACE", []byte(src))
		if err != nil || len(result.Dependencies) != 0 {
			t.Errorf("%s: %+v %v", src, result, err)
		}
	}
	result, err := (bazelWorkspaceParser{}).Analyze("WORKSPACE", []byte(load+"maven_install(artifacts=['a:b:1', 'a:b:', 'a:b:$version', 'a:b:1.+', dynamic, 'a:b:2'+suffix])"))
	if err != nil || len(result.Dependencies) != 1 || result.Analysis.Extraction != ExtractionPartial || result.Dependencies[0].Raw != "a:b:1" {
		t.Fatal(result, err)
	}
}
