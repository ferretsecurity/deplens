package analyze

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

type DetectorID string
type SourceForm string
type SourceRole string
type PackageType string
type DependencyPresence string
type ExtractionState string
type Relationship string
type DependencyScope string
type OriginKind string
type DiagnosticSeverity string
type FindingSeverity string
type CheckRunStatus string
type DependencyGroupState string
type GenerationFormat string
type GenerationOutcomeStatus string

const (
	PresenceUnknown DependencyPresence = "unknown"
	PresenceAbsent  DependencyPresence = "absent"
	PresencePresent DependencyPresence = "present"

	ExtractionUnsupported ExtractionState = "unsupported"
	ExtractionComplete    ExtractionState = "complete"
	ExtractionPartial     ExtractionState = "partial"
	ExtractionFailed      ExtractionState = "failed"

	DiagnosticWarning DiagnosticSeverity = "warning"
	DiagnosticError   DiagnosticSeverity = "error"

	SeverityInfo     FindingSeverity = "info"
	SeverityLow      FindingSeverity = "low"
	SeverityMedium   FindingSeverity = "medium"
	SeverityHigh     FindingSeverity = "high"
	SeverityCritical FindingSeverity = "critical"

	CheckCompleted CheckRunStatus = "completed"
	CheckSkipped   CheckRunStatus = "skipped"
	CheckFailed    CheckRunStatus = "failed"

	GroupMissing DependencyGroupState = "missing"
	GroupEmpty   DependencyGroupState = "empty"
	GroupReady   DependencyGroupState = "ready"

	GenerationPythonRequirements GenerationFormat = "python-requirements"
	GenerationMavenPOM           GenerationFormat = "maven-pom"

	RelationshipDirect       Relationship = "direct"
	RelationshipTransitive   Relationship = "transitive"
	RelationshipInconclusive Relationship = "inconclusive"

	ScopeRuntime     DependencyScope = "runtime"
	ScopeDevelopment DependencyScope = "development"
	ScopeTest        DependencyScope = "test"
	ScopeBuild       DependencyScope = "build"
	ScopeOptional    DependencyScope = "optional"

	OriginRegistry  OriginKind = "registry"
	OriginGit       OriginKind = "git"
	OriginPath      OriginKind = "path"
	OriginURL       OriginKind = "url"
	OriginWorkspace OriginKind = "workspace"
)

type DependencyReference struct {
	PackageType       PackageType       `json:"package_type,omitempty"`
	Raw               string            `json:"raw"`
	Name              string            `json:"name,omitempty"`
	Version           string            `json:"version,omitempty"`
	ResolutionMarkers []string          `json:"resolution_markers,omitempty"`
	VersionConstraint string            `json:"version_constraint,omitempty"`
	VERS              string            `json:"vers,omitempty"`
	SourceGroup       string            `json:"source_group,omitempty"`
	OriginKind        OriginKind        `json:"origin_kind,omitempty"`
	Relationship      Relationship      `json:"relationship,omitempty"`
	Scope             DependencyScope   `json:"scope,omitempty"`
	Attributes        map[string]string `json:"attributes,omitempty"`
	MavenExclusions   []MavenExclusion  `json:"maven_exclusions,omitempty"`
}

type MavenExclusion struct {
	GroupID    string `json:"group_id" xml:"groupId"`
	ArtifactID string `json:"artifact_id" xml:"artifactId"`
}

type DependencyGroup struct {
	Name         string                `json:"name"`
	Location     string                `json:"location"`
	Dependencies []DependencyReference `json:"dependencies,omitempty"`
	State        DependencyGroupState  `json:"state"`
	Format       GenerationFormat      `json:"-"`
	Diagnostics  []Diagnostic          `json:"-"`
}

type SourceAnalysis struct {
	Presence   DependencyPresence `json:"presence"`
	Extraction ExtractionState    `json:"extraction"`
}

type Diagnostic struct {
	Severity DiagnosticSeverity `json:"severity"`
	Code     string             `json:"code"`
	Message  string             `json:"message"`
}

// ProjectIdentity describes a local project declared by a source, independently
// of whether another package depends on it.
type ProjectIdentity struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	Kind    string `json:"kind"`
	Path    string `json:"path,omitempty"`
}

type DependencySourceResult struct {
	Detector     DetectorID            `json:"detector"`
	Path         string                `json:"path"`
	LinkPath     string                `json:"link_path,omitempty"`
	Lockfiles    []string              `json:"lockfiles"`
	Form         SourceForm            `json:"form"`
	Roles        []SourceRole          `json:"roles"`
	Analysis     SourceAnalysis        `json:"analysis"`
	Projects     []ProjectIdentity     `json:"projects,omitempty"`
	Dependencies []DependencyReference `json:"dependencies,omitempty"`
	Diagnostics  []Diagnostic          `json:"diagnostics,omitempty"`
	Groups       []DependencyGroup     `json:"-"`
	Generate     []GenerationFormat    `json:"-"`
	content      []byte

	constraintsOnly  bool
	localSetup       *localSetup
	packageLockLinks []packageLockLink
	packageJSON      bool
	helmRequirements bool
}

