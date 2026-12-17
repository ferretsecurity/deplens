package analyze

import (
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"
)

func TestGradleBuildParserExtractsGroovyKotlinAndMapNotation(t *testing.T) {
	parser, _ := newGradleBuildParser(gradleBuildMatcherConfig{})
	result, err := parser.Analyze("build.gradle", []byte(`
dependencies {
  implementation("org.example:core:1.2.3")
  testImplementation 'org.example:test-kit:2.0'
  runtimeOnly group: "org.example", name: "runtime", version: "3.1"
  // implementation("ignored:comment:1.0")
}
`))
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	if result.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete}) {
		t.Fatalf("unexpected analysis: %+v", result.Analysis)
	}
	if got, want := dependencyNames(result.Dependencies), []string{
		"org.example:core:1.2.3",
		"org.example:runtime:3.1",
		"org.example:test-kit:2.0",
	}; !slices.Equal(got, want) {
		t.Fatalf("dependencies: got %v want %v", got, want)
	}
	if result.Dependencies[0].VersionConstraint != "[1.2.3]" || result.Dependencies[0].Scope != ScopeRuntime {
		t.Fatalf("unexpected structured dependency: %+v", result.Dependencies[0])
	}
}

func TestGradleBuildParserPreservesClassifierWhenMapAndCoordinateOverlap(t *testing.T) {
	parser, _ := newGradleBuildParser(gradleBuildMatcherConfig{})
	result, err := parser.Analyze("build.gradle", []byte(`dependencies {
    implementation group: 'org.example', name: 'core', version: '1.0'
    implementation "org.example:core:1.0:fixtures"
}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Dependencies) != 1 || result.Dependencies[0].Attributes["classifier"] != "fixtures" {
		t.Fatalf("expected a single reference with the fixtures classifier, got %+v", result.Dependencies)
	}
}

func TestGradleBuildParserKeepsConstraintsSeparateFromDirectDependencies(t *testing.T) {
	tests := []struct {
		name    string
		content string
		direct  bool
	}{
		{
			name: "multiline constraint only",
			content: `dependencies {
  constraints {
    implementation("org.example:core:1.2")
  }
}`,
		},
		{
			name:    "inline constraint only",
			content: `dependencies { constraints { implementation("org.example:core:1.2") } }`,
		},
		{
			name: "same coordinate declared directly",
			content: `dependencies {
  implementation("org.example:core:1.2")
  constraints {
    implementation("org.example:core:1.2")
  }
}`,
			direct: true,
		},
		{
			name:    "inline direct declaration after constraint",
			content: `dependencies { constraints { implementation("org.example:core:1.2") }; implementation("org.example:core:1.2") }`,
			direct:  true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			parser, _ := newGradleBuildParser(gradleBuildMatcherConfig{})
			result, err := parser.Analyze("build.gradle.kts", []byte(tt.content))
			if err != nil {
				t.Fatalf("Analyze: %v", err)
			}
			if result.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete}) {
				t.Fatalf("unexpected analysis: %+v", result.Analysis)
			}
			wantCount := 1
			if tt.direct {
				wantCount++
			}
			if len(result.Dependencies) != wantCount {
				t.Fatalf("expected %d dependencies, got %+v", wantCount, result.Dependencies)
			}
			groups := make(map[string]Relationship)
			for _, dependency := range result.Dependencies {
				if dependency.Raw != "org.example:core:1.2" || dependency.Name != "org.example:core" ||
					dependency.VersionConstraint != "[1.2]" || dependency.Scope != ScopeRuntime {
					t.Fatalf("unexpected dependency: %+v", dependency)
				}
				groups[dependency.SourceGroup] = dependency.Relationship
			}
			if groups["constraints.implementation"] != RelationshipInconclusive {
				t.Fatalf("expected inconclusive constraint, got %+v", result.Dependencies)
			}
			if tt.direct && groups["implementation"] != RelationshipDirect {
				t.Fatalf("expected separate direct declaration, got %+v", result.Dependencies)
			}
		})
	}
}

func TestGradleBuildParserReportsStaticAndDynamicAsPartial(t *testing.T) {
	parser, _ := newGradleBuildParser(gradleBuildMatcherConfig{})
	result, err := parser.Analyze("build.gradle.kts", []byte(`
dependencies {
  implementation("org.example:core:1.2.3")
  implementation(libs.jackson.databind)
  implementation("org.example:dynamic:$libraryVersion")
}
`))
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	if result.Analysis.Extraction != ExtractionPartial || len(result.Dependencies) != 2 || len(result.Diagnostics) != 2 {
		t.Fatalf("unexpected result: %+v", result)
	}
}

func TestGradleBuildParserPreservesConstraintContextAcrossNotationAndClosures(t *testing.T) {
	parser, _ := newGradleBuildParser(gradleBuildMatcherConfig{})
	result, err := parser.Analyze("build.gradle.kts", []byte(`
val message = "dependencies { constraints {"
dependencies {
  implementation("org.example:core:1.2") {
    because("constraints { with an escaped quote \" and brace }")
  }
  constraints {
    api 'org.example:api:2.0'
    testImplementation(platform("org.example:test-platform:3.0")) {
      because('a closing brace } and constraints { are text')
    }
    compileOnly(
      group = "org.example",
      name = "compile",
      version = "4.0",
    )
    nested {
      runtimeOnly enforcedPlatform('org.example:runtime-platform:5.0')
    }
  }
  notconstraints {
    implementation("org.example:unconstrained:6.0")
  }
  runtimeOnly("org.example:after:7.0")
}
dependencies { implementation("org.example:other:8.0") }
`))
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	if result.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete}) {
		t.Fatalf("unexpected analysis: %+v", result.Analysis)
	}
	want := map[string]struct {
		group        string
		relationship Relationship
		scope        DependencyScope
	}{
		"org.example:core:1.2":             {"implementation", RelationshipDirect, ScopeRuntime},
		"org.example:api:2.0":              {"constraints.api", RelationshipInconclusive, ScopeRuntime},
		"org.example:test-platform:3.0":    {"constraints.testImplementation", RelationshipInconclusive, ScopeTest},
		"org.example:compile:4.0":          {"constraints.compileOnly", RelationshipInconclusive, ScopeBuild},
		"org.example:runtime-platform:5.0": {"constraints.runtimeOnly", RelationshipInconclusive, ScopeRuntime},
		"org.example:unconstrained:6.0":    {"implementation", RelationshipDirect, ScopeRuntime},
		"org.example:after:7.0":            {"runtimeOnly", RelationshipDirect, ScopeRuntime},
		"org.example:other:8.0":            {"implementation", RelationshipDirect, ScopeRuntime},
	}
	if len(result.Dependencies) != len(want) {
		t.Fatalf("expected %d dependencies, got %+v", len(want), result.Dependencies)
	}
	for _, dependency := range result.Dependencies {
		expected, ok := want[dependency.Raw]
		if !ok || dependency.SourceGroup != expected.group || dependency.Relationship != expected.relationship || dependency.Scope != expected.scope {
			t.Fatalf("unexpected dependency: %+v", dependency)
		}
	}
}

func TestGradleBuildParserKeepsConstraintDiagnostics(t *testing.T) {
	parser, _ := newGradleBuildParser(gradleBuildMatcherConfig{})
	result, err := parser.Analyze("build.gradle.kts", []byte(`
dependencies {
  constraints {
    implementation(libs.core)
    implementation("org.example:dynamic:$libraryVersion")
    runtimeOnly(group = "org.example", name = "runtime", version = libraryVersion)
    testImplementation(group = "org.example", name = artifactName, version = "2.0")
  }
  implementation(libs.core)
}
`))
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	if result.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionPartial}) || len(result.Dependencies) != 2 {
		t.Fatalf("unexpected result: %+v", result)
	}
	dynamic := result.Dependencies[0]
	if dynamic.Name != "org.example:dynamic" || dynamic.VersionConstraint != "" || dynamic.SourceGroup != "constraints.implementation" || dynamic.Relationship != RelationshipInconclusive {
		t.Fatalf("unexpected dynamic constraint: %+v", dynamic)
	}
	dependency := result.Dependencies[1]
	if dependency.Name != "org.example:runtime" || dependency.VersionConstraint != "" ||
		dependency.SourceGroup != "constraints.runtimeOnly" || dependency.Relationship != RelationshipInconclusive || dependency.Scope != ScopeRuntime {
		t.Fatalf("unexpected dependency: %+v", dependency)
	}
	wantMessages := []string{
		"dynamic Gradle version in configuration implementation could not be extracted",
		"dynamic Gradle version in configuration runtimeOnly could not be extracted",
		"dynamic Gradle map dependency in configuration testImplementation could not be fully extracted",
		"version-catalog alias libs.core could not be resolved from this build file",
	}
	if len(result.Diagnostics) != len(wantMessages) {
		t.Fatalf("unexpected diagnostics: %+v", result.Diagnostics)
	}
	for _, message := range wantMessages {
		if !slices.ContainsFunc(result.Diagnostics, func(d Diagnostic) bool { return d.Message == message }) {
			t.Errorf("missing diagnostic %q in %+v", message, result.Diagnostics)
		}
	}
}

func TestGradleBuildParserRejectsUnterminatedConstraintBlock(t *testing.T) {
	parser, _ := newGradleBuildParser(gradleBuildMatcherConfig{})
	_, err := parser.Analyze("build.gradle.kts", []byte(`dependencies { constraints { implementation("org.example:core:1.2") }`))
	if err == nil || !strings.Contains(err.Error(), "unterminated dependencies block") {
		t.Fatalf("expected unterminated block error, got %v", err)
	}
}

func TestGradleBuildParserExtractsMultilineMapNotationAndReportsDynamicVersion(t *testing.T) {
	parser, _ := newGradleBuildParser(gradleBuildMatcherConfig{})
	result, err := parser.Analyze("build.gradle.kts", []byte(`
dependencies {
  implementation(
    group = "org.example",
    name = "core",
    version = "1.2.3",
  )
  runtimeOnly(group = "org.example", name = "dynamic", version = libraryVersion)
}
`))
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	if result.Analysis.Extraction != ExtractionPartial || len(result.Dependencies) != 2 || len(result.Diagnostics) != 1 {
		t.Fatalf("unexpected result: %+v", result)
	}
}

func TestGradleBuildParserReportsDynamicOnlyAsUnsupported(t *testing.T) {
	parser, _ := newGradleBuildParser(gradleBuildMatcherConfig{})
	result, err := parser.Analyze("build.gradle", []byte(`dependencies { implementation(libs.core) }`))
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	if result.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionUnsupported}) {
		t.Fatalf("unexpected analysis: %+v", result.Analysis)
	}
}

func TestGradleBuildParserRejectsUnterminatedStrings(t *testing.T) {
	parser, _ := newGradleBuildParser(gradleBuildMatcherConfig{})
	_, err := parser.Analyze("build.gradle", []byte(`implementation("org.example:broken:1.0)`))
	if err == nil || !strings.Contains(err.Error(), "unterminated") {
		t.Fatalf("expected unterminated string error, got %v", err)
	}
}

func TestGradleBuildParserOnlyReadsDependencyBlocksAndKeepsPlatformConfiguration(t *testing.T) {
	parser, _ := newGradleBuildParser(gradleBuildMatcherConfig{})
	result, err := parser.Analyze("build.gradle.kts", []byte(`
tasks.register("log") {
  doLast { logger.lifecycle("org.example:not-a-dependency:1.0") }
}
dependencies {
  implementation(platform("org.example:platform:1.2.3"))
}
`))
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	if got, want := dependencyNames(result.Dependencies), []string{"org.example:platform:1.2.3"}; !slices.Equal(got, want) {
		t.Fatalf("dependencies: got %v want %v", got, want)
	}
	if dependency := result.Dependencies[0]; dependency.SourceGroup != "implementation" || dependency.Scope != ScopeRuntime {
		t.Fatalf("unexpected dependency: %+v", dependency)
	}
}

func TestGradleBuildParserPreservesVersionlessCoordinates(t *testing.T) {
	tests := []struct {
		path    string
		content string
	}{
		{
			path: "build.gradle",
			content: `dependencies {
  implementation platform('org.example:platform:1.2.3')
  implementation 'org.example:core'
  testImplementation('org.example:test-kit')
  compileOnly 'org.example:annotations'
}`,
		},
		{
			path: "build.gradle.kts",
			content: `dependencies {
  implementation(platform("org.example:platform:1.2.3"))
  implementation("org.example:core")
  testImplementation("org.example:test-kit")
  compileOnly("org.example:annotations")
}`,
		},
	}
	for _, test := range tests {
		t.Run(test.path, func(t *testing.T) {
			parser, _ := newGradleBuildParser(gradleBuildMatcherConfig{})
			result, err := parser.Analyze(test.path, []byte(test.content))
			if err != nil {
				t.Fatalf("Analyze: %v", err)
			}
			if result.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete}) || len(result.Diagnostics) != 0 {
				t.Fatalf("unexpected result: %+v", result)
			}
			if got, want := dependencyNames(result.Dependencies), []string{
				"org.example:annotations",
				"org.example:core",
				"org.example:platform:1.2.3",
				"org.example:test-kit",
			}; !slices.Equal(got, want) {
				t.Fatalf("dependencies: got %v want %v", got, want)
			}
			for _, dependency := range result.Dependencies {
				if dependency.Name == "org.example:platform" {
					if dependency.SourceGroup != "implementation" || dependency.Scope != ScopeRuntime || dependency.VersionConstraint != "[1.2.3]" {
						t.Fatalf("unexpected platform dependency: %+v", dependency)
					}
					continue
				}
				if dependency.Raw != dependency.Name || dependency.Version != "" || dependency.VersionConstraint != "" || dependency.VERS != "" || dependency.Relationship != RelationshipDirect {
					t.Fatalf("unexpected versionless dependency: %+v", dependency)
				}
				wantScope := map[string]DependencyScope{
					"compileOnly":        ScopeBuild,
					"implementation":     ScopeRuntime,
					"testImplementation": ScopeTest,
				}[dependency.SourceGroup]
				if wantScope == "" || dependency.Scope != wantScope {
					t.Fatalf("unexpected configuration or scope: %+v", dependency)
				}
			}
		})
	}
}

func TestGradleBuildParserReportsRichVersionClosuresWithoutPhantomDependencies(t *testing.T) {
	tests := []struct {
		name    string
		path    string
		content string
	}{
		{
			name: "Groovy literals",
			path: "build.gradle",
			content: `dependencies {
  implementation('org.example:core') {
    version {
      strictly '[1.0,2.0['
      prefer 'vendor:preview'
      reject 'org.example:phantom:1.6'
    }
  }
}`,
		},
		{
			name: "Kotlin literals",
			path: "build.gradle.kts",
			content: `dependencies {
  implementation("org.example:core") {
    version {
      strictly("[1.0,2.0[")
      prefer("vendor:preview")
      reject("org.example:phantom:1.6")
    }
  }
}`,
		},
		{
			name: "dynamic closure",
			path: "build.gradle.kts",
			content: `dependencies {
  implementation("org.example:core") {
    version {
      require(selectedVersion)
      if (preview) { prefer("vendor:preview") }
    }
  }
}`,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			parser, _ := newGradleBuildParser(gradleBuildMatcherConfig{})
			result, err := parser.Analyze(test.path, []byte(test.content))
			if err != nil {
				t.Fatalf("Analyze: %v", err)
			}
			if result.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionPartial}) {
				t.Fatalf("unexpected analysis: %+v", result.Analysis)
			}
			if got, want := dependencyNames(result.Dependencies), []string{"org.example:core"}; !slices.Equal(got, want) {
				t.Fatalf("dependencies: got %v want %v", got, want)
			}
			dependency := result.Dependencies[0]
			if dependency.Name != "org.example:core" || dependency.SourceGroup != "implementation" || dependency.Scope != ScopeRuntime || dependency.Version != "" || dependency.VersionConstraint != "" {
				t.Fatalf("unexpected dependency: %+v", dependency)
			}
			if len(result.Diagnostics) != 1 || result.Diagnostics[0].Code != incompleteExtractionCode || !strings.Contains(result.Diagnostics[0].Message, "rich version") {
				t.Fatalf("unexpected diagnostics: %+v", result.Diagnostics)
			}
		})
	}
}

