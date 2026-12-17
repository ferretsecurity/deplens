package analyze

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestScanGradleCoordinatesWithMapKeyNames(t *testing.T) {
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "build.gradle.kts"), `dependencies {
    implementation("group:artifact:1.0") {
        because("metadata:must-not-be-a-dependency")
    }
    runtimeOnly(platform("name:bom:2.0"))
    testImplementation("org.example:tests:3.0")
}`)
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Sources) != 1 {
		t.Fatalf("expected one Gradle source, got %+v", result.Sources)
	}
	source := result.Sources[0]
	if source.Analysis.Extraction != ExtractionComplete || len(source.Diagnostics) != 0 {
		t.Fatalf("expected complete extraction without diagnostics, got %+v and %+v", source.Analysis, source.Diagnostics)
	}
	want := []string{"group:artifact:1.0", "name:bom:2.0", "org.example:tests:3.0"}
	if got := dependencyNames(source.Dependencies); !slices.Equal(got, want) {
		t.Fatalf("dependencies: got %v want %v", got, want)
	}
}

func TestScanGradleVersionlessAndRichVersions(t *testing.T) {
	tests := []struct {
		fixture      string
		path         string
		detector     DetectorID
		extraction   ExtractionState
		dependencies []string
	}{
		{
			fixture:      "gradle-versionless-groovy",
			path:         "build.gradle",
			detector:     "java-gradle",
			extraction:   ExtractionComplete,
			dependencies: []string{"org.junit:junit-bom:5.10.0", "org.junit.jupiter:junit-jupiter"},
		},
		{
			fixture:      "gradle-versionless-kotlin",
			path:         "build.gradle.kts",
			detector:     "java-gradle-kts",
			extraction:   ExtractionComplete,
			dependencies: []string{"org.junit:junit-bom:5.10.0", "org.junit.jupiter:junit-jupiter"},
		},
		{
			fixture:      "gradle-rich-versions-groovy",
			path:         "build.gradle",
			detector:     "java-gradle",
			extraction:   ExtractionPartial,
			dependencies: []string{"org.example:core", "org.example:dynamic"},
		},
		{
			fixture:      "gradle-rich-versions-kotlin",
			path:         "build.gradle.kts",
			detector:     "java-gradle-kts",
			extraction:   ExtractionPartial,
			dependencies: []string{"org.example:core", "org.example:dynamic"},
		},
	}
	ruleset := mustLoadDefaultRules(t)
	for _, test := range tests {
		t.Run(test.fixture, func(t *testing.T) {
			result, err := Scan(filepath.Join("..", "..", "testdata", "java", test.fixture), nil, ruleset)
			if err != nil {
				t.Fatalf("Scan: %v", err)
			}
			if len(result.Sources) != 1 {
				t.Fatalf("unexpected sources: %+v", result.Sources)
			}
			source := result.Sources[0]
			if source.Path != test.path || source.Detector != test.detector || source.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: test.extraction}) {
				t.Fatalf("unexpected source: %+v", source)
			}
			if got := dependencyNames(source.Dependencies); !slices.Equal(got, test.dependencies) {
				t.Fatalf("dependencies: got %v want %v", got, test.dependencies)
			}
			if test.extraction == ExtractionPartial && len(source.Diagnostics) == 0 {
				t.Fatal("expected a diagnostic for unsupported rich versions")
			}
			for _, dependency := range source.Dependencies {
				if dependency.Name == "org.junit:junit-bom" {
					continue
				}
				if dependency.Version != "" || dependency.VersionConstraint != "" || dependency.VERS != "" {
					t.Fatalf("expected unknown version: %+v", dependency)
				}
				if dependency.Name == "org.junit.jupiter:junit-jupiter" && (dependency.SourceGroup != "testImplementation" || dependency.Scope != ScopeTest) {
					t.Fatalf("unexpected configuration or scope: %+v", dependency)
				}
			}
		})
	}
}

