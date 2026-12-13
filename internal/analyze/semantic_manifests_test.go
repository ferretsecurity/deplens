package analyze

import (
	"maps"
	"path/filepath"
	"testing"
)

func TestMavenPOMSemanticFixture(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "java", "maven-pom-semantic"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}
	dependencies := dependenciesForSource(t, result, "pom.xml")
	if len(dependencies) != 3 {
		t.Fatalf("dependencies = %+v, want three", dependencies)
	}
	assertDependency(t, dependencies[0], "org.junit.jupiter:junit-jupiter", "[5.11.0]", "dependencies", RelationshipDirect, ScopeTest)
	assertDependency(t, dependencies[1], "org.slf4j:slf4j-api", "[2.0,3.0)", "dependencies", RelationshipDirect, ScopeRuntime)
	if dependencies[1].Raw != "org.slf4j:slf4j-api:${slf4j.range}" || dependencies[1].VERS != "vers:maven/>=2.0|<3.0" {
		t.Fatalf("property-backed Maven dependency = %+v", dependencies[1])
	}
	assertDependency(t, dependencies[2], "org.springframework.boot:spring-boot-dependencies", "[3.3.2]", "dependencyManagement", RelationshipInconclusive, ScopeBuild)
	if dependencies[2].Attributes["maven_scope"] != "import" || dependencies[2].Attributes["type"] != "pom" {
		t.Fatalf("managed Maven attributes = %+v", dependencies[2])
	}
}

func TestMavenPOMUnresolvedPropertyIsPartial(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "java", "maven-pom-unresolved"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}
	source := sourceForPath(t, result, "pom.xml")
	if source.Analysis.Extraction != ExtractionPartial || len(source.Dependencies) != 1 ||
		source.Dependencies[0].VersionConstraint != "${revision}" {
		t.Fatalf("source = %+v", source)
	}
	if len(source.Diagnostics) != 1 || source.Diagnostics[0].Code != incompleteExtractionCode {
		t.Fatalf("diagnostics = %+v", source.Diagnostics)
	}
}

func TestCargoManifestSemanticFixture(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "rust", "cargo-manifest-semantic"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}
	dependencies := dependenciesForSource(t, result, "Cargo.toml")
	if len(dependencies) != 5 {
		t.Fatalf("dependencies = %+v, want five", dependencies)
	}
	renamed := dependencyByName(t, dependencies, "serde_json")
	if renamed.Attributes["declared_name"] != "json" || renamed.OriginKind != OriginRegistry ||
		renamed.Relationship != RelationshipDirect || renamed.Scope != ScopeOptional ||
		renamed.VERS != "vers:cargo/>=1.0.0|<2.0.0" {
		t.Fatalf("renamed Cargo dependency = %+v", renamed)
	}
	target := dependencyByName(t, dependencies, "cc")
	if target.SourceGroup != "target.cfg(unix).build-dependencies" || target.Scope != ScopeBuild ||
		target.Attributes["target"] != "cfg(unix)" {
		t.Fatalf("target Cargo dependency = %+v", target)
	}
	workspace := dependencyByName(t, dependencies, "anyhow")
	if workspace.SourceGroup != "workspace.dependencies" || workspace.Relationship != RelationshipInconclusive {
		t.Fatalf("workspace Cargo dependency = %+v", workspace)
	}
}