func TestGradleBuildParserIgnoresRichVersionTextInsideStrings(t *testing.T) {
	parser, _ := newGradleBuildParser(gradleBuildMatcherConfig{})
	result, err := parser.Analyze("build.gradle", []byte(`dependencies {
  implementation("org.example:core") {
    because("a version { marker")
    because('an escaped \' version { marker')
  }
}`))
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	if result.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete}) || len(result.Diagnostics) != 0 {
		t.Fatalf("unexpected result: %+v", result)
	}
	if got, want := dependencyNames(result.Dependencies), []string{"org.example:core"}; !slices.Equal(got, want) {
		t.Fatalf("dependencies: got %v want %v", got, want)
	}
}

func TestGradleBuildParserIgnoresDependencyConfigurationMetadata(t *testing.T) {
	for _, path := range []string{"build.gradle", "build.gradle.kts"} {
		t.Run(path, func(t *testing.T) {
			parser, _ := newGradleBuildParser(gradleBuildMatcherConfig{})
			result, err := parser.Analyze(path, []byte(`dependencies {
  customConfiguration("org.example:core") {
    because("reason: detail")
    because("reason:detail")
    because("reason:detail:more")
    capabilities {
      requireCapability("org.example:core-fixtures")
      requireCapabilities("org.example:core-extra")
    }
  }
  constraints {
    implementation("org.example:constraint")
  }
}`))
			if err != nil {
				t.Fatalf("Analyze: %v", err)
			}
			if got, want := dependencyNames(result.Dependencies), []string{"org.example:constraint", "org.example:core"}; !slices.Equal(got, want) {
				t.Fatalf("dependencies: got %v want %v", got, want)
			}
			if result.Analysis.Extraction != ExtractionComplete || len(result.Diagnostics) != 0 || result.Dependencies[1].SourceGroup != "customConfiguration" {
				t.Fatalf("unexpected result: %+v", result)
			}
		})
	}
}

