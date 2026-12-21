package analyze

import (
	"path/filepath"
	"slices"
	"testing"
)

func TestMissingLockfileDefaultChecks(t *testing.T) {
	ruleset := mustLoadDefaultRules(t)
	tests := []struct {
		fixture string
		checkID CheckID
		path    string
	}{
		{fixture: "npm-missing", checkID: "javascript-npm-lockfile-missing", path: "package.json"},
		{fixture: "pnpm-missing", checkID: "javascript-pnpm-lockfile-missing", path: "package.json"},
		{fixture: "yarn-missing", checkID: "javascript-yarn-lockfile-missing", path: "package.json"},
		{fixture: "yarn-config-missing", checkID: "javascript-yarn-lockfile-missing", path: "package.json"},
		{fixture: "uv-missing", checkID: "python-uv-lockfile-missing", path: "pyproject.toml"},
		{fixture: "cargo-missing", checkID: "rust-cargo-lockfile-missing-for-application", path: "Cargo.toml"},
		{fixture: "go-sum-missing", checkID: "go-sum-missing", path: "go.mod"},
		{fixture: "composer-lock-missing", checkID: "php-composer-lockfile-missing-for-application", path: "composer.json"},
		{fixture: "gemfile-lock-missing", checkID: "ruby-gemfile-lockfile-missing-for-application", path: "Gemfile"},
	}
	for _, test := range tests {
		t.Run(test.fixture, func(t *testing.T) {
			result, err := Scan(filepath.Join("..", "..", "testdata", "findings", test.fixture), nil, ruleset)
			if err != nil {
				t.Fatalf("Scan failed: %v", err)
			}
			findings := findingsForCheck(result.Findings, test.checkID)
			if len(findings) != 1 {
				t.Fatalf("expected one %s finding, got %#v", test.checkID, result.Findings)
			}
			finding := findings[0]
			if finding.CheckID != test.checkID || len(finding.Locations) != 1 || finding.Locations[0].Path != test.path || finding.Fingerprint == "" {
				t.Fatalf("unexpected finding: %#v", finding)
			}
			if !slices.ContainsFunc(result.CheckRuns, func(run CheckRun) bool {
				return run.CheckID == test.checkID && run.Status == CheckCompleted
			}) {
				t.Fatalf("unexpected check runs: %#v", result.CheckRuns)
			}
		})
	}
}

func TestMissingLockfileChecksDoNotFlagSatisfiedOrDependencyFreeProjects(t *testing.T) {
	ruleset := mustLoadDefaultRules(t)
	for _, fixture := range []string{"npm-present", "dependency-free"} {
		t.Run(fixture, func(t *testing.T) {
			result, err := Scan(filepath.Join("..", "..", "testdata", "findings", fixture), nil, ruleset)
			if err != nil {
				t.Fatalf("Scan failed: %v", err)
			}
			if findings := findingsWithoutCheck(result.Findings, "dependency-source-codeowners-missing"); len(findings) != 0 {
				t.Fatalf("expected no missing-lockfile findings, got %#v", findings)
			}
		})
	}
}

func TestCargoMissingLockfileCheckIncludesTargetDependencies(t *testing.T) {
	for _, group := range []string{"dependencies", "dev-dependencies", "build-dependencies"} {
		t.Run(group, func(t *testing.T) {
			root := t.TempDir()
			mustWriteFile(t, filepath.Join(root, "Cargo.toml"), "[package]\nname = 'target-app'\nversion = '0.1.0'\n[target.'cfg(unix)'."+group+"]\nlibc = '0.2'\n")
			mustWriteFile(t, filepath.Join(root, "src", "main.rs"), "fn main() {}\n")
			result, err := Scan(root, nil, mustLoadDefaultRules(t))
			if err != nil {
				t.Fatalf("Scan: %v", err)
			}
			dependencies := dependenciesForSource(t, result, "Cargo.toml")
			if len(dependencies) != 1 || dependencies[0].Name != "libc" || dependencies[0].VersionConstraint != "0.2" ||
				dependencies[0].SourceGroup != "target.cfg(unix)."+group || dependencies[0].Attributes["target"] != "cfg(unix)" {
				t.Fatalf("unexpected target dependency: %+v", dependencies)
			}
			findings := findingsForCheck(result.Findings, "rust-cargo-lockfile-missing-for-application")
			if len(findings) != 1 || len(findings[0].Locations) != 1 || findings[0].Locations[0].Path != "Cargo.toml" {
				t.Fatalf("expected missing Cargo.lock finding, got %+v", findings)
			}
		})
	}
}