func TestScanGradleConstraintsPreserveRelationships(t *testing.T) {
	type expectedReference struct {
		raw          string
		group        string
		relationship Relationship
		scope        DependencyScope
	}
	tests := []struct {
		fixture  string
		path     string
		detector DetectorID
		want     []expectedReference
	}{
		{
			fixture:  "gradle-constraints",
			path:     "build.gradle",
			detector: "java-gradle",
			want: []expectedReference{
				{"org.example:core:1.2", "constraints.implementation", RelationshipInconclusive, ScopeRuntime},
				{"org.example:runtime:2.0", "constraints.runtimeOnly", RelationshipInconclusive, ScopeRuntime},
				{"org.example:test-platform:3.0", "constraints.testImplementation", RelationshipInconclusive, ScopeTest},
			},
		},
		{
			fixture:  "gradle-constraints-kts",
			path:     "build.gradle.kts",
			detector: "java-gradle-kts",
			want: []expectedReference{
				{"org.example:core:1.2", "implementation", RelationshipDirect, ScopeRuntime},
				{"org.example:core:1.2", "constraints.implementation", RelationshipInconclusive, ScopeRuntime},
				{"org.example:platform:2.0", "constraints.api", RelationshipInconclusive, ScopeRuntime},
				{"org.example:compile:3.0", "constraints.compileOnly", RelationshipInconclusive, ScopeBuild},
				{"org.example:test-kit:4.0", "testImplementation", RelationshipDirect, ScopeTest},
			},
		},
	}
	ruleset := mustLoadDefaultRules(t)
	for _, tt := range tests {
		t.Run(tt.fixture, func(t *testing.T) {
			result, err := Scan(filepath.Join("..", "..", "testdata", "java", tt.fixture), nil, ruleset)
			if err != nil {
				t.Fatalf("Scan: %v", err)
			}
			if len(result.Sources) != 1 {
				t.Fatalf("expected one source, got %+v", result.Sources)
			}
			source := result.Sources[0]
			if source.Path != tt.path || source.Detector != tt.detector ||
				source.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete}) {
				t.Fatalf("unexpected source: %+v", source)
			}
			if len(source.Dependencies) != len(tt.want) {
				t.Fatalf("expected %d dependencies, got %+v", len(tt.want), source.Dependencies)
			}
			for _, want := range tt.want {
				if !slices.ContainsFunc(source.Dependencies, func(d DependencyReference) bool {
					return d.Raw == want.raw && d.SourceGroup == want.group && d.Relationship == want.relationship &&
						d.Scope == want.scope && d.PackageType == "maven" && d.VERS != ""
				}) {
					t.Errorf("missing reference %+v in %+v", want, source.Dependencies)
				}
			}
		})
	}
}

func TestScanGradleVersionCatalogDoesNotNormalizeRichVersions(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "java", "gradle-version-catalog-rich"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}
	if len(result.Sources) != 1 {
		t.Fatalf("expected one catalog, got %+v", result.Sources)
	}
	source := result.Sources[0]
	if source.Detector != "java-gradle-version-catalog" || source.Analysis.Extraction != ExtractionPartial {
		t.Fatalf("expected partial version catalog, got %+v", source)
	}
	if len(source.Dependencies) != 9 || len(source.Diagnostics) != 8 {
		t.Fatalf("expected all aliases and rich-version warnings, got %+v", source)
	}
	for _, dependency := range source.Dependencies {
		if dependency.PackageType != "maven" {
			t.Errorf("unexpected package type: %+v", dependency)
		}
		if dependency.Attributes["alias"] == "simple" {
			if dependency.VersionConstraint != "[1.5]" || dependency.VERS != "vers:maven/1.5" {
				t.Errorf("simple versions should still normalize: %+v", dependency)
			}
			continue
		}
		if dependency.Version != "" || dependency.VersionConstraint != "" || dependency.VERS != "" {
			t.Errorf("rich version acquired a shared version or VERS: %+v", dependency)
		}
	}
}

func TestScanGradleCatalogIncludesPluginsAndLibraries(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "java", "gradle-version-catalog"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Sources) != 1 {
		t.Fatalf("unexpected sources: %+v", result.Sources)
	}
	source := result.Sources[0]
	if source.Analysis.Extraction != ExtractionComplete || len(source.Dependencies) != 2 {
		t.Fatalf("unexpected catalog: %+v", source)
	}
	for _, dep := range source.Dependencies {
		switch dep.SourceGroup {
		case "libraries":
			if dep.PackageType != "maven" || dep.VERS != "vers:maven/6.1.0" {
				t.Errorf("unexpected library: %+v", dep)
			}
		case "plugins":
			if dep.PackageType != "generic" || dep.Scope != ScopeBuild || dep.Relationship != RelationshipInconclusive || dep.Name != "org.springframework.boot" || dep.VersionConstraint != "3.2.0" || dep.VERS != "" || dep.Version != "" || dep.OriginKind != "" {
				t.Errorf("unexpected plugin: %+v", dep)
			}
		default:
			t.Errorf("unexpected section: %+v", dep)
		}
	}
}

