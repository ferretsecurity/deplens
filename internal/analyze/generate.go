package analyze

import (
	"crypto/rand"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

type generationPlan struct {
	destination string
	directory   string
	relative    string
	content     []byte
	outcome     GenerationOutcome
}

func GeneratePythonRequirements(result *ScanResult, overwrite bool) error {
	return Generate(result, GenerationPythonRequirements, overwrite)
}

func Generate(result *ScanResult, format GenerationFormat, overwrite bool) error {
	if format != GenerationPythonRequirements && format != GenerationMavenPOM {
		return fmt.Errorf("unsupported generation format %q", format)
	}
	root, err := os.OpenRoot(result.Root)
	if err != nil {
		return fmt.Errorf("open scan root: %w", err)
	}
	defer root.Close()
	generation := &GenerationResult{Format: format, Paths: []string{}, Outcomes: []GenerationOutcome{}}
	var failures []error
	for _, source := range result.Sources {
		if err := generation.generateSource(root, source, overwrite); err != nil {
			failures = append(failures, err)
		}
	}
	slices.Sort(generation.Paths)
	slices.SortFunc(generation.Outcomes, func(a, b GenerationOutcome) int {
		if a.Source != b.Source {
			return strings.Compare(a.Source, b.Source)
		}
		return strings.Compare(a.Location, b.Location)
	})
	result.Generation = generation
	return errors.Join(failures...)
}

func (generation *GenerationResult) generateSource(root *os.Root, source DependencySourceResult, overwrite bool) error {
	format := generation.Format
	if !slices.Contains(source.Generate, format) {
		return nil
	}
	groups := make([]DependencyGroup, 0, len(source.Groups))
	formatGroups := false
	for _, group := range source.Groups {
		if group.Format == format {
			groups = append(groups, group)
			formatGroups = true
		} else if group.Format == "" && len(source.Generate) == 1 {
			groups = append(groups, group)
		}
	}
	var plans []generationPlan
	var failures []error
	recordFailure := func(outcome GenerationOutcome, errs ...error) {
		outcome.Status = "failed"
		for _, err := range errs {
			outcome.Diagnostics = append(outcome.Diagnostics, err.Error())
		}
		generation.Outcomes = append(generation.Outcomes, outcome)
		failures = append(failures, errs...)
	}
	var sourceErrors []error
	if !formatGroups && (source.Analysis.Extraction == ExtractionFailed || source.Analysis.Extraction == ExtractionPartial || source.Analysis.Extraction == ExtractionUnsupported) {
		for _, diagnostic := range source.Diagnostics {
			sourceErrors = append(sourceErrors, fmt.Errorf("cannot generate from %s (%s): %s", source.Path, source.Detector, diagnostic.Message))
		}
		if len(sourceErrors) == 0 {
			sourceErrors = append(sourceErrors, fmt.Errorf("cannot generate from %s (%s): extraction is %s", source.Path, source.Detector, source.Analysis.Extraction))
		}
	}
	if len(groups) == 0 && len(sourceErrors) == 0 {
		sourceErrors = append(sourceErrors, fmt.Errorf("cannot generate from %s (%s): analyzer returned no independent groups", source.Path, source.Detector))
	}
	if len(sourceErrors) > 0 {
		recordFailure(GenerationOutcome{Source: source.Path}, sourceErrors...)
	}
	slices.SortFunc(groups, func(a, b DependencyGroup) int { return strings.Compare(a.Location, b.Location) })
	components := generationGroupComponents(groups)
	usedRelative := make(map[string]string, len(groups))
	for index, group := range groups {
		outcome := GenerationOutcome{Source: source.Path, Group: group.Name, Location: group.Location, Status: GenerationOutcomeStatus(group.State)}
		var errs []error
		for _, diagnostic := range group.Diagnostics {
			errs = append(errs, fmt.Errorf("cannot generate from %s (%s) group at %s: %s", source.Path, source.Detector, group.Location, diagnostic.Message))
		}
		if group.State != GroupReady {
			if len(errs) > 0 {
				recordFailure(outcome, errs...)
			} else {
				generation.Outcomes = append(generation.Outcomes, outcome)
			}
			continue
		}
		component := components[index]
		rel := source.Path + "-" + component + ".generated-requirements.txt"
		directory := ""
		if format == GenerationMavenPOM {
			directory = source.Path + "-" + component + ".generated-maven"
			rel = directory + "/pom.xml"
		}
		if previous, exists := usedRelative[rel]; exists {
			errs = append(errs, fmt.Errorf("generated destination collision for %s groups at %s and %s", source.Path, previous, group.Location))
		}
		usedRelative[rel] = group.Location
		destination := filepath.FromSlash(rel)
		plan := generationPlan{destination: destination, directory: directory, relative: rel, outcome: outcome}
		if err := plan.validateDestination(root, overwrite); err != nil {
			errs = append(errs, err)
		}
		if format == GenerationMavenPOM {
			var err error
			plan.content, err = mavenPOMContent(group.Dependencies)
			if err != nil {
				errs = append(errs, fmt.Errorf("cannot generate from %s (%s) group at %s: %w", source.Path, source.Detector, group.Location, err))
			}
		} else {
			plan.content = pythonRequirementsContent(group.Dependencies)
		}
		if len(errs) > 0 {
			recordFailure(outcome, errs...)
			continue
		}
		plans = append(plans, plan)
	}
	if len(failures) > 0 {
		return errors.Join(failures...)
	}
	for _, plan := range plans {
		if err := writeGeneratedFile(root, plan, overwrite); err != nil {
			recordFailure(plan.outcome, err)
			continue
		}
		plan.outcome.Path = plan.relative
		generation.Paths = append(generation.Paths, plan.relative)
		generation.Outcomes = append(generation.Outcomes, plan.outcome)
	}
	return errors.Join(failures...)
}

func (plan generationPlan) validateDestination(root *os.Root, overwrite bool) error {
	if plan.directory != "" {
		if err := validateGeneratedMavenDirectory(root, plan.directory, overwrite); err != nil {
			return err
		}
	}
	info, err := root.Lstat(plan.destination)
	switch {
	case os.IsNotExist(err):
		return nil
	case err != nil:
		return fmt.Errorf("inspect generated destination %s: %w", plan.relative, err)
	case !overwrite:
		return fmt.Errorf("generated destination already exists: %s", plan.relative)
	case !info.Mode().IsRegular():
		return fmt.Errorf("generated destination is not a regular file: %s", plan.relative)
	}
	return nil
}

func pythonRequirementsContent(dependencies []DependencyReference) []byte {
	var lines strings.Builder
	for _, dep := range dependencies {
		lines.WriteString(dep.Raw)
		lines.WriteByte('\n')
	}
	return []byte(lines.String())
}

type pomProject struct {
	XMLName      xml.Name        `xml:"project"`
	XMLNS        string          `xml:"xmlns,attr"`
	ModelVersion string          `xml:"modelVersion"`
	GroupID      string          `xml:"groupId"`
	ArtifactID   string          `xml:"artifactId"`
	Version      string          `xml:"version"`
	Dependencies []pomDependency `xml:"dependencies>dependency"`
}
type pomDependency struct {
	GroupID    string         `xml:"groupId"`
	ArtifactID string         `xml:"artifactId"`
	Version    string         `xml:"version"`
	Exclusions *pomExclusions `xml:"exclusions,omitempty"`
}
type pomExclusions struct {
	Values []MavenExclusion `xml:"exclusion"`
}

func mavenPOMContent(dependencies []DependencyReference) ([]byte, error) {
	p := pomProject{XMLNS: "http://maven.apache.org/POM/4.0.0", ModelVersion: "4.0.0", GroupID: "dev.deplens.generated", ArtifactID: "dependencies", Version: "1.0.0"}
	for _, dep := range dependencies {
		parts := strings.SplitN(dep.Name, ":", 2)
		if len(parts) != 2 || parts[0] == "" || parts[1] == "" || dep.VersionConstraint == "" {
			return nil, fmt.Errorf("dependency %q does not contain groupId:artifactId and version", dep.Raw)
		}
		item := pomDependency{GroupID: parts[0], ArtifactID: parts[1], Version: dep.VersionConstraint}
		if len(dep.MavenExclusions) > 0 {
			item.Exclusions = &pomExclusions{Values: dep.MavenExclusions}
		}
		p.Dependencies = append(p.Dependencies, item)
	}
	body, _ := xml.MarshalIndent(p, "", "  ")
	return append([]byte(xml.Header), append(body, '\n')...), nil
}

func validateGeneratedMavenDirectory(root *os.Root, relative string, overwrite bool) error {
	path := filepath.FromSlash(relative)
	info, err := root.Lstat(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("inspect generated directory %s: %w", relative, err)
	}
	if !overwrite {
		return fmt.Errorf("generated destination already exists: %s", relative)
	}
	if !info.IsDir() {
		return fmt.Errorf("generated destination is not a directory: %s", relative)
	}
	directory, err := root.Open(path)
	if err != nil {
		return fmt.Errorf("inspect generated directory %s: %w", relative, err)
	}
	defer directory.Close()
	entries, err := directory.ReadDir(-1)
	if err != nil {
		return fmt.Errorf("inspect generated directory %s: %w", relative, err)
	}
	// File.ReadDir does not sort, and the error must name the same entry on each run.
	slices.SortFunc(entries, func(a, b os.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
	for _, entry := range entries {
		if entry.Name() != "pom.xml" {
			return fmt.Errorf("generated directory contains unmanaged entry: %s/%s", relative, entry.Name())
		}
	}
	return nil
}

// generationGroupComponents keeps ordinary names readable while making every
// selected source node addressable. Name conversion happens before collision
// detection so names such as "daily job" and "daily/job" are disambiguated.
func generationGroupComponents(groups []DependencyGroup) []string {
	base := make([]string, len(groups))
	counts := make(map[string]int, len(groups))
	for i, group := range groups {
		if group.Name == "" {
			base[i] = "group"
		} else {
			base[i] = safeFilenameComponent(group.Name)
		}
		counts[base[i]]++
	}
	components := make([]string, len(groups))
	used := make(map[string]struct{}, len(groups))
	for i, group := range groups {
		component := base[i]
		if group.Name == "" || counts[component] > 1 {
			component += "-at-" + locationFilenameComponent(group.Location)
		}
		candidate := component
		for suffix := 2; ; suffix++ {
			if _, exists := used[candidate]; !exists {
				break
			}
			candidate = fmt.Sprintf("%s-%d", component, suffix)
		}
		used[candidate] = struct{}{}
		components[i] = candidate
	}
	return components
}

func safeFilenameComponent(value string) string {
	var b strings.Builder
	separator := false
	for _, r := range value {
		safe := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' || r == '.'
		if safe {
			b.WriteRune(r)
			separator = false
		} else if !separator {
			b.WriteByte('-')
			separator = true
		}
	}
	component := b.String()
	if component == "" || component == "." || component == ".." {
		return "group"
	}
	return component
}

func locationFilenameComponent(location string) string {
	component := strings.Trim(safeFilenameComponent(strings.TrimPrefix(location, ".")), "-.")
	if component == "group" {
		return "root"
	}
	return component
}

func writeGeneratedFile(root *os.Root, plan generationPlan, overwrite bool) error {
	if plan.directory != "" {
		if err := root.MkdirAll(filepath.Dir(plan.destination), 0o755); err != nil {
			return fmt.Errorf("create generated directory %s: %w", plan.directory, err)
		}
	}
	if !overwrite {
		file, err := root.OpenFile(plan.destination, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err != nil {
			return fmt.Errorf("create generated file %s: %w", plan.relative, err)
		}
		if _, err = file.Write(plan.content); err != nil {
			file.Close()
			return fmt.Errorf("write generated file %s: %w", plan.relative, err)
		}
		if err := file.Close(); err != nil {
			return fmt.Errorf("close generated file %s: %w", plan.relative, err)
		}
		return nil
	}

	temporaryName := filepath.Join(filepath.Dir(plan.destination), ".deplens-generated-"+rand.Text())
	temporary, err := root.OpenFile(temporaryName, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("create temporary generated file for %s: %w", plan.relative, err)
	}
	defer root.Remove(temporaryName)
	if err := temporary.Chmod(0o644); err != nil {
		temporary.Close()
		return fmt.Errorf("set permissions on temporary generated file for %s: %w", plan.relative, err)
	}
	if _, err := temporary.Write(plan.content); err != nil {
		temporary.Close()
		return fmt.Errorf("write temporary generated file for %s: %w", plan.relative, err)
	}
	if err := temporary.Close(); err != nil {
		return fmt.Errorf("close temporary generated file for %s: %w", plan.relative, err)
	}
	if err := root.Rename(temporaryName, plan.destination); err != nil {
		return fmt.Errorf("replace generated file %s: %w", plan.relative, err)
	}
	return nil
}