type FindingSubject struct {
	ProjectRoot string `json:"project_root"`
}

type FindingLocation struct {
	Path string `json:"path"`
}

type Finding struct {
	CheckID     CheckID           `json:"check_id"`
	Severity    FindingSeverity   `json:"severity"`
	Summary     string            `json:"summary"`
	Subject     FindingSubject    `json:"subject"`
	Locations   []FindingLocation `json:"locations"`
	Evidence    map[string]string `json:"evidence,omitempty"`
	Remediation string            `json:"remediation"`
	Fingerprint string            `json:"fingerprint"`
}

type CheckRun struct {
	CheckID    CheckID        `json:"check_id"`
	Subject    FindingSubject `json:"subject"`
	Status     CheckRunStatus `json:"status"`
	ReasonCode string         `json:"reason_code,omitempty"`
	Detail     string         `json:"detail,omitempty"`
}

type ScanResult struct {
	SchemaVersion int                      `json:"schema_version"`
	Root          string                   `json:"root"`
	Sources       []DependencySourceResult `json:"sources"`
	CheckRuns     []CheckRun               `json:"check_runs"`
	Findings      []Finding                `json:"findings"`
	Generation    *GenerationResult        `json:"generation,omitempty"`
}

type GenerationOutcome struct {
	Source      string                  `json:"source"`
	Group       string                  `json:"group"`
	Location    string                  `json:"location"`
	Status      GenerationOutcomeStatus `json:"status"`
	Path        string                  `json:"path,omitempty"`
	Diagnostics []string                `json:"diagnostics,omitempty"`
}
type GenerationResult struct {
	Format   GenerationFormat    `json:"format"`
	Paths    []string            `json:"paths"`
	Outcomes []GenerationOutcome `json:"outcomes"`
}