func TestCargoMissingLockfileCheckSkipsLibrary(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "findings", "cargo-library"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	if findings := findingsForCheck(result.Findings, "rust-cargo-lockfile-missing-for-application"); len(findings) != 0 {
		t.Fatalf("expected no Cargo finding, got %#v", findings)
	}
	runs := filterCheckRuns(result.CheckRuns, "rust-cargo-lockfile-missing-for-application")
	if len(runs) != 1 || runs[0].Status != CheckSkipped || runs[0].ReasonCode != "project-role-unknown" {
		t.Fatalf("expected role skip, got %#v", runs)
	}
}

func TestMissingLockfileChecksSkipAmbiguousManager(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "findings", "ambiguous-js"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	if findings := findingsWithoutCheck(result.Findings, "dependency-source-codeowners-missing"); len(findings) != 0 {
		t.Fatalf("expected no missing-lockfile findings, got %#v", findings)
	}
	if !slices.ContainsFunc(result.CheckRuns, func(run CheckRun) bool {
		return run.CheckID == "javascript-pnpm-lockfile-missing" && run.Status == CheckSkipped && run.ReasonCode == "ambiguous-package-manager"
	}) {
		t.Fatalf("expected ambiguous manager skip, got %#v", result.CheckRuns)
	}
}

func TestConflictingJavaScriptLockfilesCheckReportsDifferentFamilies(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "findings", "js-conflicting-lockfiles"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	findings := findingsForCheck(result.Findings, "javascript-conflicting-lockfiles")
	if len(findings) != 1 {
		t.Fatalf("expected one conflict finding, got %#v", result.Findings)
	}
	finding := findings[0]
	if finding.CheckID != "javascript-conflicting-lockfiles" || finding.Subject.ProjectRoot != "." {
		t.Fatalf("unexpected finding: %#v", finding)
	}
	wantLocations := []FindingLocation{{Path: "package.json"}, {Path: "package-lock.json"}, {Path: "pnpm-lock.yaml"}}
	if !slices.Equal(finding.Locations, wantLocations) {
		t.Fatalf("locations: got %#v want %#v", finding.Locations, wantLocations)
	}
	if finding.Evidence["lockfile_families"] != "npm, pnpm" || finding.Evidence["conflicting_lockfiles"] != "package-lock.json, pnpm-lock.yaml" {
		t.Fatalf("unexpected evidence: %#v", finding.Evidence)
	}
	if finding.Fingerprint == "" {
		t.Fatal("expected stable finding fingerprint")
	}
	if !slices.ContainsFunc(result.CheckRuns, func(run CheckRun) bool {
		return run.CheckID == "javascript-conflicting-lockfiles" && run.Status == CheckCompleted
	}) {
		t.Fatalf("expected completed check run, got %#v", result.CheckRuns)
	}
}

func TestConflictingJavaScriptLockfilesCheckTreatsNPMFilesAsOneFamily(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "findings", "js-same-family-lockfiles"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	if slices.ContainsFunc(result.Findings, func(finding Finding) bool {
		return finding.CheckID == "javascript-conflicting-lockfiles"
	}) {
		t.Fatalf("expected package-lock.json and npm-shrinkwrap.json to be one family, got %#v", result.Findings)
	}
}

