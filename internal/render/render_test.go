package render

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/ferretsecurity/deplens/internal/analyze"
)

func TestHumanRendersDependencySourceStatesInPathOrder(t *testing.T) {
	result := analyze.ScanResult{
		Root: "/tmp/project",
		Sources: []analyze.DependencySourceResult{
			{
				Detector: "js",
				Path:     "web/package.json",
				Form:     analyze.FormManifest,
				Roles:    []analyze.SourceRole{analyze.RoleDeclaration},
				Analysis: analyze.SourceAnalysis{Presence: analyze.PresencePresent, Extraction: analyze.ExtractionUnsupported},
			},
			{
				Detector: "python-requirements",
				Path:     "api/requirements.txt",
				Form:     analyze.FormRequirements,
				Roles:    []analyze.SourceRole{analyze.RoleDeclaration, analyze.RoleConstraint},
				Analysis: analyze.SourceAnalysis{Presence: analyze.PresencePresent, Extraction: analyze.ExtractionComplete},
				Dependencies: []analyze.DependencyReference{
					{Raw: "requests>=2.31", Name: "requests", VersionConstraint: ">=2.31"},
				},
			},
			{
				Detector: "broken-lock",
				Path:     "broken.lock",
				Form:     analyze.FormLockfile,
				Roles:    []analyze.SourceRole{analyze.RoleResolution},
				Analysis: analyze.SourceAnalysis{Presence: analyze.PresenceUnknown, Extraction: analyze.ExtractionFailed},
				Diagnostics: []analyze.Diagnostic{
					{Severity: analyze.DiagnosticError, Code: "source-analysis-failed", Message: "invalid syntax"},
				},
			},
		},
	}

	output := Human(result, HumanOptions{})
	for _, expected := range []string{
		"Found 3 dependency sources:",
		"api/requirements.txt [requirements · 1 dependency]",
		"  - requests >=2.31",
		"broken.lock [lockfile · analysis failed]",
		"  error [source-analysis-failed]: invalid syntax",
		"web/package.json [manifest · references present, not extracted]",
	} {
		if !strings.Contains(output, expected) {
			t.Fatalf("expected output to contain %q, got:\n%s", expected, output)
		}
	}
	if strings.Index(output, "api/requirements.txt") > strings.Index(output, "web/package.json") {
		t.Fatalf("expected path-first ordering, got:\n%s", output)
	}
}

