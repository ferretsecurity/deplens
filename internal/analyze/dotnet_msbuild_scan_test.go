package analyze

import (
	"path/filepath"
	"testing"
)

func TestScanSharedMSBuildPackages(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "dotnet-msbuild"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"Shared.props", "Shared.targets"} {
		s := sourceForPath(t, result, path)
		if s.Detector != "dotnet-msbuild-packages" || s.Analysis.Extraction != ExtractionComplete {
			t.Fatalf("unexpected source %+v", s)
		}
		want := map[string]string{"Example.Library": "1.2.3"}
		if path == "Shared.targets" {
			want = map[string]string{"Example.Library": "1.2.4", "Example.Tools": "4.0"}
		}
		if len(s.Dependencies) != len(want) {
			t.Fatalf("unexpected dependencies %+v", s.Dependencies)
		}
		for _, d := range s.Dependencies {
			rel := RelationshipInconclusive
			if d.Name == "Example.Tools" {
				rel = RelationshipDirect
			}
			if d.PackageType != "nuget" || d.VersionConstraint != want[d.Name] || d.Relationship != rel {
				t.Fatalf("unexpected reference %+v", d)
			}
		}
	}
}

func TestScanIgnoresUnrelatedMSBuildFiles(t *testing.T) {
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "plain.props"), "key=value")
	mustWriteFile(t, filepath.Join(root, "remove.targets"), `<Project><ItemGroup><PackageReference Remove="Old"/></ItemGroup></Project>`)
	mustWriteFile(t, filepath.Join(root, "comment.props"), `<Project><!-- <PackageVersion Include="Fake"/> --></Project>`)
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil || len(result.Sources) != 0 {
		t.Fatalf("unexpected sources %+v, %v", result.Sources, err)
	}
}

func TestSharedMSBuildDynamicNames(t *testing.T) {
	parser := dotnetCentralPackagesParser{requirePackageItems: true}
	result, err := parser.Analyze("Shared.props", []byte(`<Project><ItemGroup>
 <PackageReference Include="$(Computed)" />
 <PackageVersion Include="@(_List)" Version="1.0"/>
 <PackageReference Include="Literal.Package" Version="2.0"/>
 </ItemGroup></Project>`))
	if err != nil || result.Analysis.Extraction != ExtractionPartial || len(result.Diagnostics) != 2 || len(result.Dependencies) != 1 || result.Dependencies[0].Name != "Literal.Package" {
		t.Fatalf("unexpected result %+v, %v", result, err)
	}
}

func TestMSBuildPropertiesExpandInAssignmentOrder(t *testing.T) {
	for _, tc := range []struct {
		name, properties, want string
		extraction             ExtractionState
	}{
		{"captured value", `<BaseVersion>1.0.0</BaseVersion><PackageVersion>$(BaseVersion)</PackageVersion><BaseVersion>2.0.0</BaseVersion>`, "1.0.0", ExtractionComplete},
		{"last direct assignment", `<PackageVersion>1.0.0</PackageVersion><PackageVersion>2.0.0</PackageVersion>`, "2.0.0", ExtractionComplete},
		{"unresolved forward reference", `<PackageVersion>$(Future)</PackageVersion><Future>2.0.0</Future>`, "$(PackageVersion)", ExtractionPartial},
	} {
		t.Run(tc.name, func(t *testing.T) {
			content := `<Project><PropertyGroup>` + tc.properties + `</PropertyGroup><ItemGroup><PackageReference Include="Example.Package" Version="$(PackageVersion)" /></ItemGroup></Project>`
			result, err := (dotnetProjectParser{}).Analyze("app.csproj", []byte(content))
			if err != nil || len(result.Dependencies) != 1 {
				t.Fatalf("result = %+v, %v", result, err)
			}
			if result.Dependencies[0].VersionConstraint != tc.want || result.Analysis.Extraction != tc.extraction {
				t.Fatalf("result = %+v", result)
			}
		})
	}
}

func TestScanGlobalPackageReferences(t *testing.T) {
	root := t.TempDir()
	for _, path := range []string{"Directory.Packages.props", "Shared.props"} {
		mustWriteFile(t, filepath.Join(root, path), `<Project><ItemGroup><GlobalPackageReference Include="Nerdbank.GitVersioning" Version="3.5.109" /></ItemGroup></Project>`)
	}
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"Directory.Packages.props", "Shared.props"} {
		source := sourceForPath(t, result, path)
		if source.Analysis.Extraction != ExtractionComplete || len(source.Dependencies) != 1 {
			t.Fatalf("source = %+v", source)
		}
		d := source.Dependencies[0]
		if d.Name != "Nerdbank.GitVersioning" || d.VersionConstraint != "3.5.109" || d.SourceGroup != "GlobalPackageReference" || d.Scope != ScopeBuild || d.Relationship != RelationshipDirect {
			t.Fatalf("dependency = %+v", d)
		}
	}
}