func TestCargoManifestNormalizesGitPathAndWorkspaceOrigins(t *testing.T) {
	parser, err := newCargoManifestParser(cargoManifestMatcherConfig{})
	if err != nil {
		t.Fatalf("newCargoManifestParser: %v", err)
	}
	result, err := parser.Analyze("Cargo.toml", []byte(`
[dependencies]
git-client = { package = "client", git = "https://example.test/client.git", tag = "v2" }
local-client = { path = "../client" }
shared = { workspace = true }
`))
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	gitDependency := dependencyByName(t, result.Dependencies, "client")
	if gitDependency.OriginKind != OriginGit || gitDependency.Attributes["declared_name"] != "git-client" ||
		gitDependency.Attributes["source_url"] != "https://example.test/client.git" ||
		gitDependency.Attributes["source_ref"] != "v2" {
		t.Fatalf("Git dependency = %+v", gitDependency)
	}
	pathDependency := dependencyByName(t, result.Dependencies, "local-client")
	if pathDependency.OriginKind != OriginPath || pathDependency.Attributes["path"] != "../client" {
		t.Fatalf("path dependency = %+v", pathDependency)
	}
	workspaceDependency := dependencyByName(t, result.Dependencies, "shared")
	if workspaceDependency.OriginKind != OriginWorkspace || workspaceDependency.Relationship != RelationshipDirect {
		t.Fatalf("workspace dependency = %+v", workspaceDependency)
	}
}

func TestComposerManifestSemanticFixtureExcludesPlatformPackages(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "php", "composer-json-semantic"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}
	dependencies := dependenciesForSource(t, result, "composer.json")
	if len(dependencies) != 2 {
		t.Fatalf("dependencies = %+v, want two", dependencies)
	}
	assertDependency(t, dependencies[0], "monolog/monolog", "^3.0", "require", RelationshipDirect, ScopeRuntime)
	assertDependency(t, dependencies[1], "phpunit/phpunit", "^11.0", "require-dev", RelationshipDirect, ScopeDevelopment)
}

func TestDotnetSemanticFixtures(t *testing.T) {
	ruleset := mustLoadDefaultRules(t)

	project, err := Scan(filepath.Join("..", "..", "testdata", "dotnet", "project-semantic"), nil, ruleset)
	if err != nil {
		t.Fatalf("Scan project: %v", err)
	}
	if len(project.Sources) != 3 {
		t.Fatalf("project sources = %+v, want csproj, fsproj, and vbproj", project.Sources)
	}
	csproj := sourceForPath(t, project, "app.csproj")
	if csproj.Detector != "dotnet-csproj" || len(csproj.Dependencies) != 2 {
		t.Fatalf("csproj = %+v", csproj)
	}
	if dependencyByName(t, csproj.Dependencies, "coverlet.collector").Scope != ScopeBuild {
		t.Fatalf("coverlet scope = %+v", csproj.Dependencies)
	}
	if sourceForPath(t, project, "app.fsproj").Detector != "dotnet-fsproj" ||
		sourceForPath(t, project, "app.vbproj").Detector != "dotnet-vbproj" {
		t.Fatalf("project detector coverage = %+v", project.Sources)
	}

	msbuildShapes, err := Scan(filepath.Join("..", "..", "testdata", "dotnet", "project-msbuild-shapes"), nil, ruleset)
	if err != nil {
		t.Fatalf("Scan MSBuild shapes: %v", err)
	}
	shapeDependencies := dependenciesForSource(t, msbuildShapes, "app.csproj")
	shapeDependency := dependencyByName(t, shapeDependencies, "Contoso.Client")
	if shapeDependency.VersionConstraint != "[2.3.4]" || shapeDependency.Attributes["condition"] != "'$(OS)' == 'Unix'" {
		t.Fatalf("MSBuild shape dependency = %+v", shapeDependency)
	}
	buildTasks := dependencyByName(t, shapeDependencies, "Contoso.BuildTasks")
	assertDependency(t, buildTasks, "Contoso.BuildTasks", "3.0.0", "PackageReference", RelationshipDirect, ScopeRuntime)
	if buildTasks.Attributes["condition"] != "'$(EnableBuildTasks)' == 'true' && '$(Configuration)' == 'Debug' && '$(OS)' == 'Unix'" {
		t.Fatalf("MSBuild target dependency = %+v", buildTasks)
	}

	central, err := Scan(filepath.Join("..", "..", "testdata", "dotnet", "central-packages-semantic"), nil, ruleset)
	if err != nil {
		t.Fatalf("Scan central packages: %v", err)
	}
	centralDependency := dependenciesForSource(t, central, "Directory.Packages.props")[0]
	if centralDependency.VersionConstraint != "[8.0.0,9.0.0)" || centralDependency.Relationship != RelationshipInconclusive ||
		centralDependency.Raw != "Microsoft.Extensions.Logging@$(LoggingVersion)" {
		t.Fatalf("central dependency = %+v", centralDependency)
	}

	legacy, err := Scan(filepath.Join("..", "..", "testdata", "dotnet", "packages-config-semantic"), nil, ruleset)
	if err != nil {
		t.Fatalf("Scan packages.config: %v", err)
	}
	legacyDependencies := dependenciesForSource(t, legacy, "packages.config")
	if len(legacyDependencies) != 2 || dependencyByName(t, legacyDependencies, "Newtonsoft.Json").Version != "13.0.3" ||
		dependencyByName(t, legacyDependencies, "xunit.runner.visualstudio").Scope != ScopeDevelopment {
		t.Fatalf("legacy dependencies = %+v", legacyDependencies)
	}
}

