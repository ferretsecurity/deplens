package analyze

import "testing"

func TestMSBuildToolDeclarations(t *testing.T) {
	got, err := (dotnetProjectParser{}).Analyze("test.csproj", []byte(`<Project Sdk="Microsoft.NET.Sdk;Acme.Sdk/1.2.3">
 <Sdk Name="Other" Version="$(Version)"/>
 <Import Project="Sdk.targets" Sdk="Sample.Build" Version="1.2.0"/>
 <ItemGroup Condition="outer"><DotNetCliToolReference Include="Example.Cli" Version="3.0.1" Condition="inner"/></ItemGroup>
 <PropertyGroup><Sdk Name="Wrong" Version="1.2.3"/></PropertyGroup>
 <ItemGroup><DotNetCliToolReference Remove="Wrong" Version="1.2.3"/></ItemGroup>
 </Project>`))
	if err != nil || got.Analysis.Extraction != ExtractionPartial || len(got.Dependencies) != 3 {
		t.Fatal(got, err)
	}
	d := dependencyByName(t, got.Dependencies, "Example.Cli")
	if d.Attributes["condition"] != "outer && inner" || d.VersionConstraint != "3.0.1" || d.Version != "" {
		t.Fatal(d)
	}
}