func TestGradleBuildParserIgnoresMetadataOnOtherDeclarationForms(t *testing.T) {
	for _, declaration := range []string{
		`implementation(group: 'org.example', name: 'core', version: '1.0')`,
		`implementation group: 'org.example', name: 'core', version: '1.0'`,
		`implementation(group = "org.example", name = "core", version = "1.0")`,
		`implementation(libs.example.core)`,
		`implementation(project(":core"))`,
	} {
		t.Run(declaration, func(t *testing.T) {
			parser, _ := newGradleBuildParser(gradleBuildMatcherConfig{})
			result, err := parser.Analyze("build.gradle", []byte("dependencies {\n"+declaration+` {
  because("reason: detail")
  capabilities {
    requireCapability("org.example:core-fixtures")
  }
}

}`))
			if err != nil {
				t.Fatalf("Analyze: %v", err)
			}
			for _, dependency := range result.Dependencies {
				if dependency.Name != "org.example:core" {
					t.Fatalf("unexpected metadata reference: %+v", dependency)
				}
			}
			wantCount := 0
			if strings.Contains(declaration, "group") {
				wantCount = 1
			}
			if len(result.Dependencies) != wantCount {
				t.Fatalf("dependencies: got %+v want %d references", result.Dependencies, wantCount)
			}
		})
	}
}