func TestDotnetDirectoryDependencies(t *testing.T) {
	root := filepath.Join("..", "..", "testdata", "dotnet", "props-dependencies")
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}

	build := sourceForPath(t, result, "Directory.Build.props")
	if build.Detector != "dotnet-directory-build" || build.Analysis.Extraction != ExtractionComplete || len(build.Dependencies) != 1 {
		t.Fatalf("build props = %+v", build)
	}
	analyzer := build.Dependencies[0]
	assertDependency(t, analyzer, "Contoso.Analyzer", "[2.0.0,3.0.0)", "PackageReference", RelationshipDirect, ScopeBuild)
	if analyzer.PackageType != "nuget" || analyzer.Version != "" || analyzer.Raw != "Contoso.Analyzer@$(AnalyzerVersion)" ||
		analyzer.Attributes["condition"] != "'$(EnableAnalyzers)' == 'true' && '$(Configuration)' == 'Debug'" {
		t.Fatalf("analyzer dependency = %+v", analyzer)
	}

	packages := sourceForPath(t, result, "Directory.Packages.props")
	if packages.Detector != "dotnet-directory-packages-props" || packages.Analysis.Extraction != ExtractionComplete || len(packages.Dependencies) != 4 {
		t.Fatalf("packages props = %+v", packages)
	}
	assertDependency(t, packages.Dependencies[0], "Contoso.Shared", "", "PackageReference", RelationshipDirect, ScopeRuntime)
	assertDependency(t, packages.Dependencies[1], "Contoso.Testing", "3.1.0", "PackageReference", RelationshipDirect, ScopeRuntime)
	assertDependency(t, packages.Dependencies[2], "Contoso.Shared", "[1.0.0,2.0.0)", "PackageVersion", RelationshipInconclusive, ScopeRuntime)
	tool := packages.Dependencies[3]
	assertDependency(t, tool, "Contoso.Tool", "4.0.0", "PackageVersion", RelationshipInconclusive, ScopeRuntime)
	if tool.Attributes["condition"] != "'$(UseTools)' == 'true'" {
		t.Fatalf("target package version = %+v", tool)
	}
	for _, dependency := range packages.Dependencies {
		if dependency.PackageType != "nuget" || dependency.Version != "" {
			t.Fatalf("package dependency = %+v", dependency)
		}
	}

	targets := sourceForPath(t, result, "Directory.Build.targets")
	if targets.Detector != "dotnet-directory-build" || targets.Analysis.Extraction != ExtractionComplete || len(targets.Dependencies) != 3 {
		t.Fatalf("build targets = %+v", targets)
	}
	duringBuild := targets.Dependencies[0]
	assertDependency(t, duringBuild, "Contoso.DuringBuild", "9.9.9", "PackageReference", RelationshipDirect, ScopeRuntime)
	if duringBuild.Attributes["condition"] != "'$(EnableRuntimeDependencies)' == 'true'" {
		t.Fatalf("target package reference = %+v", duringBuild)
	}
	target := targets.Dependencies[1]
	assertDependency(t, target, "Contoso.Target", "1.0.0", "PackageReference", RelationshipDirect, ScopeRuntime)
	if target.PackageType != "nuget" || target.Version != "" {
		t.Fatalf("target dependency = %+v", target)
	}
	update := targets.Dependencies[2]
	assertDependency(t, update, "Contoso.Update", "2.0.0", "PackageReference", RelationshipInconclusive, ScopeRuntime)
	if update.Attributes["item_operation"] != "Update" || update.Attributes["condition"] != "'$(Configuration)' == 'Debug'" {
		t.Fatalf("target update = %+v", update)
	}
}

