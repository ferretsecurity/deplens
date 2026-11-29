package analyze

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"golang.org/x/mod/modfile"
)

const findingFingerprintVersion = "1"

type goModule struct {
	path                   string
	root                   string
	hasRequirements        bool
	hasExternalRequirement bool
}

type composerManifest struct {
	path            string
	root            string
	typeValue       string
	typeKnown       bool
	lockDisabled    bool
	hasDependencies bool
}

type rubyGemfile struct {
	path            string
	root            string
	hasDependencies bool
	hasGemspec      bool
}

type policyParseError struct {
	detector DetectorID
	path     string
	detail   string
}

type policyInput struct {
	path      string
	content   []byte
	readError error
}

type evaluationContext struct {
	sourceByPath map[string]DependencySourceResult
	javascript   javascriptProjects
	uv           map[string]uvProject
	cargo        map[string]cargoManifest
	goModules    []goModule
	composer     []composerManifest
	ruby         []rubyGemfile
	parseErrors  []policyParseError
}

func evaluateChecks(ctx evaluationContext, sources []DependencySourceResult, codeownersInputs map[string]policyInput, checks []check, disabled ...DetectorID) ([]CheckRun, []Finding) {
	if len(checks) == 0 {
		return []CheckRun{}, []Finding{}
	}
	runs := make([]CheckRun, 0)
	findings := make([]Finding, 0)
	for _, configured := range checks {
		if skipped := detectorDisabledRuns(ctx, sources, configured, disabled); len(skipped) > 0 {
			runs = append(runs, skipped...)
			continue
		}
		var checkRuns []CheckRun
		var checkFindings []Finding
		switch configured.EvaluatorType {
		case "npm-lockfile-missing":
			checkRuns, checkFindings = evaluateJavaScriptLockfile(ctx, configured, "npm", []string{"package-lock.json", "npm-shrinkwrap.json"})
		case "pnpm-lockfile-missing":
			checkRuns, checkFindings = evaluateJavaScriptLockfile(ctx, configured, "pnpm", []string{"pnpm-lock.yaml"})
		case "yarn-lockfile-missing":
			checkRuns, checkFindings = evaluateJavaScriptLockfile(ctx, configured, "yarn", []string{"yarn.lock"})
		case "javascript-conflicting-lockfiles":
			checkRuns, checkFindings = evaluateConflictingJavaScriptLockfiles(ctx, configured)
		case "uv-lockfile-missing":
			checkRuns, checkFindings = evaluateUVLockfile(ctx, configured)
		case "cargo-application-lockfile-missing":
			checkRuns, checkFindings = evaluateCargoLockfile(ctx, configured)
		case "go-sum-missing":
			checkRuns, checkFindings = evaluateGoSum(ctx, configured)
		case "composer-application-lockfile-missing":
			checkRuns, checkFindings = evaluateComposerLockfile(ctx, configured)
		case "gemfile-application-lockfile-missing":
			checkRuns, checkFindings = evaluateGemfileLockfile(ctx, configured)
		case "dependency-source-codeowners":
			checkRuns, checkFindings = evaluateDependencySourceCodeowners(sources, codeownersInputs, configured)
		}
		runs = append(runs, checkRuns...)
		findings = append(findings, checkFindings...)
	}
	slices.SortFunc(runs, compareCheckRun)
	slices.SortFunc(findings, compareFinding)
	return runs, findings
}