func TestGradleBuildParserPreservesDependencyContainers(t *testing.T) {
	parser, _ := newGradleBuildParser(gradleBuildMatcherConfig{})
	result, err := parser.Analyze("build.gradle.kts", []byte(`dependencies {
  implementation("org.example:first:1.0"); constraints {
    implementation("org.example:constraint:2.0")
  }
  if (enabled) {
    implementation("org.example:conditional:1.0")
  }
  else if (fallback) {
    implementation("org.example:fallback:1.0")
  }
  try {
    implementation("org.example:try:1.0")
  }
  catch (ignored: Exception) {
    implementation("org.example:catch:1.0")
  }
  implementation
  ("org.example:split") {
    because("reason: detail")
  }
}`))
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	if got, want := dependencyNames(result.Dependencies), []string{
		"org.example:constraint:2.0", "org.example:catch:1.0", "org.example:conditional:1.0",
		"org.example:fallback:1.0", "org.example:first:1.0", "org.example:split", "org.example:try:1.0",
	}; !slices.Equal(got, want) {
		t.Fatalf("dependencies: got %v want %v", got, want)
	}
}

func TestGradleBuildParserPreservesExecutableContainers(t *testing.T) {
	for _, container := range []string{
		"true ->", "with(this)", "listOf(1, 2).forEach",
		`with(project(":subproject"))`, `with("org.example:input")`,
		`listOf("org.example:input:1.0").forEach`, `listOf("org.example:input").forEach`,
	} {
		t.Run(container, func(t *testing.T) {
			parser, _ := newGradleBuildParser(gradleBuildMatcherConfig{})
			body := container + ` {
  implementation("org.example:contained:1.0")
}`
			if container == "true ->" {
				body = "when {\n" + body + "\n}"
			}
			result, err := parser.Analyze("build.gradle.kts", []byte("dependencies {\n"+body+"\n}"))
			if err != nil {
				t.Fatalf("Analyze: %v", err)
			}
			if !slices.Contains(dependencyNames(result.Dependencies), "org.example:contained:1.0") {
				t.Fatalf("lost contained dependency: %+v", result)
			}
			for _, dependency := range result.Dependencies {
				if dependency.SourceGroup == "with" || dependency.SourceGroup == "listOf" {
					t.Fatalf("scope argument became dependency: %+v", dependency)
				}
			}
		})
	}
}