func TestDotnetDirectoryTargetsWithoutDependencies(t *testing.T) {
	root := filepath.Join("..", "..", "testdata", "dotnet", "directory-build-targets")
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}
	targets := sourceForPath(t, result, "Directory.Build.targets")
	if targets.Detector != "dotnet-directory-build" || targets.Analysis != (SourceAnalysis{Presence: PresenceAbsent, Extraction: ExtractionComplete}) || len(targets.Dependencies) != 0 {
		t.Fatalf("build targets = %+v", targets)
	}
}

func TestDotnetUnresolvedPropertyIsPartial(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "dotnet", "project-unresolved"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}
	source := sourceForPath(t, result, "app.csproj")
	if source.Analysis.Extraction != ExtractionPartial || source.Dependencies[0].VersionConstraint != "$(ClientVersion)" ||
		len(source.Diagnostics) != 1 {
		t.Fatalf("source = %+v", source)
	}
}

func TestDotnetProjectSupportsChildVersionsUpdatesAndConditions(t *testing.T) {
	parser, err := newDotnetProjectParser(dotnetProjectMatcherConfig{})
	if err != nil {
		t.Fatalf("newDotnetProjectParser: %v", err)
	}
	result, err := parser.Analyze("app.csproj", []byte(`
<Project>
  <PropertyGroup><ClientVersion>[2.0.0]</ClientVersion></PropertyGroup>
  <ItemGroup Condition="'$(TargetFramework)' == 'net8.0'">
    <PackageReference Include="Contoso.Client">
      <Version>$(ClientVersion)</Version>
    </PackageReference>
    <PackageReference Update="Build.Tasks" Version="[1.0.0]" />
  </ItemGroup>
</Project>`))
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	client := dependencyByName(t, result.Dependencies, "Contoso.Client")
	if client.VersionConstraint != "[2.0.0]" || client.Relationship != RelationshipDirect ||
		client.Attributes["condition"] != "'$(TargetFramework)' == 'net8.0'" {
		t.Fatalf("client dependency = %+v", client)
	}
	update := dependencyByName(t, result.Dependencies, "Build.Tasks")
	if update.Relationship != RelationshipInconclusive || update.Attributes["item_operation"] != "Update" {
		t.Fatalf("updated dependency = %+v", update)
	}
}

func TestDotnetProjectSupportsVersionOverrideAndNestedItemGroups(t *testing.T) {
	parser, err := newDotnetProjectParser(dotnetProjectMatcherConfig{})
	if err != nil {
		t.Fatalf("newDotnetProjectParser: %v", err)
	}
	result, err := parser.Analyze("app.csproj", []byte(`
<Project>
  <Choose>
    <When Condition="'$(OS)' == 'Unix'">
      <ItemGroup>
        <PackageReference Include="Contoso.Client" VersionOverride="[2.3.4]" />
        <PackageReference Include="Fabrikam.Tool"><VersionOverride>[1.0.0]</VersionOverride></PackageReference>
      </ItemGroup>
    </When>
  </Choose>
</Project>`))
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	client := dependencyByName(t, result.Dependencies, "Contoso.Client")
	if client.VersionConstraint != "[2.3.4]" || client.Attributes["condition"] != "'$(OS)' == 'Unix'" {
		t.Fatalf("client dependency = %+v", client)
	}
	if tool := dependencyByName(t, result.Dependencies, "Fabrikam.Tool"); tool.VersionConstraint != "[1.0.0]" {
		t.Fatalf("tool dependency = %+v", tool)
	}
}

