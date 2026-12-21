package analyze

import (
	"strings"
	"testing"
)

func TestGemfileParserExtractsGroupsConstraintsAndOrigins(t *testing.T) {
	parser, _ := newGemfileParser(gemfileMatcherConfig{})
	result, err := parser.Analyze("Gemfile", []byte(`
source "https://rubygems.org"
gem "rails", "~> 7.1"
group :development, :test do
  gem "rspec", "~> 3.13"
end
gem "private-gem", git: "https://github.com/acme/private-gem.git"
`))
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	if len(result.Dependencies) != 3 || result.Analysis.Extraction != ExtractionComplete {
		t.Fatalf("unexpected result: %+v", result)
	}
	for _, dependency := range result.Dependencies {
		switch dependency.Name {
		case "rails":
			if dependency.VersionConstraint != "~> 7.1" || dependency.OriginKind != OriginRegistry {
				t.Fatalf("unexpected Rails dependency: %+v", dependency)
			}
		case "rspec":
			if dependency.SourceGroup != "development,test" || dependency.Scope != ScopeTest {
				t.Fatalf("unexpected RSpec dependency: %+v", dependency)
			}
		case "private-gem":
			if dependency.OriginKind != OriginGit {
				t.Fatalf("unexpected git dependency: %+v", dependency)
			}
		}
	}
}

func TestGemfileParserReportsDynamicDeclarations(t *testing.T) {
	parser, _ := newGemfileParser(gemfileMatcherConfig{})
	result, err := parser.Analyze("Gemfile", []byte(`
gem "rails", "~> 7.1"
gem dynamic_name, dynamic_version
`))
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	if result.Analysis.Extraction != ExtractionPartial || len(result.Dependencies) != 1 || len(result.Diagnostics) != 1 {
		t.Fatalf("unexpected result: %+v", result)
	}
}

func TestGemfileParserExtractsMultilineCallsAndGroupOptions(t *testing.T) {
	parser, _ := newGemfileParser(gemfileMatcherConfig{})
	result, err := parser.Analyze("Gemfile", []byte(`
gem(
  "rack",
  ">= 3.0",
  "< 4.0",
  group: [:development, :test],
)
`))
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	if len(result.Dependencies) != 1 {
		t.Fatalf("unexpected dependencies: %+v", result.Dependencies)
	}
	dependency := result.Dependencies[0]
	if dependency.VersionConstraint != ">= 3.0, < 4.0" || dependency.SourceGroup != "development,test" {
		t.Fatalf("unexpected dependency: %+v", dependency)
	}
}

func TestGemfileParserKeepsGroupAcrossNestedNonGroupBlocks(t *testing.T) {
	parser, _ := newGemfileParser(gemfileMatcherConfig{})
	result, err := parser.Analyze("Gemfile", []byte(`
group :development, :test do
  source "https://gems.example.test" do
    gem "inside"
  end
  gem "still-grouped"
end
`))
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	if len(result.Dependencies) != 2 {
		t.Fatalf("unexpected dependencies: %+v", result.Dependencies)
	}
	for _, dependency := range result.Dependencies {
		if dependency.SourceGroup != "development,test" || dependency.Scope != ScopeTest {
			t.Fatalf("unexpected dependency: %+v", dependency)
		}
	}
}

func TestGemfileParserRecognizesDependencyFreeGemfile(t *testing.T) {
	parser, _ := newGemfileParser(gemfileMatcherConfig{})
	result, err := parser.Analyze("Gemfile", []byte(`source "https://rubygems.org"`))
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	if result.Analysis != (SourceAnalysis{Presence: PresenceAbsent, Extraction: ExtractionComplete}) {
		t.Fatalf("unexpected analysis: %+v", result.Analysis)
	}
}

func TestGemfileLockParserRelatesDirectAndTransitiveSpecs(t *testing.T) {
	parser, _ := newGemfileLockParser(gemfileLockMatcherConfig{})
	result, err := parser.Analyze("Gemfile.lock", []byte(`
GEM
  remote: https://rubygems.org/
  specs:
    rack (3.0.11)
    rails (7.1.4)
      rack (>= 2.2.4)

DEPENDENCIES
  rails (~> 7.1)
`))
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	if len(result.Dependencies) != 2 {
		t.Fatalf("unexpected dependencies: %+v", result.Dependencies)
	}
	for _, dependency := range result.Dependencies {
		if dependency.Name == "rails" && (dependency.Relationship != RelationshipDirect || dependency.VersionConstraint != "~> 7.1") {
			t.Fatalf("unexpected Rails dependency: %+v", dependency)
		}
		if dependency.Name == "rack" && dependency.Relationship != RelationshipTransitive {
			t.Fatalf("unexpected Rack dependency: %+v", dependency)
		}
	}
}