func TestDisplayDependencySpecifiers(t *testing.T) {
	tests := []struct {
		dependency analyze.DependencyReference
		want       string
	}{
		{
			dependency: analyze.DependencyReference{Name: "Example.Library", VersionConstraint: "1.2.3"},
			want:       "Example.Library@1.2.3",
		},
		{
			dependency: analyze.DependencyReference{Name: "web", VersionConstraint: "2.*"},
			want:       "web@2.*",
		},
		{
			dependency: analyze.DependencyReference{PackageType: "pypi", SourceGroup: "tools", Name: "pytest", VersionConstraint: ">=8"},
			want:       "pytest >=8",
		},
		{
			dependency: analyze.DependencyReference{PackageType: "npm", Relationship: analyze.RelationshipDirect, Raw: "node@>= 20", Name: "node", VersionConstraint: ">= 20"},
			want:       "node >=20",
		},
		{
			dependency: analyze.DependencyReference{PackageType: "generic", SourceGroup: "include.project", Raw: "team/ci", Name: "team/ci", VersionConstraint: "release/1"},
			want:       "team/ci@release/1",
		},
		{
			dependency: analyze.DependencyReference{PackageType: "generic", SourceGroup: "features.ghcr.io/devcontainers/features/node:1.version", Raw: "22.10.0", Name: "node", VersionConstraint: "22.10.0"},
			want:       "node@22.10.0",
		},
		{
			dependency: analyze.DependencyReference{PackageType: "github", SourceGroup: "version", Raw: "3.8.6", Name: "scalameta/scalafmt", VersionConstraint: "3.8.6"},
			want:       "scalameta/scalafmt@3.8.6",
		},
		{
			dependency: analyze.DependencyReference{PackageType: "generic", SourceGroup: "jobs.include[0].node_js[0]", Name: "node", VersionConstraint: "stable"},
			want:       "node@stable",
		},
		{
			dependency: analyze.DependencyReference{PackageType: "generic", SourceGroup: "plugins", Name: "git", VersionConstraint: "latest"},
			want:       "git@latest",
		},
		{
			dependency: analyze.DependencyReference{PackageType: "github", Name: "org/check-buildkite-plugin", VersionConstraint: "v1", Attributes: map[string]string{"alias": "org/check"}},
			want:       "org/check-buildkite-plugin@v1",
		},
		{
			dependency: analyze.DependencyReference{PackageType: "generic", SourceGroup: ".node-version", Raw: "20", Name: "node", VersionConstraint: "20"},
			want:       "node@20",
		},
		{
			dependency: analyze.DependencyReference{PackageType: "generic", SourceGroup: "rust-toolchain", Name: "rust", VersionConstraint: "1.90.0"},
			want:       "rust@1.90.0",
		},
		{
			dependency: analyze.DependencyReference{PackageType: "generic", SourceGroup: "rust-toolchain.toml", Name: "rust", VersionConstraint: "nightly-2025-02-01"},
			want:       "rust@nightly-2025-02-01",
		},
		{
			dependency: analyze.DependencyReference{
				PackageType: "docker", Raw: "${DB_IMAGE-redis:7}", Name: "redis", VersionConstraint: "7",
				Attributes: map[string]string{"default_image": "redis:7"},
			},
			want: "redis@7",
		},
		{
			dependency: analyze.DependencyReference{
				PackageType: "docker", Name: "api", VersionConstraint: "2.1",
				Attributes: map[string]string{"default_image": "api:2.1@sha256:abc", "digest": "sha256:abc"},
			},
			want: "api:2.1@sha256:abc",
		},
		{
			dependency: analyze.DependencyReference{
				PackageType: "npm", Raw: "server@npm:@acme/server@^3.2.0", Name: "@acme/server",
				VersionConstraint: "^3.2.0", Relationship: analyze.RelationshipDirect,
			},
			want: "server@npm:@acme/server@^3.2.0",
		},
		{
			dependency: analyze.DependencyReference{
				PackageType: "npm", Raw: "@acme/ui@workspace:^", Name: "@acme/ui",
				VersionConstraint: "^", Relationship: analyze.RelationshipDirect,
			},
			want: "@acme/ui@workspace:^",
		},
		{
			dependency: analyze.DependencyReference{PackageType: "generic", SourceGroup: "module", Raw: "acme/vpc/aws//modules/network", Name: "acme/vpc/aws", VersionConstraint: "~> 2.0"},
			want:       "acme/vpc/aws ~>2.0",
		},
		{
			dependency: analyze.DependencyReference{PackageType: "generic", SourceGroup: "terraform.source", Raw: "tfr:///acme/network/aws?version=1.2.3", Name: "acme/network/aws", VersionConstraint: "1.2.3"},
			want:       "acme/network/aws@1.2.3",
		},
		{
			dependency: analyze.DependencyReference{Raw: "actions/setup-node@v4", Name: "actions/setup-node", VersionConstraint: "v4"},
			want:       "actions/setup-node@v4",
		},
		{
			dependency: analyze.DependencyReference{Raw: "node@22.x", Name: "node", VersionConstraint: "22.x"},
			want:       "node@22.x",
		},
		{
			dependency: analyze.DependencyReference{Raw: "https://code.example.org/team/tools/build@v2", Name: "team/tools/build", VersionConstraint: "v2"},
			want:       "team/tools/build@v2",
		},
		{
			dependency: analyze.DependencyReference{
				PackageType: "generic", Raw: "parcel@2.x", Name: "parcel", VersionConstraint: "2.x",
			},
			want: "parcel@2.x",
		},
		{
			dependency: analyze.DependencyReference{
				PackageType: "npm", Raw: "helper@npm:replacement@1.2.3", Name: "replacement",
				VersionConstraint: "1.2.3", Relationship: analyze.RelationshipInconclusive,
			},
			want: "replacement@1.2.3",
		},
		{
			dependency: analyze.DependencyReference{SourceGroup: "tools", Name: "node", VersionConstraint: "22"},
			want:       "node@22",
		},
		{
			dependency: analyze.DependencyReference{SourceGroup: "tool-versions", Name: "python", VersionConstraint: "3.12"},
			want:       "python@3.12",
		},
		{
			dependency: analyze.DependencyReference{Raw: "requests (>=2)", Name: "requests", VersionConstraint: ">=2"},
			want:       "requests >=2",
		},
		{
			dependency: analyze.DependencyReference{
				PackageType: "pypi", Raw: "requests (>=2)", Name: "requests", VersionConstraint: ">=2",
				Relationship: analyze.RelationshipDirect,
			},
			want: "requests >=2",
		},
		{
			dependency: analyze.DependencyReference{
				PackageType: "pypi", Name: "requests", VersionConstraint: ">=2", Relationship: analyze.RelationshipDirect,
				Attributes: map[string]string{"extras": "socks"},
			},
			want: "requests >=2",
		},
		{
			dependency: analyze.DependencyReference{
				PackageType: "pypi", Raw: "requests", Name: "requests", Version: "2.32.3",
				Relationship: analyze.RelationshipInconclusive, Attributes: map[string]string{"source_url": "https://example.test/requests.whl"},
			},
			want: "requests@2.32.3",
		},
	}
	for _, test := range tests {
		if got := displayDependency(test.dependency); got != test.want {
			t.Errorf("displayDependency(%q) = %q, want %q", test.dependency.Raw, got, test.want)
		}
	}
}