func TestConflictingJavaScriptLockfilesCheckUsesWorkspaceOwner(t *testing.T) {
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "package.json"), `{"name":"workspace","workspaces":["packages/*"]}`)
	mustWriteFile(t, filepath.Join(root, "package-lock.json"), `{"name":"workspace","lockfileVersion":3,"packages":{}}`)
	mustWriteFile(t, filepath.Join(root, "pnpm-lock.yaml"), "lockfileVersion: '9.0'\nimporters: {}\n")
	mustWriteFile(t, filepath.Join(root, "packages", "app", "package.json"), `{"name":"app","dependencies":{"left-pad":"1.3.0"}}`)

	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	findings := findingsForCheck(result.Findings, "javascript-conflicting-lockfiles")
	if len(findings) != 1 || findings[0].Subject.ProjectRoot != "." {
		t.Fatalf("expected one workspace-root conflict, got %#v", result.Findings)
	}
}

func TestMissingLockfileChecksReportFailedRunsForMalformedManifest(t *testing.T) {
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "package.json"), `{"private":`)
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	if findings := findingsWithoutCheck(result.Findings, "dependency-source-codeowners-missing"); len(findings) != 0 {
		t.Fatalf("expected no lockfile findings, got %#v", findings)
	}
	failed := slices.DeleteFunc(slices.Clone(result.CheckRuns), func(run CheckRun) bool {
		return run.ReasonCode != "source-analysis-failed"
	})
	if len(failed) != 4 {
		t.Fatalf("expected one failed run for each JavaScript check, got %#v", failed)
	}
	for _, run := range failed {
		if run.Status != CheckFailed || run.ReasonCode != "source-analysis-failed" {
			t.Fatalf("unexpected failed run: %#v", run)
		}
	}
}

func TestMissingLockfileCheckUsesWorkspaceOwner(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "findings", "pnpm-workspace"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	findings := findingsForCheck(result.Findings, "javascript-pnpm-lockfile-missing")
	if len(findings) != 1 {
		t.Fatalf("expected one pnpm finding, got %#v", result.Findings)
	}
	finding := findings[0]
	if finding.CheckID != "javascript-pnpm-lockfile-missing" || finding.Subject.ProjectRoot != "." || len(finding.Locations) != 1 || finding.Locations[0].Path != "package.json" {
		t.Fatalf("expected workspace-root finding, got %#v", finding)
	}
}

func TestMissingLockfileChecksUseUVAndCargoWorkspaceOwners(t *testing.T) {
	tests := []struct {
		fixture string
		checkID CheckID
	}{
		{fixture: "uv-workspace", checkID: "python-uv-lockfile-missing"},
		{fixture: "cargo-workspace", checkID: "rust-cargo-lockfile-missing-for-application"},
	}
	for _, test := range tests {
		t.Run(test.fixture, func(t *testing.T) {
			result, err := Scan(filepath.Join("..", "..", "testdata", "findings", test.fixture), nil, mustLoadDefaultRules(t))
			if err != nil {
				t.Fatalf("Scan failed: %v", err)
			}
			findings := findingsForCheck(result.Findings, test.checkID)
			if len(findings) != 1 || findings[0].Subject.ProjectRoot != "." {
				t.Fatalf("expected one workspace-root finding, got %#v", result.Findings)
			}
			if test.fixture == "uv-workspace" && slices.ContainsFunc(result.Sources, func(source DependencySourceResult) bool {
				return source.Path == "pyproject.toml"
			}) {
				t.Fatalf("dependency-free workspace root must remain a policy input, not a dependency source: %#v", result.Sources)
			}
		})
	}
}

