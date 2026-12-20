package analyze

import "testing"

func TestScanMSBuildTools(t *testing.T) {
	result, err := Scan("../../testdata/dotnet-build-tools", nil, mustLoadDefaultRules(t))
	if err != nil || len(result.Sources) != 2 {
		t.Fatal(result, err)
	}
	for _, tt := range []struct{ path, name, group, version, condition string }{
		{"demo.csproj", "Example.Sdk", "Project.Sdk", "1.2.3", ""},
		{"demo.csproj", "Example.Build", "Sdk", "2.0.0-beta.1", ""},
		{"demo.csproj", "Example.Cli", "DotNetCliToolReference", "3.1.0", "useTools"},
		{"shared.props", "Example.Import", "Import.Sdk", "2.0.1", "enabled && local"},
	} {
		s := sourceForPath(t, result, tt.path)
		d := dependencyByName(t, s.Dependencies, tt.name)
		if d.SourceGroup != tt.group || d.Attributes["condition"] != tt.condition || d.VersionConstraint != tt.version || d.OriginKind != OriginRegistry || d.PackageType != "nuget" || d.Scope != ScopeBuild || d.Relationship != RelationshipDirect {
			t.Fatal(d)
		}
	}
}
