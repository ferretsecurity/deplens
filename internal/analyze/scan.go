package analyze

import (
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
	Lockfiles    []string              `json:"lockfiles"`
	Form         SourceForm            `json:"form"`
	Roles        []SourceRole          `json:"roles"`
	Analysis     SourceAnalysis        `json:"analysis"`
	Projects     []ProjectIdentity     `json:"projects,omitempty"`
	Dependencies []DependencyReference `json:"dependencies,omitempty"`
	Diagnostics  []Diagnostic          `json:"diagnostics,omitempty"`
	Groups       []DependencyGroup     `json:"-"`
	Generate     GenerationFormat      `json:"-"`
	content      []byte

	constraintsOnly  bool
	localSetup       *localSetup
	packageLockLinks []packageLockLink
	packageJSON      bool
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
	Source   string                  `json:"source"`
	Group    string                  `json:"group"`
	Location string                  `json:"location"`
	Status   GenerationOutcomeStatus `json:"status"`
	Path     string                  `json:"path,omitempty"`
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
	parentRoot, err := os.OpenRoot(absRoot)
	if err != nil {
		return ScanResult{}, fmt.Errorf("open root: %w", err)
	}
	defer parentRoot.Close()
	parents := mavenParentResolver{root: parentRoot, ignored: ignoreSet, models: make(map[string]mavenParentModelResult)}
	vela := &velaDefinitions{root: parentRoot, ignored: ignoreSet, cache: make(map[string]map[string]bool)}
	var providerRules Ruleset
	var catalogs []string
	uses := gradleBuildSrcUses{}
	var catalogRules, propertyRules []int
	var propertyFiles, gradleScripts, gradleRoots []string
	var hasScripts, hasGradle bool
	properties := gradlePropertyUses{}
	inheritance := &gradleInheritance{root: parentRoot, projects: make(map[string]gradleProjectExtras), applied: map[string]map[gradlePropertyUse]gradleExtra{}}
	ruleset.detectors = slices.Clone(ruleset.detectors)
	for index := range ruleset.detectors {
		switch parser := ruleset.detectors[index].Analyzer.(type) {
		case gradleBuildParser:
			hasGradle = true
			hasScripts = hasScripts || parser.requireDependencies
			parser.uses = uses
			parser.properties = properties
			parser.inheritance = inheritance
			ruleset.detectors[index].Analyzer = parser
		case gradlePropertiesParser:
			propertyRules = append(propertyRules, index)
		case gradleBuildSrcParser:
			catalogRules = append(catalogRules, index)
		}
		if _, ok := ruleset.detectors[index].Analyzer.(terraformProvidersParser); ok {
			providerRules.detectors = append(providerRules.detectors, ruleset.detectors[index])
		}
		if parser, ok := ruleset.detectors[index].Analyzer.(kubernetesParser); ok {
			parser.vela = vela
			ruleset.detectors[index].Analyzer = parser
		}
		if parser, ok := ruleset.detectors[index].Analyzer.(mavenPOMParser); ok {
			parser.parents = &parents
			ruleset.detectors[index].Analyzer = parser
		}
	}

	result := ScanResult{SchemaVersion: 1, Root: absRoot, Sources: make([]DependencySourceResult, 0), CheckRuns: make([]CheckRun, 0), Findings: make([]Finding, 0)}
	discoveredPaths := make(map[string]struct{})
	policyInputs := make([]policyInput, 0)
	err = filepath.WalkDir(absRoot, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			if path != absRoot {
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
		// A root script may supply version constraints to child projects.
		// Read it after the children, before processing property files.
		if regularPath && hasGradle && d.Name() == "build.gradle" {
			settings := filepath.Join(filepath.Dir(relPath), "settings.gradle")
			if inheritance.exists(settings) || inheritance.exists(settings+".kts") {
				gradleRoots = append(gradleRoots, relPath)
				return nil
			}
		}
		if regularPath && hasScripts && strings.HasSuffix(d.Name(), ".gradle") && d.Name() != "build.gradle" && d.Name() != "settings.gradle" {
			gradleScripts = append(gradleScripts, relPath)
			return nil
		}
		if regularPath && len(propertyRules) > 0 && d.Name() == "gradle.properties" {
			propertyFiles = append(propertyFiles, relPath)
			return nil
		}
		if regularPath && len(catalogRules) > 0 && strings.HasSuffix(d.Name(), ".kt") && strings.Contains("/"+relPath, "/buildSrc/src/main/") {
			catalogs = append(catalogs, relPath)
			return nil
		}

		var source DependencySourceResult
		var content []byte
		var ok bool
		if d.Name() == "pyproject.toml" {
			content, readErr := os.ReadFile(path)
			policyInputs = append(policyInputs, policyInput{path: relPath, content: content, readError: readErr})
			if readErr == nil {
				source, ok, _, err = ruleset.analyzeDependencySourceWithContent(path, d.Name(), relPath, content, true)
			} else {
				source, ok, _, err = ruleset.analyzeDependencySource(path, d.Name(), relPath)
			}
		} else {
			source, ok, content, err = ruleset.analyzeDependencySource(path, d.Name(), relPath)
		}
		if err != nil {
			return err
		}
		if ok {
			if !regularPath {
				source.localSetup = nil
				source.packageLockLinks = nil
				source.packageJSON = false
			}
			result.Sources = append(result.Sources, source)
		}
		// A Glue job can declare both Python packages and Terraform providers.
		if source.Detector == "terraform.aws_glue_job.python" && source.Analysis.Extraction != ExtractionFailed {
			providers, found, _, err := providerRules.analyzeDependencySourceWithContent(path, d.Name(), relPath, content, true)
			if err != nil {
				return err
			}
			if found {
				result.Sources = append(result.Sources, providers)
			}
		}
		return nil
	})
	if err != nil {
		return ScanResult{}, fmt.Errorf("walk root: %w", err)
	}

	scanDeferred := func(files []string) error {
		for _, rel := range files {
			file := filepath.Join(absRoot, filepath.FromSlash(rel))
			source, ok, _, err := ruleset.analyzeDependencySource(file, filepath.Base(file), rel)
			if err != nil {
				return err
			}
			if ok {
				result.Sources = append(result.Sources, source)
			}
		}
		return nil
	}
	if err := scanDeferred(gradleRoots); err != nil {
		return ScanResult{}, err
	}
	if len(catalogs) > 0 {
		parser := gradleBuildSrcParser{projects: uses.byProject(discoveredPaths, catalogs)}
		for _, index := range catalogRules {
			ruleset.detectors[index].Analyzer = parser
		}
	}
	if len(propertyFiles) > 0 {
		parser := gradlePropertiesParser{projects: properties.byProject(discoveredPaths)}
		for _, index := range propertyRules {
			ruleset.detectors[index].Analyzer = parser
		}
	}
	if err := scanDeferred(append(append(catalogs, propertyFiles...), gradleScripts...)); err != nil {
		return ScanResult{}, err
	}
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
	resolveYarnWorkspaceSelectors(result.Sources, javascript)
	resolveJavaScriptCatalogs(result.Sources, javascript)
	ctx := buildEvaluationContext(result.Sources, policyInputs, discoveredPaths, javascript)
	mapCandidateLockfiles(result.Sources, ctx, discoveredPaths)
	result.CheckRuns, result.Findings = evaluateChecks(absRoot, ctx, result.Sources, ruleset.checks, ruleset.disabledDetectors)
	for index := range result.Sources {
		result.Sources[index].content = nil
	}

	return result, nil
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