func Scan(root string, ignoreDirs []string, ruleset Ruleset) (ScanResult, error) {
	cleanRoot := filepath.Clean(root)
	info, err := os.Stat(cleanRoot)
	if err != nil {
		return ScanResult{}, fmt.Errorf("stat root: %w", err)
	}
	if !info.IsDir() {
		return ScanResult{}, fmt.Errorf("path is not a directory: %s", cleanRoot)
	}

	absRoot, err := filepath.Abs(cleanRoot)
	if err != nil {
		return ScanResult{}, fmt.Errorf("resolve root: %w", err)
	}

	ignoreSet := make(map[string]struct{}, len(ignoreDirs))
	for _, dir := range ignoreDirs {
		if dir != "" {
			ignoreSet[dir] = struct{}{}
		}
	}
	realRoot, err := filepath.EvalSymlinks(absRoot)
	if err != nil {
		return ScanResult{}, fmt.Errorf("resolve root: %w", err)
	}
	files := scanRoot{path: absRoot, skipped: ignoreSet, realPath: realRoot}
	parentRoot, err := os.OpenRoot(absRoot)
	if err != nil {
		return ScanResult{}, fmt.Errorf("open root: %w", err)
	}
	defer parentRoot.Close()
	parents := mavenParentResolver{root: parentRoot, ignored: ignoreSet, models: make(map[string]mavenParentModelResult)}
	var providerRules, kubernetesRules, gitOpsRules Ruleset
	ruleset.detectors = slices.Clone(ruleset.detectors)
	for index, d := range ruleset.detectors {
		switch parser := d.Analyzer.(type) {
		case kubernetesParser:
			kubernetesRules.detectors = append(kubernetesRules.detectors, d)
		case gitOpsParser:
			gitOpsRules.detectors = append(gitOpsRules.detectors, d)
		case terraformProvidersParser:
			providerRules.detectors = append(providerRules.detectors, d)
		case mavenPOMParser:
			parser.parents = &parents
			ruleset.detectors[index].Analyzer = parser
		}
	}
	// A Glue job can also declare providers. A YAML stream can contain
	// both Kubernetes workloads and GitOps sources in either order.
	supplementalRules := map[DetectorID]Ruleset{"terraform.aws_glue_job.python": providerRules}
	for _, d := range kubernetesRules.detectors {
		supplementalRules[d.ID] = gitOpsRules
	}
	for _, d := range gitOpsRules.detectors {
		supplementalRules[d.ID] = kubernetesRules
	}

	result := ScanResult{SchemaVersion: 1, Root: absRoot, Sources: make([]DependencySourceResult, 0), CheckRuns: make([]CheckRun, 0), Findings: make([]Finding, 0)}
	discoveredPaths := make(map[string]struct{})
	policyInputs := make([]policyInput, 0)
	linked := newLinkedFolders()
	// The trailing separator makes WalkDir enter a root that is a symlink.
	walkRoot := absRoot + string(filepath.Separator)
	err = filepath.WalkDir(walkRoot, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			if path != walkRoot {
				if _, ignored := ignoreSet[d.Name()]; ignored {
					return filepath.SkipDir
				}
			}
			return nil
		}

		// DirEntry already identifies ordinary files and special files. Only
		// symlinks need a lookup to distinguish regular targets from streams.
		if d.Type()&fs.ModeSymlink != 0 {
			target, statErr := os.Stat(path)
			if statErr == nil && !target.Mode().IsRegular() {
				if target.IsDir() {
					linked.addLink(files, path)
				}
				return nil
			}
			// Keep failed lookups eligible for the existing read diagnostics.
		} else if !d.Type().IsRegular() {
			return nil
		}

		relPath, err := filepath.Rel(absRoot, path)
		if err != nil {
			return fmt.Errorf("relative path for %s: %w", path, err)
		}
		slashPath := filepath.ToSlash(relPath)
		relPath = normalizeRelativePath(relPath)
		regularPath := d.Type().IsRegular() && slashPath == relPath
		discoveredPaths[relPath] = struct{}{}

		var source DependencySourceResult
		var content []byte
		var ok bool
		if d.Name() == "pyproject.toml" {
			content, readErr := files.readFile(path)
			policyInputs = append(policyInputs, policyInput{path: relPath, content: content, readError: readErr})
			if readErr == nil {
				source, ok, _, err = ruleset.analyzeDependencySourceWithContent(files, path, d.Name(), relPath, content, true)
			} else {
				source, ok, _, err = ruleset.analyzeDependencySource(files, path, d.Name(), relPath)
			}
		} else {
			source, ok, content, err = ruleset.analyzeDependencySource(files, path, d.Name(), relPath)
		}
		if err != nil {
			return err
		}
		if ok {
			if !regularPath {
				source.dropPathEvidence()
			}
			result.Sources = append(result.Sources, source)
		} else {
			linked.addUnmatched(slashPath, d)
		}
		if extraRules, selected := supplementalRules[source.Detector]; ok && selected && source.Analysis.Extraction != ExtractionFailed {
			extra, found, _, err := extraRules.analyzeDependencySourceWithContent(files, path, d.Name(), relPath, content, true)
			if err != nil {
				return err
			}
			if found {
				result.Sources = append(result.Sources, extra)
			}
		}
		return nil
	})
	if err != nil {
		return ScanResult{}, fmt.Errorf("walk root: %w", err)
	}
	throughLinks, err := linked.sources(files, ruleset)
	if err != nil {
		return ScanResult{}, fmt.Errorf("follow linked folders: %w", err)
	}
	result.Sources = append(result.Sources, throughLinks...)

	helmRequirements := make(map[string]bool)
	for _, source := range result.Sources {
		if source.helmRequirements {
			helmRequirements[path.Join(path.Dir(source.Path), "requirements.yaml")] = true
		}
	}
	result.Sources = slices.DeleteFunc(result.Sources, func(source DependencySourceResult) bool {
		return (source.Detector == "ansible-requirements" || source.Detector == "helm-requirements") && helmRequirements[source.Path]
	})

	slices.SortFunc(result.Sources, func(a, b DependencySourceResult) int {
		if a.Path == b.Path {
			return compareDetectorID(a.Detector, b.Detector)
		}
		if a.Path < b.Path {
			return -1
		}
		return 1
	})

	resolveLocalSetup(result.Sources)
	result.Sources = resolveTerraformProviders(result.Sources)
	javascript := readJavaScriptProjects(result.Sources)
	for index := range result.Sources {
		resolvePackageLockLinks(&result.Sources[index], javascript.manifests)
	}
	resolveJavaScriptCatalogs(result.Sources, javascript)
	ctx := buildEvaluationContext(result.Sources, policyInputs, discoveredPaths, javascript)
	mapCandidateLockfiles(result.Sources, ctx, discoveredPaths)
	result.CheckRuns, result.Findings = evaluateChecks(absRoot, ctx, result.Sources, ruleset.checks, ruleset.disabledDetectors)
	for index := range result.Sources {
		result.Sources[index].content = nil
	}

	return result, nil
}

// dropPathEvidence removes what is only safe to relate to other files when the
// source's path is a regular file under that exact name.
func (source *DependencySourceResult) dropPathEvidence() {
	source.localSetup = nil
	source.packageLockLinks = nil
	source.packageJSON = false
}