func TestGemfileLockParserPreservesGitAndPathOrigins(t *testing.T) {
	parser, _ := newGemfileLockParser(gemfileLockMatcherConfig{})
	result, err := parser.Analyze("Gemfile.lock", []byte(`
GIT
  remote: https://github.com/acme/tool.git
  revision: abc123
  specs:
    tool (1.2.0)

PATH
  remote: ../local-gem
  specs:
    local-gem (0.1.0-universal-mingw-ucrt)

DEPENDENCIES
  local-gem!
  tool!
`))
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	if len(result.Dependencies) != 2 {
		t.Fatalf("unexpected dependencies: %+v", result.Dependencies)
	}
	for _, dependency := range result.Dependencies {
		if dependency.Name == "tool" && (dependency.OriginKind != OriginGit || dependency.Attributes["source_ref"] != "abc123" || dependency.Version != "1.2.0") {
			t.Fatalf("unexpected git origin: %+v", dependency)
		}
		if dependency.Name == "local-gem" && (dependency.OriginKind != OriginPath || dependency.Attributes["source_path"] != "../local-gem" || dependency.Version != "0.1.0" || dependency.Attributes["platform"] != "universal-mingw-ucrt") {
			t.Fatalf("unexpected path origin: %+v", dependency)
		}
	}
}

func TestGemfileLockParserSeparatesVersionsFromPlatforms(t *testing.T) {
	parser, _ := newGemfileLockParser(gemfileLockMatcherConfig{})
	result, err := parser.Analyze("Gemfile.lock", []byte(`
GEM
  remote: https://rubygems.org/
  specs:
    ffi (1.17.3-java)
    ffi (1.17.4)
    ffi (1.17.4-arm64-darwin)
    ffi (1.17.4-x86_64-linux-gnu)
    prerelease (2.0.0.pre.rc1-x86_64-linux-musl)
      ffi (>= 1.17)

PLATFORMS
  arm64-darwin-24
  ruby
  universal-java
  x86_64-linux
  x86_64-linux-musl

DEPENDENCIES
  ffi (~> 1.17)

CHECKSUMS
  bundler (2.6.9) sha256=abc123
  ffi (1.17.4-arm64-darwin) sha256=abc123

BUNDLED WITH
   2.6.9
`))
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	want := map[string]struct {
		version  string
		platform string
	}{
		"ffi@1.17.3-java":                            {"1.17.3", "java"},
		"ffi@1.17.4":                                 {"1.17.4", ""},
		"ffi@1.17.4-arm64-darwin":                    {"1.17.4", "arm64-darwin"},
		"ffi@1.17.4-x86_64-linux-gnu":                {"1.17.4", "x86_64-linux-gnu"},
		"prerelease@2.0.0.pre.rc1-x86_64-linux-musl": {"2.0.0.pre.rc1", "x86_64-linux-musl"},
	}
	if result.Analysis.Extraction != ExtractionComplete || len(result.Dependencies) != len(want) {
		t.Fatalf("unexpected result: %+v", result)
	}
	for _, dependency := range result.Dependencies {
		expected, ok := want[dependency.Raw]
		if !ok || dependency.Version != expected.version || dependency.Attributes["platform"] != expected.platform {
			t.Fatalf("unexpected version or platform: %+v", dependency)
		}
		delete(want, dependency.Raw)
		if dependency.OriginKind != OriginRegistry || dependency.Attributes["source_url"] != "https://rubygems.org/" {
			t.Fatalf("unexpected registry origin: %+v", dependency)
		}
		if dependency.Name == "ffi" && (dependency.Relationship != RelationshipDirect || dependency.VersionConstraint != "~> 1.17") {
			t.Fatalf("unexpected direct dependency: %+v", dependency)
		}
	}
}