func TestDotnetConditionedVersionDeclarations(t *testing.T) {
	result, err := (dotnetProjectParser{}).Analyze("app.csproj", []byte(`
<Project>
  <PropertyGroup><ClientVersion>[2.0.0]</ClientVersion></PropertyGroup>
  <ItemGroup Condition="'$(IsTestProject)' == 'true'">
    <PackageReference Include="Contoso.Client" Condition="'$(Configuration)' == 'Debug'" PrivateAssets="all">
      <Version Condition=" $(MSBuildProjectFullPath.Contains('templates')) ">$(ClientVersion)</Version>
    </PackageReference>
    <PackageReference Update="Contoso.Tool" Version="1.0.0">
      <VersionOverride Condition="'$(TargetFramework)' == 'net8.0'">2.0.0</VersionOverride>
      <VersionOverride Condition="'$(TargetFramework)' == 'net9.0'">2.0.0</VersionOverride>
      <VersionOverride Condition="'$(TargetFramework)' == 'net9.0'">2.0.0</VersionOverride>
      <VersionOverride Condition="'$(TargetFramework)' == 'net10.0'">3.0.0</VersionOverride>
    </PackageReference>
    <PackageReference Include="Contoso.Unconditioned" Version="1.0.0">
      <Version>2.0.0</Version>
      <VersionOverride>3.0.0</VersionOverride>
    </PackageReference>
  </ItemGroup>
</Project>`))
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	if len(result.Dependencies) != 6 || result.Analysis.Extraction != ExtractionComplete {
		t.Fatalf("result = %+v", result)
	}
	client := dependencyByName(t, result.Dependencies, "Contoso.Client")
	assertDependency(t, client, "Contoso.Client", "[2.0.0]", "PackageReference", RelationshipDirect, ScopeRuntime)
	if client.Raw != "Contoso.Client@$(ClientVersion)" || client.Version != "" || !maps.Equal(client.Attributes, map[string]string{
		"condition":         "'$(IsTestProject)' == 'true' && '$(Configuration)' == 'Debug'",
		"version_condition": "$(MSBuildProjectFullPath.Contains('templates'))",
		"private_assets":    "all",
	}) {
		t.Fatalf("client dependency = %+v", client)
	}
	wantToolVersions := map[string]string{
		"":                                  "1.0.0",
		"'$(TargetFramework)' == 'net8.0'":  "2.0.0",
		"'$(TargetFramework)' == 'net9.0'":  "2.0.0",
		"'$(TargetFramework)' == 'net10.0'": "3.0.0",
	}
	for _, tool := range result.Dependencies {
		if tool.Name != "Contoso.Tool" {
			continue
		}
		condition := tool.Attributes["version_condition"]
		version, ok := wantToolVersions[condition]
		if !ok || tool.Raw != "Contoso.Tool@"+version || tool.Version != "" ||
			tool.Attributes["condition"] != "'$(IsTestProject)' == 'true'" || tool.Attributes["item_operation"] != "Update" {
			t.Fatalf("tool dependency = %+v", tool)
		}
		assertDependency(t, tool, "Contoso.Tool", version, "PackageReference", RelationshipInconclusive, ScopeRuntime)
		delete(wantToolVersions, condition)
	}
	if len(wantToolVersions) != 0 {
		t.Fatalf("missing tool version declarations: %v", wantToolVersions)
	}
	unconditioned := dependencyByName(t, result.Dependencies, "Contoso.Unconditioned")
	if unconditioned.VersionConstraint != "1.0.0" || unconditioned.Attributes["version_condition"] != "" {
		t.Fatalf("unconditioned dependency = %+v", unconditioned)
	}
}

