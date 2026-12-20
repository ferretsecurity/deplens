package analyze

import "testing"

func TestScanBazelExtensions(t *testing.T) {
	result, err := Scan("../../testdata/bazel/extensions", nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	fragment := sourceForPath(t, result, "deps.MODULE.bazel")
	if len(fragment.Dependencies) != 2 || fragment.Analysis.Extraction != ExtractionComplete {
		t.Fatal(fragment)
	}
	module := dependencyByName(t, fragment.Dependencies, "rules_rust")
	if module.SourceGroup != "bazel_dep" || module.VersionConstraint != "0.55.0" {
		t.Fatal(module)
	}
	crate := dependencyByName(t, fragment.Dependencies, "serde")
	if crate.SourceGroup != "crate.spec" || crate.VersionConstraint != "=1.0.200" || crate.Version != "" || crate.Raw != "serde@=1.0.200" || crate.PackageType != "cargo" || crate.Scope != ScopeDevelopment {
		t.Fatal(crate)
	}
	root := sourceForPath(t, result, "MODULE.bazel")
	if len(root.Dependencies) != 2 || root.Analysis.Extraction != ExtractionComplete {
		t.Fatal(root)
	}
	runner := dependencyByName(t, root.Dependencies, "example.org/team/runner")
	if runner.Version != "1.2" || runner.SourceGroup != "oci.pull" || runner.Attributes["digest"] != "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef" || runner.PackageType != "docker" {
		t.Fatal(runner)
	}
	builder := dependencyByName(t, root.Dependencies, "localhost:5000/tools/builder")
	if builder.SourceGroup != "img.pull" || builder.Version != "3" || builder.Scope != ScopeBuild || builder.Relationship != RelationshipDirect || builder.OriginKind != OriginRegistry {
		t.Fatal(builder)
	}
}