func TestScanGradleDefaultLibraryAliases(t *testing.T) {
	root := t.TempDir()
	for path, content := range map[string]string{
		"settings.gradle.kts": "",
		"gradle/libs.versions.toml": `[versions]
kit = "1.2"
[libraries]
test-kit_core = { module = "org:kit", version.ref = "kit" }
myBom = "org:bom:2.0"
managed = { module = "org:managed" }
same-alias = "org:first:1"
same_alias = "org:second:1"
broken = { module = "org:broken", version.ref = "absent" }
`,
		"app/build.gradle.kts": `dependencies {
    testImplementation(libs.test.kit.core)
    implementation(platform(libs.myBom))
    implementation(libs.managed)
}`,
		"lib/build.gradle": `dependencies {
    constraints { compileOnly libs.test.kit.core }
    api enforcedPlatform(libs.myBom)
    implementation libs.same.alias
    implementation libs.missing
    implementation libs.broken
    implementation libs.bundles.unknown
}`,
		"independent/settings.gradle":           "",
		"independent/gradle/libs.versions.toml": "[libraries]\nmanaged = 'nested:managed:3'\n",
		"independent/sub/build.gradle":          "dependencies { implementation libs.managed }",
		"other/settings.gradle.kts":             "",
		"other/build.gradle":                    "dependencies { implementation libs.managed }",
		"buildSrc/build.gradle.kts":             "dependencies { implementation(libs.managed) }",
	} {
		mustWriteFile(t, filepath.Join(root, path), content)
	}
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	type reference struct {
		name, group, constraint string
		scope                   DependencyScope
		relationship            Relationship
	}
	for _, test := range []struct {
		path        string
		refs        []reference
		diagnostics []string
	}{
		{"app/build.gradle.kts", []reference{
			{"org:kit", "testImplementation", "[1.2]", ScopeTest, RelationshipDirect},
			{"org:bom", "implementation", "[2.0]", ScopeRuntime, RelationshipDirect},
			{"org:managed", "implementation", "", ScopeRuntime, RelationshipDirect},
		}, nil},
		{"lib/build.gradle", []reference{
			{"org:kit", "constraints.compileOnly", "[1.2]", ScopeBuild, RelationshipInconclusive},
			{"org:bom", "api", "[2.0]", ScopeRuntime, RelationshipDirect},
		}, []string{"libs.same.alias is ambiguous", "libs.missing could not be resolved", "invalid version reference", "libs.bundles.unknown could not be resolved"}},
		{"independent/sub/build.gradle", []reference{{"nested:managed", "implementation", "[3]", ScopeRuntime, RelationshipDirect}}, nil},
		{"independent/gradle/libs.versions.toml", []reference{{"nested:managed", "libraries", "[3]", "", RelationshipInconclusive}}, nil},
		{"other/build.gradle", nil, []string{"libs.managed could not be resolved"}},
		{"buildSrc/build.gradle.kts", nil, []string{"libs.managed could not be resolved"}},
	} {
		t.Run(test.path, func(t *testing.T) {
			for _, source := range result.Sources {
				if source.Path != test.path {
					continue
				}
				if len(source.Dependencies) != len(test.refs) || len(source.Diagnostics) != len(test.diagnostics) {
					t.Fatalf("unexpected source: %+v", source)
				}
				for _, dep := range source.Dependencies {
					got := reference{dep.Name, dep.SourceGroup, dep.VersionConstraint, dep.Scope, dep.Relationship}
					if dep.PackageType != "maven" || !slices.Contains(test.refs, got) {
						t.Errorf("unexpected dependency: %+v", dep)
					}
				}
				for _, want := range test.diagnostics {
					if !slices.ContainsFunc(source.Diagnostics, func(d Diagnostic) bool { return strings.Contains(d.Message, want) }) {
						t.Errorf("missing %q in %+v", want, source.Diagnostics)
					}
				}
				return
			}
			t.Fatal("missing source")
		})
	}
}

