package analyze

import "testing"

func TestScanBabashka(t *testing.T) {
	result, err := Scan("../../testdata/clojure/babashka", nil, mustLoadDefaultRules(t))
	if err != nil || len(result.Sources) != 1 {
		t.Fatal(result, err)
	}
	s := sourceForPath(t, result, "bb.edn")
	if s.Detector != "clojure-deps-edn" || len(s.Dependencies) != 2 {
		t.Fatal(s)
	}
	core := dependencyByName(t, s.Dependencies, "example/core")
	if core.Scope != ScopeRuntime || core.VersionConstraint != "[1.2.3]" {
		t.Fatal(core)
	}
	task := dependencyByName(t, s.Dependencies, "example/check")
	if task.Scope != ScopeBuild || task.SourceGroup != "tasks.check.extra-deps" || task.Attributes["source_ref"] != "abc1234" {
		t.Fatal(task)
	}
}