func TestCargoLockfileCheckUsesSameWorkspaceOwnersAsMapping(t *testing.T) {
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "Cargo.toml"), "[workspace]\nmembers = ['./crates/*/']\nexclude = ['./crates/excluded/']\n")
	mustWriteFile(t, filepath.Join(root, "Cargo.lock"), "version = 3\n")
	projects := []struct {
		dir       string
		workspace string
		lockfiles []string
	}{
		{dir: "crates/member", lockfiles: []string{"Cargo.lock"}},
		{dir: "crates/excluded"},
		{dir: "crates/nested", workspace: "\n[workspace]\n"},
	}
	for _, project := range projects {
		manifest := "[package]\nname = 'app'\nversion = '1.0.0'\n[dependencies]\nserde = '1'\n" + project.workspace
		mustWriteFile(t, filepath.Join(root, project.dir, "Cargo.toml"), manifest)
		mustWriteFile(t, filepath.Join(root, project.dir, "src", "main.rs"), "fn main() {}\n")
	}

	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	for _, project := range projects {
		manifest := project.dir + "/Cargo.toml"
		index := slices.IndexFunc(result.Sources, func(source DependencySourceResult) bool {
			return source.Path == manifest
		})
		if index < 0 {
			t.Fatalf("manifest not scanned: %s", manifest)
		}
		if got := result.Sources[index].Lockfiles; !slices.Equal(got, project.lockfiles) {
			t.Errorf("%s lockfiles = %v, want %v", manifest, got, project.lockfiles)
		}
	}
	findings := findingsForCheck(result.Findings, "rust-cargo-lockfile-missing-for-application")
	var roots []string
	for _, finding := range findings {
		roots = append(roots, finding.Subject.ProjectRoot)
	}
	if want := []string{"crates/excluded", "crates/nested"}; !slices.Equal(roots, want) {
		t.Fatalf("missing Cargo.lock findings at %v, want %v", roots, want)
	}
}

func TestUnrelatedAncestorLockfileDoesNotSatisfyNestedProject(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "findings", "unrelated-ancestor-lock"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	findings := findingsForCheck(result.Findings, "javascript-pnpm-lockfile-missing")
	if len(findings) != 1 || findings[0].Subject.ProjectRoot != "nested" || len(findings[0].Locations) != 1 || findings[0].Locations[0].Path != "nested/package.json" {
		t.Fatalf("expected nested-project finding, got %#v", result.Findings)
	}
}

func TestUVCheckReportsMissingLockfileForExcludedProject(t *testing.T) {
	root := t.TempDir()
	const manifest = "libs/demo/pyproject.toml"
	const unmanaged = "libs/unmanaged/pyproject.toml"
	mustWriteFile(t, filepath.Join(root, "pyproject.toml"), "[tool.uv.workspace]\nmembers = ['libs/**']\nexclude = ['./libs/demo/']\n")
	mustWriteFile(t, filepath.Join(root, "uv.lock"), "version = 1\n")
	mustWriteFile(t, filepath.Join(root, manifest), "[project]\ndependencies = ['widget>=1']\n[tool.uv]\nmanaged = true\n")
	mustWriteFile(t, filepath.Join(root, unmanaged), "[project]\ndependencies = ['widget>=1']\n[tool.uv]\nmanaged = false\n")

	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{manifest, unmanaged} {
		index := slices.IndexFunc(result.Sources, func(source DependencySourceResult) bool { return source.Path == path })
		if index < 0 || result.Sources[index].Lockfiles == nil || len(result.Sources[index].Lockfiles) != 0 {
			t.Fatalf("expected %s without a candidate lockfile, got %+v", path, result.Sources)
		}
	}
	const checkID = "python-uv-lockfile-missing"
	for _, run := range result.CheckRuns {
		if run.CheckID == checkID && run.Subject.ProjectRoot != "libs/demo" {
			t.Errorf("unexpected uv check run: %+v", run)
		}
	}
	findings := findingsForCheck(result.Findings, checkID)
	if len(findings) != 1 || findings[0].Subject.ProjectRoot != "libs/demo" || !slices.Equal(findings[0].Locations, []FindingLocation{{Path: manifest}}) {
		t.Fatalf("expected a missing-lockfile finding for libs/demo, got %+v (check runs: %+v)", findings, result.CheckRuns)
	}
}