func TestScanGradleIgnoresQuotedDeclarations(t *testing.T) {
	for _, test := range []struct {
		name, path, quote, phantom, real string
	}{
		{"groovy-single", "build.gradle", "'''", "implementation 'org:phantom:1'", "implementation 'org:real:2'"},
		{"groovy-double", "build.gradle", `"""`, "implementation 'org:phantom:1'", "implementation 'org:real:2'"},
		{"kotlin", "build.gradle.kts", `"""`, `implementation("org:phantom:1")`, `implementation("org:real:2")`},
	} {
		t.Run(test.name, func(t *testing.T) {
			for _, quotedOnly := range []bool{false, true} {
				root := t.TempDir()
				keyword := "def"
				if strings.HasSuffix(test.path, ".kts") {
					keyword = "val"
				}
				content := "dependencies {\n    " + keyword + " example = " + test.quote + "\n" + test.phantom + "\n" + test.quote + "\n"
				if !quotedOnly {
					content += test.real + "\n"
				}
				content += "}\n"
				mustWriteFile(t, filepath.Join(root, test.path), content)
				result, err := Scan(root, nil, mustLoadDefaultRules(t))
				if err != nil {
					t.Fatal(err)
				}
				if len(result.Sources) != 1 {
					t.Fatalf("sources: %+v", result.Sources)
				}
				source := result.Sources[0]
				want := []string{"org:real:2"}
				presence := PresencePresent
				if quotedOnly {
					want = nil
					presence = PresenceAbsent
				}
				if got := dependencyNames(source.Dependencies); !slices.Equal(got, want) {
					t.Fatalf("quotedOnly=%v dependencies: got %v want %v", quotedOnly, got, want)
				}
				if source.Analysis != (SourceAnalysis{Presence: presence, Extraction: ExtractionComplete}) || len(source.Diagnostics) != 0 {
					t.Fatalf("unexpected result: %+v", source)
				}
			}
		})
	}
}

func TestScanGradleQuotedBlocksAndMetadata(t *testing.T) {
	for _, path := range []string{"build.gradle", "build.gradle.kts"} {
		t.Run(path, func(t *testing.T) {
			root := t.TempDir()
			content := `
// Quotes in comments don't open strings: " '''
/* """ dependencies { implementation("org:comment:1") } */
val example = TRIPLE
dependencies {
    implementation("org:outside:1")
    constraints { api("org:fake-constraint:1") }
}
// An unmatched quote ' and comment opener /* stay inside this string.
TRIPLE
dependencies {
    implementation("org:real:2") {
        because(TRIPLE
}
version {
implementation("org:metadata:1")
TRIPLE)
    }
    constraints { api("org:constraint:3") }
}
`
			if path == "build.gradle" {
				content = strings.Replace(content, "val example", "def example", 1)
			}
			mustWriteFile(t, filepath.Join(root, path), strings.ReplaceAll(content, "TRIPLE", `"""`))
			result, err := Scan(root, nil, mustLoadDefaultRules(t))
			if err != nil {
				t.Fatal(err)
			}
			if len(result.Sources) != 1 {
				t.Fatalf("sources: %+v", result.Sources)
			}
			source := result.Sources[0]
			if got, want := dependencyNames(source.Dependencies), []string{"org:constraint:3", "org:real:2"}; !slices.Equal(got, want) {
				t.Fatalf("dependencies: got %v want %v", got, want)
			}
			if source.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete}) || len(source.Diagnostics) != 0 {
				t.Fatalf("unexpected result: %+v", source)
			}
			for _, dep := range source.Dependencies {
				if dep.Name == "org:constraint" && (dep.SourceGroup != "constraints.api" || dep.Relationship != RelationshipInconclusive) {
					t.Fatalf("constraint lost context: %+v", dep)
				}
			}
		})
	}
}

func TestScanSharedGradleScripts(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "java", "gradle-scripts"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ path, name, version string }{
		{"shared.gradle", "demo:client", "[2.1]"},
		{"server.gradle.kts", "demo:testing", "[3.0]"},
	} {
		s := sourceForPath(t, result, tc.path)
		if s.Detector != "java-gradle-script" || len(s.Dependencies) != 1 || s.Dependencies[0].Name != tc.name || s.Dependencies[0].VersionConstraint != tc.version {
			t.Fatalf("%+v", s)
		}
	}
}

func TestNamedGradleCatalogScan(t *testing.T) {
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "gradle", "build.versions.toml"), "[libraries]\napi = 'org.sample:client:2.1'\n")
	mustWriteFile(t, filepath.Join(root, "gradle", "other.versions.toml"), "[unrelated]\nname = 'ignored'\n")
	mustWriteFile(t, filepath.Join(root, "build.gradle"), "project.ext.dependencyStrings = [CLIENT: 'org.sample:client:2.1']\n")
	got, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil || len(got.Sources) != 2 {
		t.Fatalf("%+v %v", got, err)
	}
	for _, path := range []string{"gradle/build.versions.toml", "build.gradle"} {
		d := dependencyByName(t, sourceForPath(t, got, path).Dependencies, "org.sample:client")
		if d.VersionConstraint != "[2.1]" || d.Relationship != RelationshipInconclusive {
			t.Fatalf("%+v", d)
		}
	}
}

