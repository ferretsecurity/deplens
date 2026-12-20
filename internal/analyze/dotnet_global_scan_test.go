package analyze

import "testing"

func TestScanDotnetGlobal(t *testing.T) {
	result, err := Scan("../../testdata/dotnet-global", nil, mustLoadDefaultRules(t))
	if err != nil || len(result.Sources) != 1 {
		t.Fatal(result, err)
	}
	s := sourceForPath(t, result, "global.json")
	if s.Detector != "dotnet-global-json" || len(s.Dependencies) != 2 || s.Analysis.Extraction != ExtractionComplete {
		t.Fatal(s)
	}
	sdk := dependencyByName(t, s.Dependencies, "dotnet-sdk")
	if sdk.Raw != "dotnet-sdk@9.0.100" || sdk.VersionConstraint != "9.0.100" || sdk.Version != "" || sdk.PackageType != "generic" || sdk.Scope != ScopeBuild || sdk.SourceGroup != "sdk.version" || sdk.Relationship != RelationshipDirect {
		t.Fatal(sdk)
	}
	pkg := dependencyByName(t, s.Dependencies, "Microsoft.Build.Traversal")
	if pkg.VersionConstraint != "4.1.0" || pkg.PackageType != "nuget" || pkg.OriginKind != OriginRegistry || pkg.SourceGroup != "msbuild-sdks" || pkg.Relationship != RelationshipInconclusive {
		t.Fatal(pkg)
	}
}
