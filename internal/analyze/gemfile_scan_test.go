package analyze

import "testing"

func TestScanGemfileRubyRuntime(t *testing.T) {
	result, err := Scan("../../testdata/ruby/gemfile-runtime", nil, mustLoadDefaultRules(t))
	if err != nil || len(result.Sources) != 1 {
		t.Fatal(result, err)
	}
	s := sourceForPath(t, result, "Gemfile")
	if s.Detector != "ruby-gemfile" || len(s.Dependencies) != 2 {
		t.Fatal(s)
	}
	d := dependencyByName(t, s.Dependencies, "ruby")
	if d.Scope != ScopeBuild || d.Relationship != RelationshipDirect || d.SourceGroup != "ruby" || d.PackageType != "generic" || d.VersionConstraint != ">= 3.2.0" || d.OriginKind != "" {
		t.Fatal(d)
	}
	gem := dependencyByName(t, s.Dependencies, "rack")
	if gem.PackageType != "gem" || gem.VersionConstraint != "~> 3.0" || gem.OriginKind != OriginRegistry {
		t.Fatal(gem)
	}
}