func TestHumanSummarizesPythonDependencies(t *testing.T) {
	rules, err := analyze.LoadDefaultRules()
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name, filename, content string
		want                    []string
	}{
		{
			name: "Pipfile", filename: "Pipfile",
			content: `[packages]
psycopg = {version = "==3.3.6", extras = ["binary", "pool"]}
requests = {version = ">=2", index = "private"}
colorama = {version = "*", sys_platform = "== 'win32'"}
[dev-packages]
pytest = {version = ">=8", markers = "python_version >= '3.10'"}
`,
			want: []string{"psycopg ==3.3.6", "requests >=2", "colorama@*", "pytest >=8"},
		},
		{
			name: "interpreter selectors", filename: ".python-version",
			content: "3.12.5\n3.13t\n",
			want:    []string{"python@3.12.5", "python@3.13t"},
		},
		{
			name: "development tools", filename: "pyproject.toml",
			content: `[tool.uv]
dev-dependencies = ["pytest[testing]>=8; python_version >= '3.10'", "archive @ https://example.test/archive.whl"]
[tool.hatch.envs.test]
dependencies = ["httpx[http2]; sys_platform == 'linux'"]
extra-dependencies = ["local @ {root:uri}/../local"]
[tool.pdm.dev-dependencies]
docs = ["sphinx[docs]>=7; python_version >= '3.10'", "checkout @ git+https://example.test/repo.git@main"]
`,
			want: []string{"pytest >=8", "archive", "httpx", "local", "sphinx >=7", "checkout"},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			if err := os.WriteFile(filepath.Join(root, test.filename), []byte(test.content), 0o600); err != nil {
				t.Fatal(err)
			}
			result, err := analyze.Scan(root, nil, rules)
			if err != nil {
				t.Fatal(err)
			}
			if len(result.Sources) != 1 || len(result.Sources[0].Dependencies) != len(test.want) || result.Sources[0].Analysis.Extraction != analyze.ExtractionComplete {
				t.Fatalf("unexpected scan result: %+v", result)
			}
			output := Human(result, HumanOptions{})
			for _, want := range test.want {
				if !strings.Contains(output, "    - "+want+"\n") {
					t.Errorf("expected dependency %q in output:\n%s", want, output)
				}
			}
		})
	}
}