func TestUVCheckNormalizesWorkspaceMemberPatterns(t *testing.T) {
	for _, pattern := range []string{"./libs/*", "libs/demo/"} {
		t.Run(pattern, func(t *testing.T) {
			root := t.TempDir()
			const manifest = "libs/demo/pyproject.toml"
			const checkID = "python-uv-lockfile-missing"
			mustWriteFile(t, filepath.Join(root, "pyproject.toml"), "[tool.uv.workspace]\nmembers = ['"+pattern+"']\n")
			mustWriteFile(t, filepath.Join(root, "uv.lock"), "version = 1\n")
			mustWriteFile(t, filepath.Join(root, manifest), "[project]\ndependencies = ['widget>=1']\n[tool.uv]\nmanaged = true\n")
			result, err := Scan(root, nil, mustLoadDefaultRules(t))
			if err != nil {
				t.Fatal(err)
			}
			index := slices.IndexFunc(result.Sources, func(source DependencySourceResult) bool { return source.Path == manifest })
			if index < 0 || !slices.Equal(result.Sources[index].Lockfiles, []string{"uv.lock"}) {
				t.Errorf("expected the root uv.lock for %s, got %+v", manifest, result.Sources)
			}
			if findings := findingsForCheck(result.Findings, checkID); len(findings) != 0 {
				t.Errorf("unexpected missing-lockfile findings: %+v", findings)
			}
			wantRun := CheckRun{CheckID: checkID, Subject: FindingSubject{ProjectRoot: "."}, Status: CheckCompleted}
			if !slices.Contains(result.CheckRuns, wantRun) {
				t.Errorf("expected completed uv check at the root, got %+v", result.CheckRuns)
			}
		})
	}
}

func TestUVCheckUsesExactTOMLKeys(t *testing.T) {
	const checkID = "python-uv-lockfile-missing"
	tests := []struct {
		name         string
		config       string
		wantFindings int
		wantStatus   CheckRunStatus
	}{
		{name: "uppercase table", config: "[tool.UV]\nmanaged = true\n"},
		{name: "distinct tables", config: "[tool.uv]\nmanaged = true\n[tool.UV]\nmanaged = false\n", wantFindings: 1, wantStatus: CheckCompleted},
		{name: "uppercase managed key", config: "[tool.uv]\nManaged = false\n", wantFindings: 1, wantStatus: CheckCompleted},
		{name: "malformed workspace pattern", config: "[tool.uv.workspace]\nmembers = [42]\n", wantStatus: CheckFailed},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			mustWriteFile(t, filepath.Join(root, "pyproject.toml"), "[project]\ndependencies = ['widget>=1']\n"+test.config)
			result, err := Scan(root, nil, mustLoadDefaultRules(t))
			if err != nil {
				t.Fatal(err)
			}
			if findings := findingsForCheck(result.Findings, checkID); len(findings) != test.wantFindings {
				t.Fatalf("expected %d uv findings, got %+v", test.wantFindings, findings)
			}
			var statuses []CheckRunStatus
			for _, run := range result.CheckRuns {
				if run.CheckID == checkID {
					statuses = append(statuses, run.Status)
				}
			}
			var wantStatuses []CheckRunStatus
			if test.wantStatus != "" {
				wantStatuses = []CheckRunStatus{test.wantStatus}
			}
			if !slices.Equal(statuses, wantStatuses) {
				t.Errorf("expected uv check statuses %v, got %v", wantStatuses, statuses)
			}
		})
	}
}

func TestFindingFingerprintDoesNotDependOnSummary(t *testing.T) {
	subject := projectSubject("apps/web")
	first := newMissingLockfileFinding(check{ID: "check", Summary: "first", Severity: SeverityMedium}, subject, "apps/web/package.json", "npm", "package-lock.json")
	second := newMissingLockfileFinding(check{ID: "check", Summary: "changed", Severity: SeverityHigh}, subject, "apps/web/alternate.json", "npm", "package-lock.json")
	if first.Fingerprint != second.Fingerprint {
		t.Fatalf("fingerprint changed with presentation fields: %q != %q", first.Fingerprint, second.Fingerprint)
	}
}

func TestJavaScriptMissingLockfileCheckDoesNotRequirePrivatePackage(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "findings", "npm-missing"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	if findings := findingsForCheck(result.Findings, "javascript-npm-lockfile-missing"); len(findings) != 1 {
		t.Fatalf("expected public npm project finding, got %#v", result.Findings)
	}
}