func buildEvaluationContext(sources []DependencySourceResult, policyInputs []policyInput, discoveredPaths map[string]struct{}, javascript javascriptProjects) evaluationContext {
	uv, uvErrors := readUVProjects(policyInputs)
	cargo, cargoErrors := readCargoProjects(sources, discoveredPaths)
	ctx := evaluationContext{
		sourceByPath: make(map[string]DependencySourceResult, len(sources)),
		javascript:   javascript,
		uv:           uv,
		cargo:        cargo,
		parseErrors:  slices.Concat(uvErrors, cargoErrors, javascript.parseErrors),
	}
	for _, source := range sources {
		ctx.sourceByPath[source.Path] = source
		switch source.Detector {
		case "go-mod":
			if module, err := readGoModule(source.content, source); err == nil {
				ctx.goModules = append(ctx.goModules, module)
			} else {
				ctx.parseErrors = append(ctx.parseErrors, policyParseError{detector: source.Detector, path: source.Path, detail: err.Error()})
			}
		case "php-composer":
			if manifest, err := readComposerManifest(source.content, source); err == nil {
				ctx.composer = append(ctx.composer, manifest)
			} else {
				ctx.parseErrors = append(ctx.parseErrors, policyParseError{detector: source.Detector, path: source.Path, detail: err.Error()})
			}
		case "ruby-gemfile":
			ctx.ruby = append(ctx.ruby, readRubyGemfile(source.content, source.Path))
		}
	}
	slices.SortFunc(ctx.goModules, func(a, b goModule) int { return strings.Compare(a.path, b.path) })
	slices.SortFunc(ctx.composer, func(a, b composerManifest) int { return strings.Compare(a.path, b.path) })
	slices.SortFunc(ctx.ruby, func(a, b rubyGemfile) int { return strings.Compare(a.path, b.path) })
	return ctx
}

func readGoModule(data []byte, source DependencySourceResult) (goModule, error) {
	parsed, err := modfile.Parse(source.Path, data, nil)
	if err != nil {
		return goModule{}, err
	}
	root := path.Dir(source.Path)
	if root == "." {
		root = ""
	}
	module := goModule{path: source.Path, root: root, hasRequirements: len(parsed.Require) > 0}
	for _, requirement := range parsed.Require {
		if !goRequirementIsLocallyReplaced(requirement, parsed.Replace) {
			module.hasExternalRequirement = true
			break
		}
	}
	return module, nil
}

func goRequirementIsLocallyReplaced(requirement *modfile.Require, replacements []*modfile.Replace) bool {
	for _, replacement := range replacements {
		if replacement.Old.Path != requirement.Mod.Path {
			continue
		}
		if replacement.Old.Version != "" && replacement.Old.Version != requirement.Mod.Version {
			continue
		}
		if replacement.New.Version == "" && isLocalFilesystemPath(replacement.New.Path) {
			return true
		}
	}
	return false
}

func isLocalFilesystemPath(value string) bool {
	return value == "." || value == ".." || strings.HasPrefix(value, "./") || strings.HasPrefix(value, "../") || strings.HasPrefix(value, "/")
}

