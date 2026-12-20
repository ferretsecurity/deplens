package render

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/ferretsecurity/deplens/internal/analyze"
)

func displayDependency(d analyze.DependencyReference) string {
	if d.PackageType == "docker" && d.Attributes["default_image"] != "" {
		d.Version = d.VersionConstraint
	}
	if d.PackageType == "maven" && d.Raw != "" {
		return displayMavenDependency(d)
	}
	if digest := d.Attributes["digest"]; d.PackageType == "docker" && d.Name != "" && digest != "" {
		image := d.Name
		if d.Version != "" {
			image += ":" + d.Version
		}
		return image + "@" + digest
	}
	if d.Name != "" && d.VersionConstraint != "" && (d.SourceGroup == "tools" || d.SourceGroup == "tool-versions") {
		return d.Name + "@" + d.VersionConstraint
	}
	if d.PackageType == "npm" && d.Relationship == analyze.RelationshipDirect && d.Raw != "" {
		return d.Raw
	}
	if d.Name != "" && d.Version != "" {
		return d.Name + "@" + d.Version
	}
	if d.Name != "" && d.VersionConstraint != "" {
		if d.PackageType == "pypi" {
			return d.Name + " " + d.VersionConstraint
		}
		if d.PackageType == "generic" {
			if strings.HasPrefix(d.SourceGroup, "features.ghcr.io/devcontainers/features/") {
				return d.Name + "@" + d.VersionConstraint
			}
			switch d.SourceGroup {
			case ".python-version", ".nvmrc", ".node-version", ".ruby-version", ".bun-version",
				".terraform-version", ".bazelversion", "rust-toolchain", "rust-toolchain.toml",
				"module", "terraform.source":
				return d.Name + "@" + d.VersionConstraint
			}
		}
		if (d.PackageType == "github" && d.SourceGroup == "version") ||
			d.PackageType == "npm" || strings.HasSuffix(d.Raw, "@"+d.VersionConstraint) ||
			(d.PackageType == "generic" && strings.HasPrefix(d.Raw, d.Name+"@")) {
			return d.Name + "@" + d.VersionConstraint
		}
		return d.Name + d.VersionConstraint
	}
	if d.Name != "" {
		return d.Name
	}
	return d.Raw
}

func displayMavenDependency(d analyze.DependencyReference) string {
	if d.Name == "" || strings.Contains(d.Name, "${") || strings.Contains(d.VersionConstraint, "${") {
		return d.Raw
	}
	separators := strings.Count(d.Raw, ":")
	managed := separators == 1 && d.VersionConstraint != ""
	if separators == 0 || (!managed && !strings.Contains(d.Raw, "${")) {
		return d.Raw
	}
	version := d.VersionConstraint
	if strings.HasPrefix(version, "[") && strings.HasSuffix(version, "]") && !strings.Contains(version, ",") {
		version = strings.TrimSuffix(strings.TrimPrefix(version, "["), "]")
	}
	if version == "" {
		return d.Name
	}
	return d.Name + ":" + version
}

type HumanOptions struct {
	ShowWithoutDependencies bool
}

func Human(result analyze.ScanResult, opts HumanOptions) string {
	if len(result.Sources) == 0 && len(result.Findings) == 0 {
		return fmt.Sprintf("Root: %s\nNo dependency sources found.\n%s", result.Root, renderFailedChecks(result.CheckRuns)+renderDisabledChecks(result.CheckRuns)+renderGeneration(result.Generation))
	}

	sources := slices.Clone(result.Sources)
	slices.SortFunc(sources, func(a, b analyze.DependencySourceResult) int {
		if a.Path == b.Path {
			switch {
			case a.Detector < b.Detector:
				return -1
			case a.Detector > b.Detector:
				return 1
			default:
				return 0
			}
		}
		if a.Path < b.Path {
			return -1
		}
		return 1
	})

	visibleSources := filterVisibleSources(sources, opts)
	var b strings.Builder
	b.WriteString(fmt.Sprintf("Root: %s\n\n", result.Root))
	b.WriteString(fmt.Sprintf("Found %d dependency %s:\n", len(sources), pluralize(len(sources), "source", "sources")))
	for _, source := range visibleSources {
		b.WriteString("\n")
		b.WriteString(fmt.Sprintf("%s %s\n", source.Path, sourceStatusLabel(source)))
		for _, project := range source.Projects {
			fmt.Fprintf(&b, "  project: %s@%s\n", project.Name, project.Version)
		}
		b.WriteString(renderDependencies(source.Dependencies))
		b.WriteString(renderDiagnostics(source.Diagnostics))
	}
	b.WriteString(renderFailedChecks(result.CheckRuns) + renderDisabledChecks(result.CheckRuns))
	b.WriteString(renderFindings(result.Findings))
	b.WriteString(renderGeneration(result.Generation))
	return b.String()
}