func TestUVCheckParsesPyprojectPolicyInputWithoutRecognizedSource(t *testing.T) {
	ruleset, err := loadRules("checks.yaml", []byte(`
rules:
  - id: unrelated
    form: other
    roles: [inventory]
    filename-regex: '^unrelated$'
checks:
  - id: python-uv-lockfile-missing
    summary: uv project has dependencies but no uv lockfile
    severity: medium
    evaluator:
      type: uv-lockfile-missing
    remediation: Run uv lock.
`))
	if err != nil {
		t.Fatalf("loadRules failed: %v", err)
	}
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "pyproject.toml"), "[project]\ndependencies = [\"httpx\"]\n[tool.uv]\n")
	result, err := Scan(root, nil, ruleset)
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	if len(result.Sources) != 0 {
		t.Fatalf("expected no recognized dependency sources, got %#v", result.Sources)
	}
	if len(result.Findings) != 1 || result.Findings[0].Subject.ProjectRoot != "." || result.Findings[0].Locations[0].Path != "pyproject.toml" {
		t.Fatalf("expected uv finding from policy input, got %#v", result.Findings)
	}
}

func TestGoSumCheckHandlesLocalReplacementsAndNestedModules(t *testing.T) {
	ruleset := mustLoadDefaultRules(t)

	t.Run("local dependencies only", func(t *testing.T) {
		root := t.TempDir()
		mustWriteFile(t, filepath.Join(root, "go.mod"), "module example.com/app\n\ngo 1.25.0\n\nrequire example.com/local v0.0.0\n\nreplace example.com/local => ../local\n")
		result, err := Scan(root, nil, ruleset)
		if err != nil {
			t.Fatalf("Scan failed: %v", err)
		}
		findings := findingsForCheck(result.Findings, "go-sum-missing")
		runs := filterCheckRuns(result.CheckRuns, "go-sum-missing")
		if len(findings) != 0 || len(runs) != 1 || runs[0].Status != CheckSkipped || runs[0].ReasonCode != "local-dependencies-only" {
			t.Fatalf("expected local-only skip, got findings=%#v runs=%#v", findings, runs)
		}
	})

	t.Run("external dependency remains eligible", func(t *testing.T) {
		root := t.TempDir()
		mustWriteFile(t, filepath.Join(root, "go.mod"), "module example.com/app\n\ngo 1.25.0\n\nrequire (\n\texample.com/local v0.0.0\n\tgithub.com/google/uuid v1.6.0\n)\n\nreplace example.com/local => ../local\n")
		result, err := Scan(root, nil, ruleset)
		if err != nil {
			t.Fatalf("Scan failed: %v", err)
		}
		if findings := findingsForCheck(result.Findings, "go-sum-missing"); len(findings) != 1 {
			t.Fatalf("expected go.sum finding, got %#v", result.Findings)
		}
	})

	t.Run("ancestor checksum does not satisfy nested module", func(t *testing.T) {
		root := t.TempDir()
		mustWriteFile(t, filepath.Join(root, "go.sum"), "github.com/google/uuid v1.6.0 h1:checksum\n")
		mustWriteFile(t, filepath.Join(root, "nested", "go.mod"), "module example.com/nested\n\ngo 1.25.0\n\nrequire github.com/google/uuid v1.6.0\n")
		result, err := Scan(root, nil, ruleset)
		if err != nil {
			t.Fatalf("Scan failed: %v", err)
		}
		findings := findingsForCheck(result.Findings, "go-sum-missing")
		if len(findings) != 1 || findings[0].Subject.ProjectRoot != "nested" || findings[0].Locations[0].Path != "nested/go.mod" {
			t.Fatalf("expected nested finding, got %#v", result.Findings)
		}
	})

	t.Run("malformed module", func(t *testing.T) {
		root := t.TempDir()
		mustWriteFile(t, filepath.Join(root, "go.mod"), "module\n")
		result, err := Scan(root, nil, ruleset)
		if err != nil {
			t.Fatalf("Scan failed: %v", err)
		}
		runs := filterCheckRuns(result.CheckRuns, "go-sum-missing")
		findings := findingsForCheck(result.Findings, "go-sum-missing")
		if len(findings) != 0 || len(runs) != 1 || runs[0].Status != CheckFailed || runs[0].ReasonCode != "source-analysis-failed" {
			t.Fatalf("expected failed Go check without a finding, got findings=%#v runs=%#v", findings, runs)
		}
	})
}

