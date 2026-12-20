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

func TestBazelMavenExtensionBindings(t *testing.T) {
	const bind = "jvm = use_extension('@rules_jvm_external//:extensions.bzl', 'maven')\n"
	const call = "jvm.install(artifacts=['a:b:1'])\n"
	for _, src := range []string{call + bind, bind + "other.install(artifacts=['a:b:1'])", bind + "jvm = other\n" + call, bind + "jvm, x = pair\n" + call, "use_extension = custom\n" + bind + call, "jvm=use_extension('other','maven')\n" + call, "jvm=use_extension('@rules_jvm_external//:extensions.bzl','other')\n" + call, bind + "jvm.install(artifacts=['a:b:1']+more)"} {
		got, err := (bazelModuleParser{}).Analyze("MODULE.bazel", []byte(src))
		if err != nil || len(got.Dependencies) != 0 {
			t.Errorf("%s: %+v %v", src, got, err)
		}
	}
	got, err := (bazelModuleParser{}).Analyze("MODULE.bazel", []byte(bind+"jvm.install(artifacts=['a:b:1', computed])\njvm=other\n"+call))
	if err != nil || len(got.Dependencies) != 1 || got.Analysis.Extraction != ExtractionPartial || got.Dependencies[0].Scope != ScopeBuild {
		t.Fatal(got, err)
	}
}