func TestGemfileLockParserRejectsUnrecognizedContent(t *testing.T) {
	parser, _ := newGemfileLockParser(gemfileLockMatcherConfig{})
	_, err := parser.Analyze("Gemfile.lock", []byte("not a bundler lockfile\n"))
	if err == nil || !strings.Contains(err.Error(), "no recognized") {
		t.Fatalf("expected recognition error, got %v", err)
	}
}

func TestGemfileRubyRuntime(t *testing.T) {
	for _, input := range []string{"ruby '3.2.1' # runtime", `ruby("3.2.1")`, "gem 'rack'\nruby '3.2.1'"} {
		got, err := (gemfileParser{}).Analyze("Gemfile", []byte(input))
		if err != nil {
			t.Fatal(err)
		}
		d := dependencyByName(t, got.Dependencies, "ruby")
		if d.VersionConstraint != "3.2.1" || d.PackageType != "generic" || d.Raw != "ruby@3.2.1" {
			t.Fatal(d)
		}
	}
	if readRubyGemfile([]byte("ruby '3.2.1'"), "Gemfile").hasDependencies {
		t.Fatal("runtime alone should not require a lockfile")
	}
	for _, input := range []string{
		"ruby ENV['RUBY_VERSION']", "ruby file: '.ruby-version'", `ruby "#{version}"`,
		"ruby '3.2' if enabled", "ruby 'not-a-version'", "# ruby '3.2'",
		"text = <<~DOC\nruby '3.2'\nDOC", "=begin\nruby '3.2'\n=end",
		"group :test do\nruby '3.2'\nend", "def example\nruby '3.2'\nend",
	} {
		got, err := (gemfileParser{}).Analyze("Gemfile", []byte(input))
		if err != nil || len(got.Dependencies) != 0 {
			t.Fatal(input, got, err)
		}
	}
}

func TestGemfileParserLegacySourceOptions(t *testing.T) {
	for _, options := range []string{
		`:git => "https://github.com/rails/rails.git", :tag => "v7.1.0"`,
		`git: "https://github.com/rails/rails.git", tag: "v7.1.0"`,
	} {
		result, err := (gemfileParser{}).Analyze("Gemfile", []byte(`source "https://rubygems.org"
gem "rails", "~> 7.1", `+options))
		if err != nil {
			t.Fatal(err)
		}
		d := dependencyByName(t, result.Dependencies, "rails")
		if d.VersionConstraint != "~> 7.1" || d.Raw != "rails@~> 7.1" || d.OriginKind != OriginGit || d.Attributes["source_url"] != "https://github.com/rails/rails.git" || d.Attributes["source_ref"] != "v7.1.0" || d.Attributes["source_ref_kind"] != "tag" {
			t.Fatalf("unexpected git dependency: %+v", d)
		}
	}
	result, err := (gemfileParser{}).Analyze("Gemfile", []byte(`gem "rails", :git => "https://github.com/rails/rails.git"`))
	if err != nil {
		t.Fatal(err)
	}
	d := dependencyByName(t, result.Dependencies, "rails")
	if d.Raw != "rails" || d.VersionConstraint != "" || d.OriginKind != OriginGit {
		t.Fatal(d)
	}
}

func TestGemfileParserSourceBlocksDoNotLeak(t *testing.T) {
	result, err := (gemfileParser{}).Analyze("Gemfile", []byte(`
source "https://rubygems.org"
git "https://github.com/rails/rails.git", tag: "v7.1.0" do
  group :test do
    gem "activesupport"
    gem "override", git: "https://example.test/other.git", branch: "main"
  end
  source "https://private.example/gems" do
    gem "private"
  end
  gem "rails"
end
gem "rack"
`))
	if err != nil {
		t.Fatal(err)
	}
	if result.Analysis.Extraction != ExtractionComplete || len(result.Dependencies) != 5 {
		t.Fatal(result)
	}
	for _, name := range []string{"activesupport", "rails"} {
		d := dependencyByName(t, result.Dependencies, name)
		if d.OriginKind != OriginGit || d.Attributes["source_url"] != "https://github.com/rails/rails.git" || d.Attributes["source_ref"] != "v7.1.0" || d.Attributes["source_ref_kind"] != "tag" {
			t.Fatal(d)
		}
	}
	if d := dependencyByName(t, result.Dependencies, "activesupport"); d.SourceGroup != "test" {
		t.Fatal(d)
	}
	if d := dependencyByName(t, result.Dependencies, "override"); d.Attributes["source_url"] != "https://example.test/other.git" || d.Attributes["source_ref"] != "main" || d.Attributes["source_ref_kind"] != "branch" {
		t.Fatal(d)
	}
	if d := dependencyByName(t, result.Dependencies, "private"); d.OriginKind != OriginRegistry || d.Attributes["source_url"] != "https://private.example/gems" || d.Attributes["source_ref"] != "" {
		t.Fatal(d)
	}
	if d := dependencyByName(t, result.Dependencies, "rack"); d.OriginKind != OriginRegistry || d.Attributes["source_url"] != "https://rubygems.org" || d.Attributes["source_ref"] != "" {
		t.Fatal(d)
	}
}