func TestDotnetCentralConditionedVersionDeclarations(t *testing.T) {
	result, err := (dotnetCentralPackagesParser{}).Analyze("Directory.Packages.props", []byte(`
<Project>
  <ItemGroup Condition="'$(UseCatalog)' == 'true'">
    <PackageVersion Include="Contoso.Shared">
      <Version Condition="'$(TargetFramework)' == 'net8.0'">[1.0.0,2.0.0)</Version>
      <Version Condition="'$(TargetFramework)' == 'net9.0'">$(UnresolvedVersion)</Version>
      <Version>0.9.0</Version>
    </PackageVersion>
  </ItemGroup>
  <ItemGroup>
    <PackageReference Include="Contoso.Client">
      <VersionOverride Condition="'$(UseOverride)' == 'true'">2.0.0</VersionOverride>
    </PackageReference>
  </ItemGroup>
</Project>`))
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	if len(result.Dependencies) != 4 || result.Analysis.Extraction != ExtractionPartial || len(result.Diagnostics) != 1 {
		t.Fatalf("result = %+v", result)
	}
	client := dependencyByName(t, result.Dependencies, "Contoso.Client")
	assertDependency(t, client, "Contoso.Client", "2.0.0", "PackageReference", RelationshipDirect, ScopeRuntime)
	if !maps.Equal(client.Attributes, map[string]string{"version_condition": "'$(UseOverride)' == 'true'"}) {
		t.Fatalf("client dependency = %+v", client)
	}
	wantCatalogConditions := map[string]string{
		"0.9.0": "", "[1.0.0,2.0.0)": "'$(TargetFramework)' == 'net8.0'",
		"$(UnresolvedVersion)": "'$(TargetFramework)' == 'net9.0'",
	}
	for _, catalog := range result.Dependencies {
		if catalog.SourceGroup != "PackageVersion" {
			continue
		}
		condition, ok := wantCatalogConditions[catalog.VersionConstraint]
		if !ok || catalog.Name != "Contoso.Shared" || catalog.Relationship != RelationshipInconclusive ||
			catalog.Version != "" || catalog.Attributes["condition"] != "'$(UseCatalog)' == 'true'" ||
			catalog.Attributes["version_condition"] != condition {
			t.Fatalf("catalog dependency = %+v", catalog)
		}
		delete(wantCatalogConditions, catalog.VersionConstraint)
	}
	if len(wantCatalogConditions) != 0 {
		t.Fatalf("missing catalog version declarations: %v", wantCatalogConditions)
	}
}

func assertDependency(t *testing.T, dependency DependencyReference, name, constraint, group string, relationship Relationship, scope DependencyScope) {
	t.Helper()
	if dependency.Name != name || dependency.VersionConstraint != constraint || dependency.SourceGroup != group ||
		dependency.Relationship != relationship || dependency.Scope != scope {
		t.Fatalf("dependency = %+v, want name=%q constraint=%q group=%q relationship=%q scope=%q",
			dependency, name, constraint, group, relationship, scope)
	}
}

func dependencyByName(t *testing.T, dependencies []DependencyReference, name string) DependencyReference {
	t.Helper()
	for _, dependency := range dependencies {
		if dependency.Name == name {
			return dependency
		}
	}
	t.Fatalf("dependency %q not found in %+v", name, dependencies)
	return DependencyReference{}
}

func sourceForPath(t *testing.T, result ScanResult, path string) DependencySourceResult {
	t.Helper()
	for _, source := range result.Sources {
		if source.Path == path {
			return source
		}
	}
	t.Fatalf("source %q not found in %+v", path, result.Sources)
	return DependencySourceResult{}
}
