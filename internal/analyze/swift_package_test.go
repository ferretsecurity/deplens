package analyze

import (
	"path/filepath"
	"testing"
)

func TestSwiftPackageFixturesExtractDependencies(t *testing.T) {
	tests := []struct {
		name     string
		fixture  string
		analysis SourceAnalysis
		want     []DependencyReference
	}{
		{
			name:     "named URL dependency",
			fixture:  "package-manifest-with-dependency",
			analysis: SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete},
			want: []DependencyReference{{
				PackageType:       "swift",
				Raw:               "SwiftTreeSitter@0.9.0",
				Name:              "SwiftTreeSitter",
				VersionConstraint: "0.9.0",
				SourceGroup:       "dependencies",
				OriginKind:        OriginGit,
				Relationship:      RelationshipDirect,
				Scope:             ScopeRuntime,
				Attributes:        map[string]string{"source_url": "https://github.com/tree-sitter/swift-tree-sitter"},
			}},
		},
		{
			name:     "explicit empty dependencies",
			fixture:  "package-manifest-empty-dependencies",
			analysis: SourceAnalysis{Presence: PresenceAbsent, Extraction: ExtractionComplete},
			want:     []DependencyReference{},
		},
		{
			name:     "binary target without dependencies",
			fixture:  "package-manifest-without-dependencies",
			analysis: SourceAnalysis{Presence: PresenceAbsent, Extraction: ExtractionComplete},
			want:     []DependencyReference{},
		},
	}

	ruleset := mustLoadDefaultRules(t)
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			result, err := Scan(filepath.Join("..", "..", "testdata", "swift", tc.fixture), nil, ruleset)
			if err != nil {
				t.Fatalf("Scan: %v", err)
			}
			source := sourceForPath(t, result, "Package.swift")
			if source.Detector != "swift-package" || source.Analysis != tc.analysis {
				t.Fatalf("source = %+v", source)
			}
			if !equalDependencies(source.Dependencies, tc.want) {
				t.Fatalf("dependencies = %#v, want %#v", source.Dependencies, tc.want)
			}
		})
	}
}

func TestSwiftPackageRangeConstraints(t *testing.T) {
	for _, constraint := range []string{`"1.0.0"..<"1.3.0"`, `"1.0.0" ... "2.0.0"`} {
		got, err := (swiftPackageParser{}).Analyze("Package.swift", []byte(`let p = Package(dependencies: [.package(url: "https://github.com/apple/swift-argument-parser.git", `+constraint+`)])`))
		if err != nil || len(got.Dependencies) != 1 || got.Analysis.Extraction != ExtractionComplete {
			t.Fatalf("%s: %+v %v", constraint, got, err)
		}
		if dep := got.Dependencies[0]; dep.Name != "swift-argument-parser" || dep.VersionConstraint != constraint {
			t.Fatalf("%s: %+v", constraint, dep)
		}
	}
	got, err := (swiftPackageParser{}).Analyze("Package.swift", []byte(`.package(path: "../local")`))
	if err != nil || len(got.Dependencies) != 1 || got.Dependencies[0].VersionConstraint != "" {
		t.Fatalf("local: %+v %v", got, err)
	}
}

func TestSwiftPackageDynamicRangeIsPartial(t *testing.T) {
	for _, constraint := range []string{`minimum..<maximum`, `"1.0.0"..<maximum`, `"1.0.0"..<"\(major).0.0"`} {
		got, err := (swiftPackageParser{}).Analyze("Package.swift", []byte(`.package(url: "https://example.org/repo.git", `+constraint+`)`))
		if err != nil || len(got.Dependencies) != 1 || got.Analysis.Extraction != ExtractionPartial || got.Dependencies[0].VersionConstraint != "" || len(got.Diagnostics) == 0 {
			t.Fatalf("%s: %+v %v", constraint, got, err)
		}
	}
}

func TestSwiftPackageKeepsDifferentRanges(t *testing.T) {
	got, err := (swiftPackageParser{}).Analyze("Package.swift", []byte(`let p = Package(dependencies: [
 .package(url: "https://example.org/repo.git", "1.0.0"..<"2.0.0"),
 .package(url: "https://example.org/repo.git", "2.0.0"..<"3.0.0")])`))
	if err != nil || len(got.Dependencies) != 2 || got.Analysis.Extraction != ExtractionComplete {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestSwiftPackageVersionConstant(t *testing.T) {
	for _, tc := range []struct{ prefix, want string }{
		{`import PackageDescription
let release: Version = "1.2.3"`, "1.2.3"},
		{`let release: Version = "\(major).0.0"`, ""},
		{`// let release: Version = "1.0.0"`, ""},
		{`let message = """
let release: Version = "1.0.0"
"""`, ""},
	} {
		got, err := (swiftPackageParser{}).Analyze("Package.swift", []byte(tc.prefix+"\n"+`let p = Package(dependencies: [.package(url: "https://example.org/repo.git", from: release)])`))
		if err != nil || len(got.Dependencies) != 1 || got.Dependencies[0].VersionConstraint != tc.want || (got.Analysis.Extraction == ExtractionPartial) != (tc.want == "") {
			t.Errorf("%s: %+v %v", tc.prefix, got, err)
		}
	}
}