func TestGradleLockParserExtractsResolvedModules(t *testing.T) {
	parser, _ := newGradleLockParser(gradleLockMatcherConfig{})
	result, err := parser.Analyze("gradle.lockfile", []byte(`
# generated
org.slf4j:slf4j-api:2.0.13=compileClasspath,runtimeClasspath
com.fasterxml.jackson.core:jackson-core:2.17.1=runtimeClasspath
empty=
`))
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	if len(result.Dependencies) != 2 || result.Dependencies[0].Relationship != RelationshipInconclusive {
		t.Fatalf("unexpected dependencies: %+v", result.Dependencies)
	}
	if result.Dependencies[0].Attributes["configurations"] == "" {
		t.Fatalf("expected configurations attribute: %+v", result.Dependencies[0])
	}
}

func TestGradleLockParserReturnsAbsentForEmptyMarker(t *testing.T) {
	parser, _ := newGradleLockParser(gradleLockMatcherConfig{})
	for _, marker := range []string{"empty=", "empty=annotationProcessor,testAnnotationProcessor"} {
		t.Run(marker, func(t *testing.T) {
			result, err := parser.Analyze("gradle.lockfile", []byte(marker+"\n"))
			if err != nil {
				t.Fatalf("Analyze: %v", err)
			}
			if result.Analysis != (SourceAnalysis{Presence: PresenceAbsent, Extraction: ExtractionComplete}) || len(result.Dependencies) != 0 {
				t.Fatalf("unexpected result: %+v", result)
			}
		})
	}
}

func TestGradleVersionCatalogParserResolvesReferencesAndInlineEntries(t *testing.T) {
	parser, _ := newGradleVersionCatalogParser(gradleVersionCatalogMatcherConfig{})
	result, err := parser.Analyze("libs.versions.toml", []byte(`
[versions]
jackson = "2.17.1"

[libraries]
jackson = { module = "com.fasterxml.jackson.core:jackson-databind", version.ref = "jackson" }
guava = "com.google.guava:guava:33.2.0-jre"
`))
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	if len(result.Dependencies) != 2 {
		t.Fatalf("unexpected dependencies: %+v", result.Dependencies)
	}
	for _, dependency := range result.Dependencies {
		if dependency.Attributes["alias"] == "jackson" && dependency.Attributes["version_ref"] != "jackson" {
			t.Fatalf("expected resolved version ref: %+v", dependency)
		}
	}
}

func TestGradleVersionCatalogParserReportsUnknownVersionRef(t *testing.T) {
	parser, _ := newGradleVersionCatalogParser(gradleVersionCatalogMatcherConfig{})
	result, err := parser.Analyze("libs.versions.toml", []byte(`
[libraries]
broken = { module = "org.example:broken", version.ref = "missing" }
`))
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	if result.Analysis.Extraction != ExtractionUnsupported || len(result.Diagnostics) != 1 {
		t.Fatalf("unexpected result: %+v", result)
	}
}

func TestGradleBuildParserDoesNotExtractInlineReasons(t *testing.T) {
	for _, path := range []string{"build.gradle", "build.gradle.kts"} {
		t.Run(path, func(t *testing.T) {
			parser, _ := newGradleBuildParser(gradleBuildMatcherConfig{})
			result, err := parser.Analyze(path, []byte(`dependencies {
  implementation("org.example:core:1.2") { because("align with org.example:other:2.0") }
  constraints {
    implementation("org.example:core:1.2") { because("align with org.example:other:2.0") }
  }
}`))
			if err != nil {
				t.Fatal(err)
			}
			if len(result.Dependencies) != 2 {
				t.Fatalf("expected only direct and constraint declarations, got %+v", result.Dependencies)
			}
			for _, dependency := range result.Dependencies {
				if dependency.Name != "org.example:core" {
					t.Fatalf("unexpected dependency from reason: %+v", dependency)
				}
			}
		})
	}
}