func TestDisplayMavenDependencyVersions(t *testing.T) {
	for _, tc := range []struct {
		name, raw, resolvedName, constraint, managedBy, want string
	}{
		{"property", "example:processor:${project.version}", "example:processor", "[1.0]", "", "example:processor:1.0"},
		{"coordinate property", "${project.groupId}:lib:${lib.version}", "example:lib", "[2.0]", "", "example:lib:2.0"},
		{"managed", "example:lib", "example:lib", "[2.0]", "pom.xml#dependencyManagement", "example:lib:2.0"},
		{"managed without origin", "example:lib", "example:lib", "[2.0]", "", "example:lib:2.0"},
		{"managed range", "example:lib", "example:lib", "[1,2)", "pom.xml#dependencyManagement", "example:lib:[1,2)"},
		{"literal", "example:lib:1.0", "example:lib", "[1.0]", "", "example:lib:1.0"},
		{"exact literal", "example:lib:[1.0]", "example:lib", "[1.0]", "", "example:lib:[1.0]"},
		{"range", "example:lib:[1,2)", "example:lib", "[1,2)", "", "example:lib:[1,2)"},
		{"unresolved version", "example:lib:${missing}", "example:lib", "${missing}", "", "example:lib:${missing}"},
		{"unresolved coordinate", "${missing}:lib:1", "${missing}:lib", "[1]", "", "${missing}:lib:1"},
		{"version absent", "example:lib", "example:lib", "", "", "example:lib"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dep := analyze.DependencyReference{
				PackageType: "maven", Raw: tc.raw, Name: tc.resolvedName, VersionConstraint: tc.constraint,
				Attributes: map[string]string{"maven_managed_by": tc.managedBy},
			}
			if got := displayDependency(dep); got != tc.want {
				t.Errorf("displayDependency() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestDisplaySBTCoordinates(t *testing.T) {
	for _, tc := range []struct {
		group, raw, version, want string
	}{
		{"libraryDependencies", "org%lib@1", "1", "org:lib:1"},
		{"libraryDependencies", "org%%lib@1", "1", "org:lib:1"},
		{"libraryDependencies", "org%%%lib@1", "1", "org:lib:1"},
		{"addSbtPlugin", "org%lib@1", "1", "org:lib:1"},
		{"addSbtPlugin", `org%lib@sys.props("version")`, "", "org:lib"},
	} {
		dep := analyze.DependencyReference{
			PackageType: "maven", SourceGroup: tc.group, Raw: tc.raw,
			Name: "org:lib", VersionConstraint: tc.version,
		}
		if got := displayDependency(dep); got != tc.want {
			t.Errorf("%s %s rendered as %q, want %q", tc.group, tc.raw, got, tc.want)
		}
	}
}

func TestDisplayDockerDependencyPins(t *testing.T) {
	for _, tc := range []struct {
		name, version, digest, want string
	}{
		{"redis", "7", "sha256:abc123", "redis:7@sha256:abc123"},
		{"redis", "", "sha256:abc123", "redis@sha256:abc123"},
		{"registry.example:5000/team/image", "7", "sha256:abc123", "registry.example:5000/team/image:7@sha256:abc123"},
		{"redis", "7", "", "redis@7"},
		{"redis", "", "", "redis"},
	} {
		dep := analyze.DependencyReference{
			PackageType: "docker", Name: tc.name, Version: tc.version,
			Attributes: map[string]string{"digest": tc.digest},
		}
		if got := displayDependency(dep); got != tc.want {
			t.Errorf("displayDependency(%+v) = %q, want %q", dep, got, tc.want)
		}
	}
}

func TestHumanRendersConflictingLockfileEvidence(t *testing.T) {
	result := analyze.ScanResult{
		Root: "/tmp/project",
		Findings: []analyze.Finding{{
			CheckID:   "javascript-conflicting-lockfiles",
			Severity:  analyze.SeverityMedium,
			Summary:   "JavaScript project has conflicting package-manager lockfiles",
			Subject:   analyze.FindingSubject{ProjectRoot: "."},
			Locations: []analyze.FindingLocation{{Path: "package.json"}, {Path: "package-lock.json"}, {Path: "pnpm-lock.yaml"}},
			Evidence: map[string]string{
				"lockfile_families":     "npm, pnpm",
				"conflicting_lockfiles": "package-lock.json, pnpm-lock.yaml",
			},
			Remediation: "Choose one package manager.",
			Fingerprint: "fingerprint",
		}},
	}
	output := Human(result, HumanOptions{})
	if !strings.Contains(output, "  conflicting: package-lock.json, pnpm-lock.yaml") {
		t.Fatalf("expected conflicting lockfiles in human output, got:\n%s", output)
	}
}

func TestHumanEmptyState(t *testing.T) {
	output := Human(analyze.ScanResult{Root: "/tmp/project"}, HumanOptions{})
	if output != "Root: /tmp/project\nNo dependency sources found.\n" {
		t.Fatalf("unexpected empty state: %q", output)
	}
}

func TestHumanRendersFailedPolicyChecks(t *testing.T) {
	result := analyze.ScanResult{
		Root: "/tmp/project",
		CheckRuns: []analyze.CheckRun{{
			CheckID: "dependency-source-codeowners-missing",
			Subject: analyze.FindingSubject{ProjectRoot: "."},
			Status:  analyze.CheckFailed, ReasonCode: "codeowners-platform-ambiguous",
			Detail: "GitHub and GitLab semantics disagree",
		}},
	}
	output := Human(result, HumanOptions{})
	for _, expected := range []string{
		"No dependency sources found.",
		"Found 1 failed policy check:",
		". [failed] dependency-source-codeowners-missing",
		"reason: codeowners-platform-ambiguous",
		"detail: GitHub and GitLab semantics disagree",
	} {
		if !strings.Contains(output, expected) {
			t.Fatalf("expected output to contain %q, got:\n%s", expected, output)
		}
	}
}

func TestHumanFiltersAbsentSourcesByDefault(t *testing.T) {
	result := analyze.ScanResult{
		Root: "/tmp/project",
		Sources: []analyze.DependencySourceResult{{
			Detector: "empty", Path: "empty.toml", Form: analyze.FormManifest,
			Roles:    []analyze.SourceRole{analyze.RoleDeclaration},
			Analysis: analyze.SourceAnalysis{Presence: analyze.PresenceAbsent, Extraction: analyze.ExtractionComplete},
		}},
	}
	if output := Human(result, HumanOptions{}); strings.Contains(output, "empty.toml [") {
		t.Fatalf("expected absent source to be hidden, got:\n%s", output)
	}
	output := Human(result, HumanOptions{ShowWithoutDependencies: true})
	if !strings.Contains(output, "empty.toml [manifest · no dependency references]") {
		t.Fatalf("expected absent source to be shown, got:\n%s", output)
	}
}

func TestHumanGroupsDependenciesBySourceGroup(t *testing.T) {
	result := analyze.ScanResult{
		Root: "/tmp/project",
		Sources: []analyze.DependencySourceResult{{
			Detector: "python-pyproject", Path: "pyproject.toml", Form: analyze.FormManifest,
			Roles:    []analyze.SourceRole{analyze.RoleDeclaration},
			Analysis: analyze.SourceAnalysis{Presence: analyze.PresencePresent, Extraction: analyze.ExtractionComplete},
			Dependencies: []analyze.DependencyReference{
				{Raw: "build>=1.2"},
				{Raw: "pytest>=8", SourceGroup: "project.optional-dependencies.dev"},
			},
		}},
	}
	output := Human(result, HumanOptions{})
	for _, expected := range []string{"  [default group]", "    - build>=1.2", "  project.optional-dependencies.dev:", "    - pytest>=8"} {
		if !strings.Contains(output, expected) {
			t.Fatalf("expected output to contain %q, got:\n%s", expected, output)
		}
	}
}

func TestJSONUsesDependencySourceSchema(t *testing.T) {
	result := analyze.ScanResult{
		Root: "/tmp/project",
		Sources: []analyze.DependencySourceResult{{
			Detector: "js-yarn", Path: "yarn.lock", Form: analyze.FormLockfile,
			Roles:    []analyze.SourceRole{analyze.RoleResolution, analyze.RoleIntegrity},
			Analysis: analyze.SourceAnalysis{Presence: analyze.PresencePresent, Extraction: analyze.ExtractionComplete},
			Dependencies: []analyze.DependencyReference{{
				PackageType: "npm", Raw: "react@18.3.1", Name: "react", Version: "18.3.1",
				VersionConstraint: "^18", SourceGroup: "dependencies", OriginKind: "registry",
				Attributes: map[string]string{"specifier": "^18"},
			}},
		}},
	}
	output, err := JSON(result)
	if err != nil {
		t.Fatalf("JSON failed: %v", err)
	}
	var payload map[string]any
	if err := json.Unmarshal(output, &payload); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if payload["schema_version"] != float64(1) {
		t.Fatalf("unexpected schema version: %#v", payload["schema_version"])
	}
	for _, key := range []string{"check_runs", "findings"} {
		values, ok := payload[key].([]any)
		if !ok || len(values) != 0 {
			t.Fatalf("expected empty %s array, got %#v", key, payload[key])
		}
	}
	sources, ok := payload["sources"].([]any)
	if !ok || len(sources) != 1 {
		t.Fatalf("unexpected sources: %#v", payload["sources"])
	}
	source := sources[0].(map[string]any)
	for _, key := range []string{"detector", "path", "form", "roles", "analysis", "dependencies"} {
		if _, exists := source[key]; !exists {
			t.Fatalf("missing source key %q in %#v", key, source)
		}
	}
	dependency := source["dependencies"].([]any)[0].(map[string]any)
	for _, key := range []string{"package_type", "raw", "name", "version", "version_constraint", "source_group", "origin_kind", "attributes"} {
		if _, exists := dependency[key]; !exists {
			t.Fatalf("missing dependency key %q in %#v", key, dependency)
		}
	}
	for _, removed := range []string{"manifests", "resolved_version"} {
		if _, exists := payload[removed]; exists {
			t.Fatalf("removed key %q is present in %#v", removed, payload)
		}
	}
	for _, removed := range []string{"type", "has_dependencies", "warnings"} {
		if _, exists := source[removed]; exists {
			t.Fatalf("removed source key %q is present in %#v", removed, source)
		}
	}
	for _, removed := range []string{"type", "constraint", "section", "source", "extras", "resolved_version"} {
		if _, exists := dependency[removed]; exists {
			t.Fatalf("removed dependency key %q is present in %#v", removed, dependency)
		}
	}
}

func TestJSONUsesEmptyArrayForNoSources(t *testing.T) {
	output, err := JSON(analyze.ScanResult{Root: "/tmp/project"})
	if err != nil {
		t.Fatalf("JSON failed: %v", err)
	}
	if !strings.Contains(string(output), `"sources": []`) {
		t.Fatalf("expected empty sources array, got %s", output)
	}
	for _, expected := range []string{`"schema_version": 1`, `"check_runs": []`, `"findings": []`} {
		if !strings.Contains(string(output), expected) {
			t.Fatalf("expected %q, got %s", expected, output)
		}
	}
}

func TestJSONUsesProjectRootAsFindingSubject(t *testing.T) {
	output, err := JSON(analyze.ScanResult{Findings: []analyze.Finding{{
		CheckID: "check", Subject: analyze.FindingSubject{ProjectRoot: "apps/web"},
		Locations: []analyze.FindingLocation{{Path: "apps/web/package.json"}},
	}}})
	if err != nil {
		t.Fatalf("JSON failed: %v", err)
	}
	var payload struct {
		Findings []struct {
			Subject map[string]any `json:"subject"`
		} `json:"findings"`
	}
	if err := json.Unmarshal(output, &payload); err != nil {
		t.Fatalf("decode JSON: %v", err)
	}
	if len(payload.Findings) != 1 || len(payload.Findings[0].Subject) != 1 || payload.Findings[0].Subject["project_root"] != "apps/web" {
		t.Fatalf("unexpected finding subject: %s", output)
	}
}

func TestHumanRendersFindings(t *testing.T) {
	result := analyze.ScanResult{
		Root: "/tmp/project",
		Sources: []analyze.DependencySourceResult{{
			Detector: "js", Path: "package.json", Form: analyze.FormManifest,
			Roles:    []analyze.SourceRole{analyze.RoleDeclaration},
			Analysis: analyze.SourceAnalysis{Presence: analyze.PresencePresent, Extraction: analyze.ExtractionUnsupported},
		}},
		Findings: []analyze.Finding{{
			CheckID: "javascript-npm-lockfile-missing", Severity: analyze.SeverityMedium,
			Summary:     "npm project has dependencies but no npm lockfile",
			Subject:     analyze.FindingSubject{ProjectRoot: "."},
			Locations:   []analyze.FindingLocation{{Path: "package.json"}},
			Evidence:    map[string]string{"expected_lockfile": "package-lock.json"},
			Remediation: "Run `npm install` and commit the generated lockfile.",
		}},
	}
	output := Human(result, HumanOptions{})
	for _, expected := range []string{
		"Found 1 policy finding:",
		"package.json [medium] npm project has dependencies but no npm lockfile",
		"check: javascript-npm-lockfile-missing",
		"expected: package-lock.json",
		"remediation: Run `npm install` and commit the generated lockfile.",
	} {
		if !strings.Contains(output, expected) {
			t.Fatalf("expected output to contain %q, got:\n%s", expected, output)
		}
	}
}

func TestJSONDoesNotEscapeHTMLSensitiveCharacters(t *testing.T) {
	result := analyze.ScanResult{Root: "/tmp/project", Sources: []analyze.DependencySourceResult{{
		Detector: "requirements", Path: "requirements.txt", Form: analyze.FormRequirements,
		Roles:        []analyze.SourceRole{analyze.RoleDeclaration},
		Analysis:     analyze.SourceAnalysis{Presence: analyze.PresencePresent, Extraction: analyze.ExtractionComplete},
		Dependencies: []analyze.DependencyReference{{Raw: "requests>=2.31"}},
	}}}
	output, err := JSON(result)
	if err != nil {
		t.Fatalf("JSON failed: %v", err)
	}
	if strings.Contains(string(output), `\u003e`) || !strings.Contains(string(output), `"raw": "requests>=2.31"`) {
		t.Fatalf("unexpected escaping: %s", output)
	}
}

func TestProjectOnlySourceIsVisible(t *testing.T) {
	result := analyze.ScanResult{Sources: []analyze.DependencySourceResult{{
		Path: "uv.lock", Form: analyze.FormLockfile,
		Analysis: analyze.SourceAnalysis{Presence: analyze.PresenceAbsent, Extraction: analyze.ExtractionComplete},
		Projects: []analyze.ProjectIdentity{{Name: "app", Version: "1.0", Kind: "editable", Path: "."}},
	}}}
	if got := Human(result, HumanOptions{}); !strings.Contains(got, "uv.lock [lockfile · no dependency references]\n  project: app@1.0\n") {
		t.Fatalf("unexpected text: %s", got)
	}
	data, err := JSON(result)
	if err != nil {
		t.Fatal(err)
	}
	var out struct {
		Sources []struct {
			Projects     []analyze.ProjectIdentity `json:"projects"`
			Dependencies json.RawMessage           `json:"dependencies"`
		} `json:"sources"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Sources) != 1 || len(out.Sources[0].Projects) != 1 || out.Sources[0].Projects[0] != result.Sources[0].Projects[0] || out.Sources[0].Dependencies != nil {
		t.Fatalf("unexpected JSON: %s", data)
	}
}

func TestDisplayToolConstraints(t *testing.T) {
	for _, d := range []analyze.DependencyReference{
		{Name: "unity-editor", PackageType: "generic", SourceGroup: "m_EditorVersion", VersionConstraint: "2022.3.11f1"},
		{Name: "flutter/flutter", PackageType: "github", SourceGroup: "flutterSdkVersion", VersionConstraint: "master"},
		{Name: "flutter/flutter", PackageType: "github", SourceGroup: "flutter", VersionConstraint: "3.41.9"},
	} {
		if got := displayDependency(d); got != d.Name+"@"+d.VersionConstraint {
			t.Errorf("displayed %q for %+v", got, d)
		}
	}
}

func TestHumanAndJSONShowLinkPathOnlyForLinkedSources(t *testing.T) {
	result := analyze.ScanResult{Root: "/repo", Sources: []analyze.DependencySourceResult{
		{Path: "ci/reqs/dev.txt", LinkPath: "requirements/dev.txt", Projects: []analyze.ProjectIdentity{{Name: "app", Version: "1"}}},
		{Path: "requirements.txt"},
	}}

	human := Human(result, HumanOptions{ShowWithoutDependencies: true})
	if !regexp.MustCompile(`\nci/reqs/dev\.txt [^\n]*\n  linked as: requirements/dev\.txt\n  project: app@1\n`).MatchString(human) || strings.Count(human, "linked as:") != 1 {
		t.Errorf("unexpected text output:\n%s", human)
	}

	output, err := JSON(result)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(output), `"path": "ci/reqs/dev.txt",`) || !strings.Contains(string(output), `"link_path": "requirements/dev.txt"`) || strings.Count(string(output), "link_path") != 1 {
		t.Errorf("unexpected JSON output:\n%s", output)
	}
}