func TestScanGradlePluginRequests(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "java", "gradle-plugins"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	want := map[DetectorID][]string{
		"java-gradle-settings-kts": {"org.example.settings:2.0", "org.jetbrains.kotlin.plugin.spring:2.2.20"},
		"java-gradle-settings":     {"org.example.setup:1.0"},
		"java-gradle":              {"org.example.build:1.2.3", "org.example:library:1.0"},
	}
	for _, s := range result.Sources {
		got := dependencyNames(s.Dependencies)
		slices.Sort(got)
		if !slices.Equal(got, want[s.Detector]) || s.Analysis.Extraction != ExtractionComplete {
			t.Fatalf("%s: %v, %+v", s.Detector, got, s.Analysis)
		}
		delete(want, s.Detector)
	}
	if len(want) != 0 {
		t.Fatalf("missing sources %v", want)
	}
}

func TestScanGradleInterpolatedVersions(t *testing.T) {
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "build.gradle"), `dependencies {
 implementation "org.example:lib:$libVersion"
 api(platform("org.example:bom:${versions.bom}"))
 implementation "$group:wrong:$v"
 api("g:${artifact}:$v")
 println("g:wrong:$v")
 api("g:wrong:$v" + suffix)
 api("g:wrong:${lookup()}")
 api 'g:wrong:$v'
 }`)
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	source := result.Sources[0]
	if source.Analysis.Extraction != ExtractionPartial || len(source.Dependencies) != 2 {
		t.Fatalf("unexpected result %+v", source)
	}
	for _, d := range source.Dependencies {
		raw := map[string]string{"implementation": "org.example:lib:$libVersion", "api": "org.example:bom:${versions.bom}"}[d.SourceGroup]
		if raw == "" || d.Raw != raw || d.Name != raw[:strings.LastIndex(raw, ":")] || d.VersionConstraint != "" || d.Version != "" {
			t.Fatalf("unexpected dependency %+v", d)
		}
	}
}

func TestGradleCatalogDiscoveryOutsideGradleDirectory(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"buildSrc/deps.versions.toml": "[versions]\ncore = '1.2'\n[libraries]\nclient = { group='org.example', name='core', version.ref='core' }\n",
		"libs.versions.toml":          "[libraries]\napi = 'org.example:not-default:3'\n",
		"tools/plugins.versions.toml": "[plugins]\nlint = { id='org.example.lint', version='2' }\n",
		"build.gradle":                "dependencies { implementation(libs.api) }\n",
		"docs/libs.versions.toml":     "[unrelated]\nfoo = 'bar'\n",
		"tools/empty.versions.toml":   "[libraries]\n",
		"other.versions.toml":         "[libraries]\ncore = 'https://example.org/package'\n",
		"broken.versions.toml":        "invalid = [\n",
		"tools/versions.toml":         "[libraries]\napi = 'org.example:wrong:1'\n",
	}
	for path, content := range files {
		mustWriteFile(t, filepath.Join(root, path), content)
	}
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil || len(result.Sources) != 4 {
		t.Fatalf("%v: %+v", err, result)
	}
	client := dependencyByName(t, sourceForPath(t, result, "buildSrc/deps.versions.toml").Dependencies, "org.example:core")
	if client.Attributes["version_ref"] != "core" || client.VersionConstraint != "[1.2]" || client.Relationship != RelationshipInconclusive {
		t.Fatal(client)
	}
	plugin := dependencyByName(t, sourceForPath(t, result, "tools/plugins.versions.toml").Dependencies, "org.example.lint")
	if plugin.SourceGroup != "plugins" || plugin.VersionConstraint != "2" {
		t.Fatal(plugin)
	}
	dependencyByName(t, sourceForPath(t, result, "libs.versions.toml").Dependencies, "org.example:not-default")
	if build := sourceForPath(t, result, "build.gradle"); len(build.Dependencies) != 0 {
		t.Fatal(build)
	}
}

func TestScanGradleLocalScripts(t *testing.T) {
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "local.gradle"), "dependencies { implementation project(':core') }")
	mustWriteFile(t, filepath.Join(root, "mixed.gradle.kts"), `dependencies { api(project(":core")); implementation("org.example:tool:1") }`)
	mustWriteFile(t, filepath.Join(root, "metadata.gradle"), "implementation project(':core')")
	got, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil || len(got.Sources) != 2 {
		t.Fatalf("%+v %v", got, err)
	}
	local := sourceForPath(t, got, "local.gradle")
	if local.Detector != "java-gradle-script" || local.Analysis != presenceAnalysis(true) || len(local.Dependencies) != 0 {
		t.Fatalf("%+v", local)
	}
	mixed := sourceForPath(t, got, "mixed.gradle.kts")
	if len(mixed.Dependencies) != 1 || mixed.Dependencies[0].Name != "org.example:tool" || mixed.Analysis.Extraction != ExtractionComplete {
		t.Fatalf("%+v", mixed)
	}
}