func TestGradleVersionCatalogParserPreservesRichVersions(t *testing.T) {
	tests := []struct {
		name       string
		version    string
		attributes map[string]string
	}{
		{"prefer", `{ prefer = "1.5" }`, map[string]string{"version_prefer": "1.5"}},
		{"require prefer reject", `{ require = "[1.0,2.0)", prefer = "1.5", reject = ["1.4", "1.6"] }`, map[string]string{"version_require": "[1.0,2.0)", "version_prefer": "1.5", "version_reject": `["1.4","1.6"]`}},
		{"strictly", `{ strictly = "[1.0,2.0)" }`, map[string]string{"version_strictly": "[1.0,2.0)"}},
		{"reject only", `{ reject = ["1.4"] }`, map[string]string{"version_reject": `["1.4"]`}},
		{"reject all true", `{ rejectAll = true }`, map[string]string{"version_reject_all": "true"}},
		{"reject all false", `{ rejectAll = false }`, map[string]string{"version_reject_all": "false"}},
		{"empty reject", `{ reject = [] }`, map[string]string{"version_reject": `[]`}},
		{"unknown fields", `{ prefer = "1.5", "future.rule" = { "quoted key" = "keep\tthis" } }`, map[string]string{"version_prefer": "1.5"}},
		{"malformed prefer", `{ prefer = 15 }`, nil},
		{"malformed reject", `{ reject = ["1.4", 16] }`, nil},
		{"malformed reject all", `{ rejectAll = "true" }`, nil},
		{"empty table", `{}`, nil},
	}
	parser, _ := newGradleVersionCatalogParser(gradleVersionCatalogMatcherConfig{})
	for _, tt := range tests {
		for _, referenced := range []bool{false, true} {
			name := tt.name + "/inline"
			content := "[libraries]\ncore = { module = \"org.example:core\", version = " + tt.version + " }\n"
			attributes := map[string]string{"alias": "core"}
			maps.Copy(attributes, tt.attributes)
			if referenced {
				name = tt.name + "/referenced"
				content = "[versions]\nshared = " + tt.version + "\n[libraries]\ncore = { module = \"org.example:core\", version.ref = \"shared\" }\n"
				attributes["version_ref"] = "shared"
			}
			t.Run(name, func(t *testing.T) {
				result, err := parser.Analyze("libs.versions.toml", []byte(content))
				if err != nil {
					t.Fatalf("Analyze: %v", err)
				}
				if result.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionPartial}) {
					t.Errorf("expected partial rich version extraction, got %+v", result.Analysis)
				}
				if len(result.Diagnostics) != 1 || result.Diagnostics[0].Severity != DiagnosticWarning {
					t.Errorf("expected a warning for rich version semantics, got %+v", result.Diagnostics)
				}
				if len(result.Dependencies) != 1 {
					t.Fatalf("expected known module to survive, got %+v", result.Dependencies)
				}
				dependency := result.Dependencies[0]
				if dependency.Name != "org.example:core" || dependency.Version != "" || dependency.VersionConstraint != "" {
					t.Errorf("rich version must not become a shared constraint: %+v", dependency)
				}
				if !maps.Equal(dependency.Attributes, attributes) {
					t.Errorf("attributes: got %v want %v", dependency.Attributes, attributes)
				}
				var gotRaw, wantRaw map[string]any
				if err := toml.Unmarshal([]byte(dependency.Raw), &gotRaw); err != nil {
					t.Fatalf("rich Raw must retain valid TOML: %v\n%s", err, dependency.Raw)
				}
				if err := toml.Unmarshal([]byte(content), &wantRaw); err != nil {
					t.Fatalf("parse test input: %v", err)
				}
				if !reflect.DeepEqual(gotRaw, wantRaw) {
					t.Errorf("rich Raw lost source fields: got %v want %v", gotRaw, wantRaw)
				}
			})
		}
	}
}

func TestGradleVersionCatalogParserKeepsAliasesForSameRichModule(t *testing.T) {
	parser, _ := newGradleVersionCatalogParser(gradleVersionCatalogMatcherConfig{})
	content := []byte(`[libraries]
second = { module = "org.example:core", version = { rejectAll = false } }
first = { module = "org.example:core", version = { prefer = "1.5" } }
`)
	for range 10 {
		result, err := parser.Analyze("libs.versions.toml", content)
		if err != nil {
			t.Fatalf("Analyze: %v", err)
		}
		aliases := make([]string, 0, len(result.Dependencies))
		for _, dependency := range result.Dependencies {
			aliases = append(aliases, dependency.Attributes["alias"])
		}
		if !slices.Equal(aliases, []string{"first", "second"}) {
			t.Fatalf("expected both aliases in stable order, got %v", aliases)
		}
	}
}

func TestGradleVersionCatalogParserKeepsSimpleVersions(t *testing.T) {
	parser, _ := newGradleVersionCatalogParser(gradleVersionCatalogMatcherConfig{})
	result, err := parser.Analyze("libs.versions.toml", []byte(`[versions]
shared = "1.5"
[libraries]
inline = { module = "org.example:inline", version = "1.5" }
reference = { module = "org.example:reference", version.ref = "shared" }
string = "org.example:string:1.5"
`))
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	if result.Analysis.Extraction != ExtractionComplete || len(result.Dependencies) != 3 || len(result.Diagnostics) != 0 {
		t.Fatalf("unexpected simple version extraction: %+v", result)
	}
	for _, dependency := range result.Dependencies {
		if dependency.VersionConstraint != "[1.5]" || dependency.Version != "" || dependency.Raw != dependency.Name+":1.5" {
			t.Errorf("simple version behavior changed: %+v", dependency)
		}
	}
}

