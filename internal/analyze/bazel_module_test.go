package analyze

import "testing"

func TestBazelModuleDirectCalls(t *testing.T) {
	got, err := (bazelModuleParser{}).Analyze("MODULE.bazel", []byte(`
# bazel_dep(name = "comment")
doc = """bazel_dep(name = 'example')"""
module(name = "self")
single_version_override(module_name = "other", version = "2")
external.bazel_dep(name = "method")
wrapper(bazel_dep(name = "nested"))
bazel_dep(name = 'actual', repo_name = None)
`))
	if err != nil || len(got.Dependencies) != 1 || got.Dependencies[0].Name != "actual" || got.Dependencies[0].VersionConstraint != "" {
		t.Fatalf("unexpected result %+v, %v", got, err)
	}
}

func TestBazelModuleDynamicArguments(t *testing.T) {
	got, err := (bazelModuleParser{}).Analyze("MODULE.bazel", []byte(`
bazel_dep(name = "tool", version = VERSION)
bazel_dep(name = prefix + "module")
bazel_dep(name = "duplicate", name = "conflict")
bazel_dep(name = "invalid/name")
`))
	if err != nil || got.Analysis.Extraction != ExtractionPartial || len(got.Dependencies) != 1 || got.Dependencies[0].Name != "tool" || got.Dependencies[0].VersionConstraint != "" {
		t.Fatalf("unexpected dynamic result %+v, %v", got, err)
	}
	if _, err := (bazelModuleParser{}).Analyze("MODULE.bazel", []byte("bazel_dep(name = ")); err == nil {
		t.Fatal("expected parse error")
	}
}