func TestGemfileGitHubShortRepository(t *testing.T) {
	for _, source := range []string{"rails", "rails/rails", "rails/rails.git"} {
		got, err := (gemfileParser{}).Analyze("Gemfile", []byte(`gem "rails", github: "`+source+`", branch: "main"`))
		if err != nil || len(got.Dependencies) != 1 {
			t.Fatalf("%+v: %v", got, err)
		}
		d := got.Dependencies[0]
		if d.OriginKind != OriginGit || d.Attributes["source_url"] != "https://github.com/rails/rails.git" || d.Attributes["source_ref"] != "main" {
			t.Fatalf("%s: %+v", source, d)
		}
	}
}

func TestGemfileVersionVariables(t *testing.T) {
	tests := []struct {
		name, content, constraint string
		partial                   bool
	}{
		{"literal variable", `version = "~> 3.0"
gem "rack", version`, "~> 3.0", false},
		{"parenthesized variable and literal", `version = '>= 3.0'
gem("rack", version, "< 4.0", require: false)`, ">= 3.0, < 4.0", false},
		{"parenthesized variable", `version = "~> 3.0"
gem("rack", version)`, "~> 3.0", false},
		{"unknown variable", `gem "rack", version`, "", true},
		{"dynamic assignment", `version = ENV.fetch("RACK_VERSION")
gem "rack", version`, "", true},
		{"dynamic reassignment", `version = "~> 3.0"
version = ENV.fetch("RACK_VERSION")
gem "rack", version`, "", true},
		{"interpolation", `version = "~> #{major}.0"
gem "rack", version`, "", true},
		{"dynamic call", `gem "rack", version_for("rack")`, "", true},
		{"conditional assignment", `version = "1" if condition
gem "rack", version`, "", true},
		{"literal with options", `gem "rack", "~> 3.0", git: "https://example.test/gem"`, "~> 3.0", false},
		{"plain unversioned gem", `gem "rack", require: false`, "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := (gemfileParser{}).Analyze("Gemfile", []byte(tt.content))
			if err != nil {
				t.Fatal(err)
			}
			if len(result.Dependencies) != 1 {
				t.Fatalf("result = %+v", result)
			}
			dep := result.Dependencies[0]
			raw := "rack"
			if tt.constraint != "" {
				raw += "@" + tt.constraint
			}
			if dep.VersionConstraint != tt.constraint || dep.Raw != raw {
				t.Fatalf("dependency = %+v", dep)
			}
			if (result.Analysis.Extraction == ExtractionPartial) != tt.partial || (len(result.Diagnostics) > 0) != tt.partial {
				t.Fatalf("result = %+v", result)
			}
		})
	}
}

func TestGemfileComputedNameWithSourceOptions(t *testing.T) {
	result, err := (gemfileParser{}).Analyze("Gemfile", []byte(`gem variable, git: "https://example.test/gem"`))
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Dependencies) != 0 || len(result.Diagnostics) != 1 || result.Analysis.Extraction != ExtractionUnsupported {
		t.Fatalf("result = %+v", result)
	}
	result, err = (gemfileParser{}).Analyze("Gemfile", []byte(`gem "gem:custom", "1.0"`))
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Dependencies) != 1 || result.Dependencies[0].Name != "gem:custom" || result.Dependencies[0].VersionConstraint != "1.0" {
		t.Fatalf("result = %+v", result)
	}
}
