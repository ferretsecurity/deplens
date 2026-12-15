package analyze

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v4"
)

type helmChartParser struct{}

type helmChartFile struct {
	APIVersion   string                `yaml:"apiVersion"`
	Name         string                `yaml:"name"`
	Version      string                `yaml:"version"`
	Dependencies []helmChartDependency `yaml:"dependencies"`
}

type helmChartDependency struct {
	Name       string `yaml:"name"`
	Version    string `yaml:"version"`
	Repository string `yaml:"repository"`
}

type helmChartRequirements struct {
	Dependencies []helmChartDependency `yaml:"dependencies"`
	Roles        yaml.Node             `yaml:"roles"`
	Collections  yaml.Node             `yaml:"collections"`
}

func newHelmChartParser(helmChartMatcherConfig) (sourceAnalyzer, error) {
	return helmChartParser{}, nil
}

func (p helmChartParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	return p.AnalyzeInRoot(filepath.Dir(path), path, content)
}

func (helmChartParser) AnalyzeInRoot(scanRoot, path string, content []byte) (sourceAnalyzerResult, error) {
	var chart helmChartFile
	if err := yaml.Unmarshal(content, &chart); err != nil {
		return sourceAnalyzerResult{}, fmt.Errorf("parse Helm chart %q: %w", path, err)
	}
	if strings.TrimSpace(chart.Name) == "" || strings.TrimSpace(chart.Version) == "" {
		return sourceAnalyzerResult{}, nil
	}
	apiVersion := strings.TrimSpace(chart.APIVersion)
	var requirements *helmChartRequirements
	if apiVersion == "v1" || apiVersion == "" {
		var err error
		requirements, err = readHelmChartRequirements(scanRoot, path)
		if err != nil {
			if apiVersion == "" {
				return sourceAnalyzerResult{}, nil
			}
			return sourceAnalyzerResult{}, err
		}
		if requirements != nil {
			chart.Dependencies = requirements.Dependencies
		} else if apiVersion == "" {
			return sourceAnalyzerResult{}, nil
		}
	}

	dependencies := make([]DependencyReference, 0, len(chart.Dependencies))
	incomplete := make([]string, 0)
	for index, entry := range chart.Dependencies {
		dependency, message := helmChartDependencyReference(entry, index)
		if message != "" {
			incomplete = append(incomplete, message)
			continue
		}
		dependencies = append(dependencies, dependency)
	}

	sortDependencyReferences(dependencies)
	result := semanticAnalyzerResult(dependencies, incomplete)
	result.helmRequirements = requirements != nil && requirements.Roles.Kind == 0 && requirements.Collections.Kind == 0
	return result, nil
}

func readHelmChartRequirements(scanRoot, chartPath string) (*helmChartRequirements, error) {
	root, err := os.OpenRoot(scanRoot)
	if err != nil {
		return nil, fmt.Errorf("open Helm chart scan root: %w", err)
	}
	defer root.Close()
	chartDir, err := filepath.Rel(scanRoot, filepath.Dir(chartPath))
	if err != nil {
		return nil, fmt.Errorf("locate Helm chart in scan root: %w", err)
	}
	requirementsPath := filepath.Join(chartDir, "requirements.yaml")
	content, err := readRegularFile(root, requirementsPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read Helm requirements %q within scan root: %w", requirementsPath, err)
	}
	var document yaml.Node
	if err := yaml.Unmarshal(content, &document); err != nil {
		return nil, fmt.Errorf("parse Helm requirements %q: %w", requirementsPath, err)
	}
	if len(document.Content) == 0 || document.Content[0].Kind != yaml.MappingNode {
		return nil, nil
	}
	var requirements helmChartRequirements
	if err := document.Decode(&requirements); err != nil {
		return nil, fmt.Errorf("parse Helm requirements %q: %w", requirementsPath, err)
	}
	if requirements.Dependencies == nil {
		return nil, nil
	}
	return &requirements, nil
}

func helmChartDependencyReference(entry helmChartDependency, index int) (DependencyReference, string) {
	name := strings.TrimSpace(entry.Name)
	if name == "" {
		return DependencyReference{}, fmt.Sprintf("dependencies[%d]: name is required", index)
	}
	version := strings.TrimSpace(entry.Version)
	if version == "" {
		return DependencyReference{}, fmt.Sprintf("dependencies[%d].%s: version is required", index, name)
	}

	dependency := DependencyReference{
		Raw:               name + "@" + version,
		Name:              name,
		VersionConstraint: version,
		SourceGroup:       "dependencies",
		OriginKind:        OriginRegistry,
		Relationship:      RelationshipDirect,
		Scope:             ScopeRuntime,
	}
	if repository := strings.TrimSpace(entry.Repository); repository != "" {
		if path, ok := strings.CutPrefix(repository, "file://"); ok {
			if path == "" {
				return DependencyReference{}, fmt.Sprintf("dependencies[%d].%s.repository: local path is required", index, name)
			}
			dependency.OriginKind = OriginPath
			dependency.Attributes = map[string]string{"source_path": path}
		} else {
			dependency.Attributes = map[string]string{"source_url": repository}
		}
	}
	return dependency, ""
}