func validFindingSeverity(severity FindingSeverity) bool {
	switch severity {
	case SeverityInfo, SeverityLow, SeverityMedium, SeverityHigh, SeverityCritical:
		return true
	default:
		return false
	}
}

func compareDetectorID(a, b DetectorID) int {
	if a == b {
		return 0
	}
	if a < b {
		return -1
	}
	return 1
}

func repositoryParent(sourcePath string) string {
	root := path.Dir(sourcePath)
	if root == "." {
		return ""
	}
	return root
}

func normalizeRelativePath(relPath string) string {
	return strings.ReplaceAll(filepath.ToSlash(relPath), "\\", "/")
}

func dependenciesFromStrings(values []string) []DependencyReference {
	if len(values) == 0 {
		return nil
	}

	dependencies := make([]DependencyReference, 0, len(values))
	for _, value := range values {
		dependencies = append(dependencies, DependencyReference{Raw: value})
	}
	return dependencies
}

func completeAnalysis(dependencies []DependencyReference) SourceAnalysis {
	if len(dependencies) == 0 {
		return SourceAnalysis{Presence: PresenceAbsent, Extraction: ExtractionComplete}
	}
	return SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete}
}

func presenceAnalysis(present bool) SourceAnalysis {
	if present {
		return SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionUnsupported}
	}
	return SourceAnalysis{Presence: PresenceAbsent, Extraction: ExtractionUnsupported}
}

func identifiedAnalysis() SourceAnalysis {
	return SourceAnalysis{Presence: PresenceUnknown, Extraction: ExtractionUnsupported}
}

func failedAnalysis() SourceAnalysis {
	return SourceAnalysis{Presence: PresenceUnknown, Extraction: ExtractionFailed}
}

func diagnosticsFromMessages(severity DiagnosticSeverity, code string, messages []string) []Diagnostic {
	if len(messages) == 0 {
		return nil
	}
	diagnostics := make([]Diagnostic, 0, len(messages))
	for _, message := range messages {
		diagnostics = append(diagnostics, Diagnostic{Severity: severity, Code: code, Message: message})
	}
	return diagnostics
}

func readRegularFile(root *os.Root, path string) ([]byte, error) {
	info, err := root.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("not a regular file")
	}
	return root.ReadFile(path)
}

// scanRoot is the folder being scanned, with the names of the folders the scan
// skips. A file in a skipped folder stays unread even when another file leads
// to it.
type scanRoot struct {
	path    string
	skipped map[string]struct{}
	// realPath is path with symlinks resolved. Only the skipped check uses it.
	realPath string
}

var errSkippedFolder = errors.New("file is in a skipped folder")

// read reads a regular file through root, which is opened on r.path.
func (r scanRoot) read(root *os.Root, relative string) ([]byte, error) {
	content, err := readRegularFile(root, relative)
	// Checked after the read, so missing and outside files keep their reasons
	// and cost no extra lookup.
	if err != nil || len(r.skipped) == 0 {
		return content, err
	}
	// Not filepath.Join: it would apply ".." before resolving symlinks.
	resolved, err := filepath.EvalSymlinks(r.path + string(filepath.Separator) + relative)
	if err != nil {
		return nil, err
	}
	inside, err := filepath.Rel(r.realPath, resolved)
	if err != nil {
		return nil, err
	}
	for dir := filepath.Dir(inside); dir != "."; dir = filepath.Dir(dir) {
		if _, skipped := r.skipped[filepath.Base(dir)]; skipped {
			return nil, errSkippedFolder
		}
	}
	return content, nil
}

// readFile reads a regular file only when its real location is inside the scan
// root. os.Root refuses every absolute symlink, so a refused path is resolved
// first and then read through the root again.
func (r scanRoot) readFile(path string) (content []byte, err error) {
	// Callers name the file in their messages, so return only the reason.
	defer func() {
		var pathErr *fs.PathError
		if errors.As(err, &pathErr) {
			err = pathErr.Err
		}
	}()
	root, err := os.OpenRoot(r.path)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	relative, err := filepath.Rel(r.path, path)
	if err != nil {
		return nil, err
	}
	content, err = r.read(root, relative)
	if err == nil || os.IsNotExist(err) || errors.Is(err, errSkippedFolder) {
		return content, err
	}
	realRoot, rootErr := filepath.EvalSymlinks(r.path)
	realPath, pathErr := filepath.EvalSymlinks(path)
	if rootErr != nil || pathErr != nil && !os.IsNotExist(pathErr) {
		return nil, err
	}
	if pathErr == nil {
		relative, err = filepath.Rel(realRoot, realPath)
		if err == nil && filepath.IsLocal(relative) {
			return r.read(root, relative)
		}
	}
	// One message for both cases, so it does not tell whether a file outside
	// the root exists.
	return nil, fmt.Errorf("file is outside the scan root or does not exist")
}