func TestComposerLockfileCheckClassifiesApplicationsConservatively(t *testing.T) {
	ruleset := mustLoadDefaultRules(t)
	tests := []struct {
		name         string
		content      string
		lock         bool
		status       CheckRunStatus
		reason       string
		wantFindings int
	}{
		{name: "satisfied project", content: `{"type":"project","require":{"vendor/package":"^1"}}`, lock: true, status: CheckCompleted},
		{name: "missing lockfile", content: `{"type":"project","require":{"vendor/package":"^1"}}`, status: CheckCompleted, wantFindings: 1},
		{name: "platform only", content: `{"type":"project","require":{"php":"^8.3","php-debug":"*","ext-json":"*","lib-curl":"*","composer":"^2","composer-plugin-api":"^2","composer-runtime-api":"^2"}}`},
		{name: "library", content: `{"type":"library","require":{"vendor/package":"^1"}}`, status: CheckSkipped, reason: "not-application"},
		{name: "unknown role", content: `{"require":{"vendor/package":"^1"}}`, status: CheckSkipped, reason: "project-role-unknown"},
		{name: "lock disabled", content: `{"type":"project","config":{"lock":false},"require":{"vendor/package":"^1"}}`, status: CheckSkipped, reason: "lockfile-disabled"},
		{name: "malformed manifest", content: `{`, status: CheckFailed, reason: "source-analysis-failed"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			mustWriteFile(t, filepath.Join(root, "composer.json"), test.content)
			if test.lock {
				mustWriteFile(t, filepath.Join(root, "composer.lock"), `{"packages":[]}`)
			}
			result, err := Scan(root, nil, ruleset)
			if err != nil {
				t.Fatalf("Scan failed: %v", err)
			}
			runs := filterCheckRuns(result.CheckRuns, "php-composer-lockfile-missing-for-application")
			if test.status == "" {
				if len(runs) != 0 {
					t.Fatalf("expected no composer check run, got %#v", runs)
				}
			} else if len(runs) != 1 || runs[0].Status != test.status || runs[0].ReasonCode != test.reason {
				t.Fatalf("unexpected composer runs: %#v", runs)
			}
			findings := findingsForCheck(result.Findings, "php-composer-lockfile-missing-for-application")
			if len(findings) != test.wantFindings {
				t.Fatalf("expected %d Composer findings, got %#v", test.wantFindings, findings)
			}
		})
	}
}

func TestGemfileLockfileCheckSkipsLibraries(t *testing.T) {
	ruleset := mustLoadDefaultRules(t)
	t.Run("satisfied application", func(t *testing.T) {
		root := t.TempDir()
		mustWriteFile(t, filepath.Join(root, "Gemfile"), "source 'https://rubygems.org'\ngem 'rack', '~> 3.0'\n")
		mustWriteFile(t, filepath.Join(root, "Gemfile.lock"), "GEM\n")
		result, err := Scan(root, nil, ruleset)
		if err != nil {
			t.Fatalf("Scan failed: %v", err)
		}
		runs := filterCheckRuns(result.CheckRuns, "ruby-gemfile-lockfile-missing-for-application")
		findings := findingsForCheck(result.Findings, "ruby-gemfile-lockfile-missing-for-application")
		if len(findings) != 0 || len(runs) != 1 || runs[0].Status != CheckCompleted {
			t.Fatalf("expected satisfied Gemfile, got findings=%#v runs=%#v", findings, runs)
		}
	})

	t.Run("gemspec library", func(t *testing.T) {
		root := t.TempDir()
		mustWriteFile(t, filepath.Join(root, "Gemfile"), "gemspec\ngem 'rspec'\n")
		result, err := Scan(root, nil, ruleset)
		if err != nil {
			t.Fatalf("Scan failed: %v", err)
		}
		runs := filterCheckRuns(result.CheckRuns, "ruby-gemfile-lockfile-missing-for-application")
		findings := findingsForCheck(result.Findings, "ruby-gemfile-lockfile-missing-for-application")
		if len(findings) != 0 || len(runs) != 1 || runs[0].Status != CheckSkipped || runs[0].ReasonCode != "not-application" {
			t.Fatalf("expected Gemfile library skip, got findings=%#v runs=%#v", findings, runs)
		}
	})
}