func TestGradleCatalogPluginAliases(t *testing.T) {
	parser, _ := newGradleVersionCatalogParser(gradleVersionCatalogMatcherConfig{})
	result, err := parser.Analyze("libs.versions.toml", []byte(`
[versions]
shared = "2.+"
[plugins]
first = { id = "example.tool", version.ref = "shared" }
second = "example.tool:2.+"
third = { id = "other.tool", version = "1.0" }
fourth = { id = "local.tool" }
`))
	if err != nil {
		t.Fatal(err)
	}
	if result.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete}) || len(result.Dependencies) != 4 {
		t.Fatalf("unexpected catalog: %+v", result)
	}
	want := map[string]string{"first": "example.tool:2.+", "second": "example.tool:2.+", "third": "other.tool:1.0", "fourth": "local.tool"}
	for _, dep := range result.Dependencies {
		alias := dep.Attributes["alias"]
		if dep.Raw != want[alias] || dep.Raw == "" {
			t.Errorf("unexpected plugin: %+v", dep)
		}
		delete(want, alias)
		if alias == "first" && dep.Attributes["version_ref"] != "shared" {
			t.Errorf("lost version key: %+v", dep)
		}
	}
}

func TestGradleCatalogPreservesPluginsWithIncompleteVersions(t *testing.T) {
	parser, _ := newGradleVersionCatalogParser(gradleVersionCatalogMatcherConfig{})
	result, err := parser.Analyze("libs.versions.toml", []byte(`
[versions]
rich = { strictly = "2.1", prefer = "2.1" }
[plugins]
broken = "invalid:extra:parts"
missing = { id = "example.missing", version.ref = "absent" }
rich = { id = "example.rich", version.ref = "rich" }
`))
	if err != nil {
		t.Fatal(err)
	}
	if result.Analysis.Extraction != ExtractionPartial || len(result.Diagnostics) != 3 || len(result.Dependencies) != 2 {
		t.Fatalf("unexpected catalog: %+v", result)
	}
	for _, dep := range result.Dependencies {
		if dep.VersionConstraint != "" || dep.Version != "" {
			t.Errorf("unexpected version: %+v", dep)
		}
		switch dep.Name {
		case "example.missing":
			if dep.Attributes["version_ref"] != "absent" {
				t.Errorf("lost version key: %+v", dep)
			}
		case "example.rich":
			var raw gradleVersionCatalogFile
			if err := toml.Unmarshal([]byte(dep.Raw), &raw); err != nil || raw.Plugins["rich"] == nil || raw.Versions["rich"] == nil || dep.Attributes["version_strictly"] != "2.1" {
				t.Errorf("lost rich declaration: %+v", dep)
			}
		default:
			t.Errorf("unexpected plugin: %+v", dep)
		}
	}
}

func TestGradleScriptRequiresDependencyDeclarations(t *testing.T) {
	parser, _ := newGradleScriptParser(gradleBuildMatcherConfig{})
	for _, input := range []string{
		"plugins { id(\"java\") }",
		"// dependencies { implementation 'demo:ignored:1' }",
		"--- original\n+++ changed\n dependencies { implementation 'demo:ignored:1' }",
		"dependencies {}",
	} {
		got, err := parser.Analyze("custom.gradle", []byte(input))
		if err != nil || got.Recognized {
			t.Fatalf("%q: %+v %v", input, got, err)
		}
	}
}

func TestGradleExtraDependencyCatalog(t *testing.T) {
	got, err := (gradleBuildParser{}).Analyze("build.gradle", []byte(`
// project.ext.deps = [ignored: "wrong:comment:1"]
ext.urls = [ignored: "wrong:other:2"]
project.ext.externalDependency = [
 'api': 'org.sample:client:2.1',
 "dynamic": "org.sample:lib:${version}",
 "computed": "wrong:lib:${version + suffix}",
 mixed: 'wrong:lib:1' + version,
]
`))
	if err != nil || got.Analysis.Extraction != ExtractionPartial || len(got.Dependencies) != 2 {
		t.Fatalf("%+v %v", got, err)
	}
	d := dependencyByName(t, got.Dependencies, "org.sample:client")
	if d.Name != "org.sample:client" || d.VersionConstraint != "[2.1]" || d.Attributes["alias"] != "api" || d.SourceGroup != "ext.externalDependency" || d.Relationship != RelationshipInconclusive {
		t.Fatalf("%+v", d)
	}
}