func renderGeneration(result *analyze.GenerationResult) string {
	if result == nil {
		return ""
	}
	var b strings.Builder
	label := "requirements"
	if result.Format == analyze.GenerationMavenPOM {
		label = "Maven POM"
	}
	b.WriteString(fmt.Sprintf("\nGenerated %d %s %s:\n", len(result.Paths), label, pluralize(len(result.Paths), "file", "files")))
	for _, outcome := range result.Outcomes {
		switch outcome.Status {
		case "ready":
			b.WriteString(fmt.Sprintf("  %s (%s) -> %s\n", outcome.Source, outcome.Group, outcome.Path))
		case "failed":
			fmt.Fprintf(&b, "  %s", outcome.Source)
			if outcome.Group != "" {
				fmt.Fprintf(&b, " (%s)", outcome.Group)
			}
			b.WriteString(" failed\n")
		default:
			b.WriteString(fmt.Sprintf("  %s (%s) skipped: %s dependencies\n", outcome.Source, outcome.Group, outcome.Status))
		}
	}
	return b.String()
}

func JSON(result analyze.ScanResult) ([]byte, error) {
	if result.SchemaVersion == 0 {
		result.SchemaVersion = 1
	}
	if result.Sources == nil {
		result.Sources = make([]analyze.DependencySourceResult, 0)
	}
	if result.CheckRuns == nil {
		result.CheckRuns = make([]analyze.CheckRun, 0)
	}
	if result.Findings == nil {
		result.Findings = make([]analyze.Finding, 0)
	}
	var b bytes.Buffer
	encoder := json.NewEncoder(&b)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(result); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func renderFindings(findings []analyze.Finding) string {
	if len(findings) == 0 {
		return ""
	}
	ordered := slices.Clone(findings)
	slices.SortFunc(ordered, func(a, b analyze.Finding) int {
		if a.Subject.ProjectRoot != b.Subject.ProjectRoot {
			return strings.Compare(a.Subject.ProjectRoot, b.Subject.ProjectRoot)
		}
		if a.CheckID != b.CheckID {
			return strings.Compare(string(a.CheckID), string(b.CheckID))
		}
		aPath, bPath := "", ""
		if len(a.Locations) > 0 {
			aPath = a.Locations[0].Path
		}
		if len(b.Locations) > 0 {
			bPath = b.Locations[0].Path
		}
		return strings.Compare(aPath, bPath)
	})
	var b strings.Builder
	b.WriteString(fmt.Sprintf("\nFound %d policy %s:\n", len(ordered), pluralize(len(ordered), "finding", "findings")))
	for _, finding := range ordered {
		location := finding.Subject.ProjectRoot
		if len(finding.Locations) > 0 {
			location = finding.Locations[0].Path
		}
		b.WriteString(fmt.Sprintf("\n%s [%s] %s\n", location, finding.Severity, finding.Summary))
		b.WriteString(fmt.Sprintf("  check: %s\n", finding.CheckID))
		if expected := finding.Evidence["expected_lockfile"]; expected != "" {
			b.WriteString(fmt.Sprintf("  expected: %s\n", expected))
		}
		if conflicting := finding.Evidence["conflicting_lockfiles"]; conflicting != "" {
			b.WriteString(fmt.Sprintf("  conflicting: %s\n", conflicting))
		}
		b.WriteString(fmt.Sprintf("  remediation: %s\n", finding.Remediation))
	}
	return b.String()
}

func renderFailedChecks(runs []analyze.CheckRun) string {
	failed := slices.DeleteFunc(slices.Clone(runs), func(run analyze.CheckRun) bool {
		return run.Status != analyze.CheckFailed
	})
	if len(failed) == 0 {
		return ""
	}
	slices.SortFunc(failed, func(a, b analyze.CheckRun) int {
		if a.Subject.ProjectRoot != b.Subject.ProjectRoot {
			return strings.Compare(a.Subject.ProjectRoot, b.Subject.ProjectRoot)
		}
		return strings.Compare(string(a.CheckID), string(b.CheckID))
	})
	var b strings.Builder
	b.WriteString(fmt.Sprintf("\nFound %d failed policy %s:\n", len(failed), pluralize(len(failed), "check", "checks")))
	for _, run := range failed {
		subject := run.Subject.ProjectRoot
		if subject == "" {
			subject = "."
		}
		b.WriteString(fmt.Sprintf("\n%s [failed] %s\n", subject, run.CheckID))
		b.WriteString(fmt.Sprintf("  reason: %s\n", run.ReasonCode))
		if run.Detail != "" {
			b.WriteString(fmt.Sprintf("  detail: %s\n", run.Detail))
		}
	}
	return b.String()
}

func sourceStatusLabel(source analyze.DependencySourceResult) string {
	form := string(source.Form)
	if source.Analysis.Presence == analyze.PresenceAbsent {
		return fmt.Sprintf("[%s · no dependency references]", form)
	}
	switch source.Analysis {
	case analyze.SourceAnalysis{Presence: analyze.PresencePresent, Extraction: analyze.ExtractionComplete}:
		return fmt.Sprintf("[%s · %d %s]", form, len(source.Dependencies), pluralize(len(source.Dependencies), "dependency", "dependencies"))
	case analyze.SourceAnalysis{Presence: analyze.PresencePresent, Extraction: analyze.ExtractionPartial}:
		return fmt.Sprintf("[%s · %d %s · partial]", form, len(source.Dependencies), pluralize(len(source.Dependencies), "dependency", "dependencies"))
	case analyze.SourceAnalysis{Presence: analyze.PresencePresent, Extraction: analyze.ExtractionUnsupported}:
		return fmt.Sprintf("[%s · references present, not extracted]", form)
	case analyze.SourceAnalysis{Presence: analyze.PresenceUnknown, Extraction: analyze.ExtractionFailed}:
		return fmt.Sprintf("[%s · analysis failed]", form)
	default:
		return fmt.Sprintf("[%s · identified only]", form)
	}
}

func renderDependencies(dependencies []analyze.DependencyReference) string {
	if len(dependencies) == 0 {
		return ""
	}

	allUngrouped := true
	for _, dependency := range dependencies {
		if dependency.SourceGroup != "" {
			allUngrouped = false
			break
		}
	}
	if allUngrouped {
		var b strings.Builder
		for _, dependency := range dependencies {
			b.WriteString(fmt.Sprintf("  - %s\n", displayDependency(dependency)))
		}
		return b.String()
	}

	order := make([]string, 0, len(dependencies))
	grouped := make(map[string][]string, len(dependencies))
	for _, dependency := range dependencies {
		groupName := dependency.SourceGroup
		if groupName == "" {
			groupName = "[default group]"
		}
		if _, exists := grouped[groupName]; !exists {
			order = append(order, groupName)
		}
		grouped[groupName] = append(grouped[groupName], displayDependency(dependency))
	}

	var b strings.Builder
	for _, groupName := range order {
		if groupName == "[default group]" {
			b.WriteString("  [default group]\n")
		} else {
			b.WriteString(fmt.Sprintf("  %s:\n", groupName))
		}
		for _, dependency := range grouped[groupName] {
			b.WriteString(fmt.Sprintf("    - %s\n", dependency))
		}
	}
	return b.String()
}

func renderDiagnostics(diagnostics []analyze.Diagnostic) string {
	var b strings.Builder
	for _, diagnostic := range diagnostics {
		b.WriteString(fmt.Sprintf("  %s [%s]: %s\n", diagnostic.Severity, diagnostic.Code, diagnostic.Message))
	}
	return b.String()
}

func filterVisibleSources(sources []analyze.DependencySourceResult, opts HumanOptions) []analyze.DependencySourceResult {
	if opts.ShowWithoutDependencies {
		return sources
	}
	filtered := make([]analyze.DependencySourceResult, 0, len(sources))
	for _, source := range sources {
		if source.Analysis.Presence != analyze.PresenceAbsent || len(source.Projects) > 0 {
			filtered = append(filtered, source)
		}
	}
	return filtered
}

func pluralize(count int, singular, plural string) string {
	if count == 1 {
		return singular
	}
	return plural
}

// Other skip reasons retain their existing JSON-only presentation.
func renderDisabledChecks(runs []analyze.CheckRun) string {
	var b strings.Builder
	for _, run := range runs {
		if run.Status != analyze.CheckSkipped || run.ReasonCode != "detector-disabled" {
			continue
		}
		subject := run.Subject.ProjectRoot
		if subject == "" {
			subject = "."
		}
		fmt.Fprintf(&b, "\n%s [skipped] %s\n  reason: %s\n  detail: %s\n", subject, run.CheckID, run.ReasonCode, run.Detail)
	}
	return b.String()
}