func filterCheckRuns(runs []CheckRun, id CheckID) []CheckRun {
	return slices.DeleteFunc(append([]CheckRun(nil), runs...), func(run CheckRun) bool { return run.CheckID != id })
}

func findingsWithoutCheck(findings []Finding, id CheckID) []Finding {
	return slices.DeleteFunc(slices.Clone(findings), func(finding Finding) bool { return finding.CheckID == id })
}

func TestCargoLockfileEligibilityDoesNotRequireExtractedReferences(t *testing.T) {
	for _, declarations := range []string{
		"[dependencies]\nlibc = false\n",
		"dependencies = false\n",
		"[target.'cfg(unix)'.dependencies]\nlibc = false\n",
	} {
		t.Run(declarations, func(t *testing.T) {
			root := t.TempDir()
			mustWriteFile(t, filepath.Join(root, "Cargo.toml"), declarations+"[package]\nname = 'app'\nversion = '0.1.0'\n")
			mustWriteFile(t, filepath.Join(root, "src", "main.rs"), "fn main() {}\n")
			result, err := Scan(root, nil, mustLoadDefaultRules(t))
			if err != nil {
				t.Fatalf("Scan: %v", err)
			}
			if dependencies := sourceForPath(t, result, "Cargo.toml").Dependencies; len(dependencies) != 0 {
				t.Fatalf("unexpected extracted dependencies: %+v", dependencies)
			}
			if findings := findingsForCheck(result.Findings, "rust-cargo-lockfile-missing-for-application"); len(findings) != 1 {
				t.Fatalf("expected missing Cargo.lock finding for unextractable declaration, got %+v", findings)
			}
		})
	}
}

func TestCargoImplicitPathMembersShareWorkspaceLockfile(t *testing.T) {
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "Cargo.toml"), "[package]\nname='root'\nversion='1.0.0'\n[dependencies]\napp={path='app'}\nexcluded={path='excluded'}\nnested={path='nested'}\n[workspace]\nexclude=['excluded']\n[workspace.dependencies]\ninherited={path='inherited'}\nunused={path='unused'}\n")
	mustWriteFile(t, filepath.Join(root, "Cargo.lock"), "version=3\n")
	for _, dir := range []string{"app", "helper", "inherited", "excluded", "nested", "unrelated", "unused"} {
		extra := ""
		if dir == "app" {
			extra = "helper={path='../helper'}\ninherited={workspace=true}\n"
		}
		if dir == "nested" {
			extra += "\n[workspace]\n"
		}
		mustWriteFile(t, filepath.Join(root, dir, "Cargo.toml"), "[package]\nname='"+dir+"'\nversion='1.0.0'\n[dependencies]\nserde='1'\n"+extra)
		mustWriteFile(t, filepath.Join(root, dir, "src/main.rs"), "fn main() {}\n")
	}
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, source := range result.Sources {
		if source.Detector != "rust-cargo" {
			continue
		}
		member := slices.Contains([]string{"Cargo.toml", "app/Cargo.toml", "helper/Cargo.toml", "inherited/Cargo.toml"}, source.Path)
		if member && !slices.Equal(source.Lockfiles, []string{"Cargo.lock"}) || !member && len(source.Lockfiles) != 0 {
			t.Errorf("%s lockfiles: %v", source.Path, source.Lockfiles)
		}
	}
	var roots []string
	for _, finding := range findingsForCheck(result.Findings, "rust-cargo-lockfile-missing-for-application") {
		roots = append(roots, finding.Subject.ProjectRoot)
	}
	if !slices.Equal(roots, []string{"excluded", "nested", "unrelated", "unused"}) {
		t.Fatalf("unexpected missing lockfile roots: %v", roots)
	}
}