func TestGradleVersionedPluginRequests(t *testing.T) {
	script := `// plugins { id "wrong.comment" version "1" }
def sample = """
plugins {
  id "wrong.string" version "1"
}
"""
tasks { plugins { id "wrong.nested" version "1" } }
plugins {
  id("java")
  id("wrong.expression") version "1" + suffix
  id "wrong.dynamic" version "$latest"
  id "wrong.template" version "{version}"
  id('org.example.foo') version ('1.2.3') apply false
  id 'org.example.foo' version '1.2.3'
  id "org.example.bar" version "4"; id("org.example.baz").version("5")
}
def matcher = text =~ /IMPLEMENTOR_VERSION="([^"]+)"/
def other = text ==~ /["']?archived["']?/
`
	got, err := (gradleBuildParser{requireDependencies: true}).Analyze("custom.gradle", []byte(script))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"org.example.foo": "1.2.3", "org.example.bar": "4", "org.example.baz": "5"}
	for _, dep := range got.Dependencies {
		if want[dep.Name] != dep.VersionConstraint || dep.VersionConstraint == "" || dep.SourceGroup != "plugins" || dep.Scope != ScopeBuild || dep.PackageType != "generic" || dep.Raw != dep.Name+":"+dep.VersionConstraint {
			t.Fatalf("unexpected plugin %+v", dep)
		}
		delete(want, dep.Name)
	}
	if len(want) != 0 {
		t.Fatalf("missing plugins %v", want)
	}
}

func TestGradleKotlinPluginShorthand(t *testing.T) {
	script := `plugins {
    kotlin("jvm") version "2.2.20" apply false
    id("org.jetbrains.kotlin.jvm") version "2.2.20"
    kotlin("plugin.serialization").version("2.2.20").apply(false)
    kotlin("multiplatform") version("2.1.0")
    kotlin("android") version kotlinVersion
    kotlin("kapt") version "$kotlinVersion"
    kotlin("js")
    kotlin('bad') version "1"
    kotlin("bad..name") version "1"
    kotlin("other") version "1" + suffix
    // kotlin("comment") version "1"
}
dependencies {
    implementation(kotlin("stdlib"))
}`
	got, err := (gradleBuildParser{}).Analyze("build.gradle.kts", []byte(script))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"org.jetbrains.kotlin.jvm": "2.2.20", "org.jetbrains.kotlin.plugin.serialization": "2.2.20", "org.jetbrains.kotlin.multiplatform": "2.1.0"}
	for _, d := range got.Dependencies {
		if d.SourceGroup != "plugins" || d.Scope != ScopeBuild || d.VersionConstraint == "" || d.VersionConstraint != want[d.Name] || d.PackageType != "generic" || d.Relationship != RelationshipInconclusive {
			t.Fatal(d)
		}
		delete(want, d.Name)
	}
	if len(want) != 0 {
		t.Fatal(want)
	}
}

func TestGradleKotlinPluginShorthandScope(t *testing.T) {
	for path, script := range map[string]string{
		"build.gradle":        `plugins { kotlin("jvm") version "2" }`,
		"settings.gradle.kts": `tasks { plugins { kotlin("jvm") version "2" } }`,
		"config.gradle.kts": `val sample = """
plugins {
 kotlin("jvm") version "2"
}
"""`,
	} {
		got, err := (gradleBuildParser{}).Analyze(path, []byte(script))
		if err != nil || len(got.Dependencies) != 0 {
			t.Fatal(path, got, err)
		}
	}
}

func TestGradleCatalogDiscoveryPreservesConventionalDiagnostics(t *testing.T) {
	parser := gradleVersionCatalogParser{}
	if _, err := parser.Analyze("gradle/libs.versions.toml", []byte("broken = [")); err == nil {
		t.Fatal("missing catalog parse error")
	}
	result, err := parser.Analyze("tools/custom.versions.toml", []byte("[libraries]\nvalid = 'org.example:one:2'\nother = 'not-a-coordinate'\nurl = 'https://example.org/lib'"))
	if err != nil || len(result.Dependencies) != 1 || result.Analysis.Extraction != ExtractionPartial {
		t.Fatalf("%v: %+v", err, result)
	}
}

func TestGradleLocalScriptPresence(t *testing.T) {
	parser := gradleBuildParser{requireDependencies: true}
	for _, tc := range []struct {
		file, statement string
		want            bool
	}{
		{"local.gradle", "implementation project(':lib:core')", true},
		{"local.gradle", "api files('libs/local.aar')", true},
		{"local.gradle", "compile files('libs/local.jar')", true},
		{"local.gradle.kts", `testImplementation(project(":tests"))`, true},
		{"local.gradle.kts", `runtimeOnly(files("libs/util.jar"))`, true},
		{"local.gradle", "// implementation project(':core')", false},
		{"local.gradle", "println project(':core')", false},
		{"local.gradle", "other.implementation project(':core')", false},
		{"local.gradle", "implementation project(name)", false},
		{"local.gradle", "implementation files('notes.txt')", false},
		{"local.gradle", "implementation files('local.jar').filter { false }", false},
		{"local.gradle", "constraints {\napi project(':lib')\n}", false},
		{"local.gradle", "metadata {\napi project(':lib')\n}", false},
		{"local.gradle", "println(\napi(project(':lib'))\n)", false},
		{"local.gradle", "def sample = '''\napi project(':lib')\n'''", false},
		{"local.gradle.kts", "api(project(':lib'))", false},
		{"local.gradle.kts", `api project(":lib")`, false},
	} {
		got, err := parser.Analyze(tc.file, []byte("dependencies {\n"+tc.statement+"\n}"))
		if err != nil || got.Recognized != tc.want || len(got.Dependencies) != 0 || tc.want && got.Analysis != presenceAnalysis(true) {
			t.Errorf("%s %q: %+v %v", tc.file, tc.statement, got, err)
		}
	}
}