func readComposerManifest(data []byte, source DependencySourceResult) (composerManifest, error) {
	var raw struct {
		Type   json.RawMessage `json:"type"`
		Config struct {
			Lock *bool `json:"lock"`
		} `json:"config"`
		Require    map[string]json.RawMessage `json:"require"`
		RequireDev map[string]json.RawMessage `json:"require-dev"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return composerManifest{}, err
	}
	root := path.Dir(source.Path)
	if root == "." {
		root = ""
	}
	manifest := composerManifest{path: source.Path, root: root, lockDisabled: raw.Config.Lock != nil && !*raw.Config.Lock}
	if len(raw.Type) > 0 && json.Unmarshal(raw.Type, &manifest.typeValue) == nil {
		manifest.typeKnown = true
		manifest.typeValue = strings.ToLower(manifest.typeValue)
	}
	manifest.hasDependencies = composerDependenciesPresent(raw.Require) || composerDependenciesPresent(raw.RequireDev)
	return manifest, nil
}

func composerDependenciesPresent(requirements map[string]json.RawMessage) bool {
	for name := range requirements {
		name = strings.ToLower(strings.TrimSpace(name))
		if name == "" || isComposerPlatformPackage(name) {
			continue
		}
		return true
	}
	return false
}

func isComposerPlatformPackage(name string) bool {
	switch name {
	case "php", "php-64bit", "php-debug", "php-ipv6", "php-zts",
		"composer", "composer-plugin-api", "composer-runtime-api":
		return true
	default:
		return strings.HasPrefix(name, "ext-") || strings.HasPrefix(name, "lib-")
	}
}

func readRubyGemfile(data []byte, sourcePath string) rubyGemfile {
	root := path.Dir(sourcePath)
	if root == "." {
		root = ""
	}
	gemfile := rubyGemfile{path: sourcePath, root: root}
	if parsed, err := parseGemfile(sourcePath, data); err == nil {
		gemfile.hasDependencies = len(parsed.dependencies) > 0
		gemfile.hasGemspec = parsed.hasGemspec
	} else {
		for _, line := range strings.Split(string(data), "\n") {
			gemfile.hasDependencies = gemfile.hasDependencies || gemfileStaticCall.MatchString(line)
			gemfile.hasGemspec = gemfile.hasGemspec || gemfileGemspecCall.MatchString(line)
		}
	}
	return gemfile
}

func evaluateJavaScriptLockfile(ctx evaluationContext, configured check, manager string, accepted []string) ([]CheckRun, []Finding) {
	type project struct {
		manifest string
		hasDeps  bool
		managers map[string]struct{}
		invalid  bool
	}
	projects := make(map[string]*project)
	for _, manifest := range ctx.javascript.manifests {
		if manifest.parseFailed {
			continue
		}
		ownerRoot := ctx.javascript.owner(manifest.root, manager)
		ownerManifest := manifest.path
		if candidate := joinRoot(ownerRoot, "package.json"); ctx.sourceByPath[candidate].Path != "" {
			ownerManifest = candidate
		}
		current := projects[ownerRoot]
		if current == nil {
			current = &project{manifest: ownerManifest, managers: make(map[string]struct{})}
			projects[ownerRoot] = current
		}
		current.manifest = min(current.manifest, ownerManifest)
		current.hasDeps = current.hasDeps || manifest.hasDeps
		current.invalid = current.invalid || manifest.managerInvalid
		if manifest.manager != "" {
			current.managers[manifest.manager] = struct{}{}
		}
	}
	for root, project := range projects {
		if workspace, ok := ctx.javascript.pnpm[root]; ok && workspace.err == nil {
			project.managers["pnpm"] = struct{}{}
		}
		if ctx.javascript.yarn[root] {
			project.managers["yarn"] = struct{}{}
		}
	}

	runs := failedRunsForDetector(ctx, configured.ID, "js")
	if manager == "pnpm" {
		runs = append(runs, failedRunsForDetector(ctx, configured.ID, "js-pnpm-workspace")...)
	}
	findings := make([]Finding, 0)
	for _, root := range slices.Sorted(maps.Keys(projects)) {
		project := projects[root]
		if !project.hasDeps {
			continue
		}
		lockManagers := javascriptLockManagers(root, ctx.sourceByPath)
		for value := range lockManagers {
			project.managers[value] = struct{}{}
		}
		if _, selected := project.managers[manager]; !selected {
			continue
		}
		subject := projectSubject(root)
		if project.invalid || len(project.managers) != 1 {
			runs = append(runs, skippedRun(configured.ID, subject, "ambiguous-package-manager", "conflicting or unsupported JavaScript package-manager evidence"))
			continue
		}
		missing := true
		for _, filename := range accepted {
			if _, ok := ctx.sourceByPath[joinRoot(root, filename)]; ok {
				missing = false
				break
			}
		}
		runs = append(runs, completedRun(configured.ID, subject))
		if missing {
			expected := strings.Join(accepted, " or ")
			findings = append(findings, newMissingLockfileFinding(configured, subject, project.manifest, manager, expected))
		}
	}
	return runs, findings
}

func evaluateConflictingJavaScriptLockfiles(ctx evaluationContext, configured check) ([]CheckRun, []Finding) {
	projects := make(map[string]string)
	addProject := func(ownerRoot, manifestPath string) {
		if candidate := joinRoot(ownerRoot, "package.json"); ctx.sourceByPath[candidate].Path != "" {
			manifestPath = candidate
		}
		if current := projects[ownerRoot]; current == "" || manifestPath < current {
			projects[ownerRoot] = manifestPath
		}
	}
	for _, manifest := range ctx.javascript.manifests {
		if manifest.parseFailed {
			continue
		}
		member := false
		for manager, owner := range manifest.owners {
			if manager != "bun" {
				addProject(owner, manifest.path)
				member = true
			}
		}
		if !member || len(javascriptLockManagers(manifest.root, ctx.sourceByPath)) > 0 {
			addProject(manifest.root, manifest.path)
		}
	}

	runs := failedRunsForDetector(ctx, configured.ID, "js")
	findings := make([]Finding, 0)
	for _, root := range slices.Sorted(maps.Keys(projects)) {
		managers := javascriptLockManagers(root, ctx.sourceByPath)
		subject := projectSubject(root)
		runs = append(runs, completedRun(configured.ID, subject))
		if len(managers) < 2 {
			continue
		}
		findings = append(findings, newConflictingJavaScriptLockfilesFinding(configured, subject, projects[root], root, managers, ctx.sourceByPath))
	}
	return runs, findings
}

func evaluateUVLockfile(ctx evaluationContext, configured check) ([]CheckRun, []Finding) {
	runs := failedRunsForDetector(ctx, configured.ID, "python-pyproject")
	findings := make([]Finding, 0)
	seen := make(map[string]struct{})
	for _, project := range ctx.uv {
		ownerRoot := project.ownerRoot
		owner := ctx.uv[ownerRoot]
		if !project.hasDeps || !owner.managed {
			continue
		}
		if _, ok := seen[ownerRoot]; ok {
			continue
		}
		seen[ownerRoot] = struct{}{}
		subject := projectSubject(ownerRoot)
		runs = append(runs, completedRun(configured.ID, subject))
		if _, ok := ctx.sourceByPath[joinRoot(ownerRoot, "uv.lock")]; !ok {
			findings = append(findings, newMissingLockfileFinding(configured, subject, owner.path, "uv", "uv.lock"))
		}
	}
	return runs, findings
}

func evaluateCargoLockfile(ctx evaluationContext, configured check) ([]CheckRun, []Finding) {
	runs := failedRunsForDetector(ctx, configured.ID, "rust-cargo")
	findings := make([]Finding, 0)
	seen := make(map[string]struct{})
	for _, manifestPath := range slices.Sorted(maps.Keys(ctx.cargo)) {
		manifest := ctx.cargo[manifestPath]
		if manifest.detector != "rust-cargo" || !manifest.hasDeps {
			continue
		}
		if manifest.virtualWorkspaceWithMembers {
			continue
		}
		ownerRoot := manifest.ownerRoot
		if !manifest.application {
			subject := projectSubject(manifest.root)
			runs = append(runs, skippedRun(configured.ID, subject, "project-role-unknown", "Cargo application role could not be established"))
			continue
		}
		if _, ok := seen[ownerRoot]; ok {
			continue
		}
		seen[ownerRoot] = struct{}{}
		ownerManifest := manifestPath
		if candidate := joinRoot(ownerRoot, "Cargo.toml"); ctx.sourceByPath[candidate].Path != "" {
			ownerManifest = candidate
		}
		subject := projectSubject(ownerRoot)
		runs = append(runs, completedRun(configured.ID, subject))
		if _, ok := ctx.sourceByPath[joinRoot(ownerRoot, "Cargo.lock")]; !ok {
			findings = append(findings, newMissingLockfileFinding(configured, subject, ownerManifest, "cargo", "Cargo.lock"))
		}
	}
	return runs, findings
}

func evaluateGoSum(ctx evaluationContext, configured check) ([]CheckRun, []Finding) {
	runs := failedRunsForDetector(ctx, configured.ID, "go-mod")
	findings := make([]Finding, 0)
	for _, module := range ctx.goModules {
		if !module.hasRequirements {
			continue
		}
		subject := projectSubject(module.root)
		if !module.hasExternalRequirement {
			runs = append(runs, skippedRun(configured.ID, subject, "local-dependencies-only", "all required Go modules are replaced by local filesystem paths"))
			continue
		}
		runs = append(runs, completedRun(configured.ID, subject))
		if _, ok := ctx.sourceByPath[joinRoot(module.root, "go.sum")]; !ok {
			findings = append(findings, newMissingLockfileFinding(configured, subject, module.path, "go", "go.sum"))
		}
	}
	return runs, findings
}

func evaluateComposerLockfile(ctx evaluationContext, configured check) ([]CheckRun, []Finding) {
	runs := failedRunsForDetector(ctx, configured.ID, "php-composer")
	findings := make([]Finding, 0)
	for _, manifest := range ctx.composer {
		if !manifest.hasDependencies {
			continue
		}
		subject := projectSubject(manifest.root)
		if manifest.lockDisabled {
			runs = append(runs, skippedRun(configured.ID, subject, "lockfile-disabled", "composer.json disables lockfile generation with config.lock=false"))
			continue
		}
		if !manifest.typeKnown {
			runs = append(runs, skippedRun(configured.ID, subject, "project-role-unknown", "Composer application role requires type: project"))
			continue
		}
		if manifest.typeValue != "project" {
			runs = append(runs, skippedRun(configured.ID, subject, "not-application", "Composer package type is not project"))
			continue
		}
		runs = append(runs, completedRun(configured.ID, subject))
		if _, ok := ctx.sourceByPath[joinRoot(manifest.root, "composer.lock")]; !ok {
			findings = append(findings, newMissingLockfileFinding(configured, subject, manifest.path, "composer", "composer.lock"))
		}
	}
	return runs, findings
}

func evaluateGemfileLockfile(ctx evaluationContext, configured check) ([]CheckRun, []Finding) {
	findings := make([]Finding, 0)
	runs := make([]CheckRun, 0)
	for _, gemfile := range ctx.ruby {
		if !gemfile.hasDependencies {
			continue
		}
		subject := projectSubject(gemfile.root)
		if gemfile.hasGemspec {
			runs = append(runs, skippedRun(configured.ID, subject, "not-application", "Gemfile declares gemspec and is treated as a Ruby library"))
			continue
		}
		runs = append(runs, completedRun(configured.ID, subject))
		if _, ok := ctx.sourceByPath[joinRoot(gemfile.root, "Gemfile.lock")]; !ok {
			findings = append(findings, newMissingLockfileFinding(configured, subject, gemfile.path, "bundler", "Gemfile.lock"))
		}
	}
	return runs, findings
}

func javascriptLockManagers(root string, sources map[string]DependencySourceResult) map[string]struct{} {
	result := make(map[string]struct{})
	for manager, names := range javascriptLockfiles {
		if manager == "bun" {
			continue
		}
		for _, name := range names {
			if _, ok := sources[joinRoot(root, name)]; ok {
				result[manager] = struct{}{}
			}
		}
	}
	return result
}

func joinRoot(root, filename string) string {
	if root == "" {
		return filename
	}
	return path.Join(root, filename)
}

func projectSubject(root string) FindingSubject {
	if root == "" {
		root = "."
	}
	return FindingSubject{ProjectRoot: root}
}

func completedRun(id CheckID, subject FindingSubject) CheckRun {
	return CheckRun{CheckID: id, Subject: subject, Status: CheckCompleted}
}

func skippedRun(id CheckID, subject FindingSubject, reason, detail string) CheckRun {
	return CheckRun{CheckID: id, Subject: subject, Status: CheckSkipped, ReasonCode: reason, Detail: detail}
}

func failedRunsForDetector(ctx evaluationContext, id CheckID, detector DetectorID) []CheckRun {
	runs := make([]CheckRun, 0)
	for _, parseError := range ctx.parseErrors {
		if parseError.detector != detector {
			continue
		}
		root := path.Dir(parseError.path)
		if root == "." {
			root = ""
		}
		runs = append(runs, CheckRun{
			CheckID: id, Subject: projectSubject(root), Status: CheckFailed,
			ReasonCode: "source-analysis-failed", Detail: parseError.detail,
		})
	}
	return runs
}

func newMissingLockfileFinding(configured check, subject FindingSubject, location, manager, expected string) Finding {
	evidence := map[string]string{"manager": manager, "expected_lockfile": expected}
	return Finding{
		CheckID: configured.ID, Severity: configured.Severity, Summary: configured.Summary, Subject: subject,
		Locations: []FindingLocation{{Path: location}}, Evidence: evidence, Remediation: configured.Remediation,
		Fingerprint: findingFingerprint(configured.ID, subject, manager, expected),
	}
}

func newConflictingJavaScriptLockfilesFinding(configured check, subject FindingSubject, manifest, root string, managers map[string]struct{}, sources map[string]DependencySourceResult) Finding {
	managerNames := make([]string, 0, len(managers))
	for manager := range managers {
		managerNames = append(managerNames, manager)
	}
	slices.Sort(managerNames)

	lockfiles := make([]string, 0)
	for _, manager := range managerNames {
		for _, name := range javascriptLockfileNames(manager) {
			location := joinRoot(root, name)
			if _, ok := sources[location]; ok {
				lockfiles = append(lockfiles, location)
			}
		}
	}
	slices.Sort(lockfiles)

	locations := make([]FindingLocation, 0, len(lockfiles)+1)
	locations = append(locations, FindingLocation{Path: manifest})
	for _, lockfile := range lockfiles {
		locations = append(locations, FindingLocation{Path: lockfile})
	}
	return Finding{
		CheckID: configured.ID, Severity: configured.Severity, Summary: configured.Summary, Subject: subject,
		Locations: locations,
		Evidence: map[string]string{
			"lockfile_families":     strings.Join(managerNames, ", "),
			"conflicting_lockfiles": strings.Join(lockfiles, ", "),
		},
		Remediation: configured.Remediation,
		Fingerprint: findingFingerprint(configured.ID, subject, strings.Join(managerNames, ","), ""),
	}
}

func javascriptLockfileNames(manager string) []string {
	switch manager {
	case "npm":
		return []string{"package-lock.json", "npm-shrinkwrap.json"}
	case "pnpm":
		return []string{"pnpm-lock.yaml"}
	case "yarn":
		return []string{"yarn.lock"}
	default:
		return nil
	}
}

func findingFingerprint(id CheckID, subject FindingSubject, manager, expected string) string {
	hash := sha256.Sum256([]byte(fmt.Sprintf("%s\x00%s\x00%s\x00%s\x00%s", findingFingerprintVersion, id, subject.ProjectRoot, manager, expected)))
	return fmt.Sprintf("%x", hash[:])
}

func compareCheckRun(a, b CheckRun) int {
	if value := strings.Compare(a.Subject.ProjectRoot, b.Subject.ProjectRoot); value != 0 {
		return value
	}
	return strings.Compare(string(a.CheckID), string(b.CheckID))
}

func compareFinding(a, b Finding) int {
	if value := strings.Compare(a.Subject.ProjectRoot, b.Subject.ProjectRoot); value != 0 {
		return value
	}
	if value := strings.Compare(string(a.CheckID), string(b.CheckID)); value != 0 {
		return value
	}
	return strings.Compare(firstFindingLocation(a), firstFindingLocation(b))
}

func firstFindingLocation(finding Finding) string {
	if len(finding.Locations) == 0 {
		return ""
	}
	return finding.Locations[0].Path
}

func cleanPatterns(values []string) []string {
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(strings.TrimPrefix(value, "./"))
		value = strings.TrimSuffix(value, "/")
		if value != "" {
			result = append(result, value)
		}
	}
	return result
}

func nonEmptyValue(value any) bool {
	switch typed := value.(type) {
	case nil:
		return false
	case string:
		return typed != ""
	case []any:
		return len(typed) > 0
	case []map[string]any:
		return len(typed) > 0
	case map[string]any:
		return len(typed) > 0
	default:
		return true
	}
}
