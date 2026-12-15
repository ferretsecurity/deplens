package analyze

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"

	"github.com/BurntSushi/toml"
)

type uvLockParser struct{}

type uvLockFile struct {
	Version  *int             `toml:"version"`
	Packages []toml.Primitive `toml:"package"`
}

type uvLockPackage struct {
	Name              string        `toml:"name"`
	Version           string        `toml:"version"`
	ResolutionMarkers []string      `toml:"resolution-markers"`
	Source            *uvLockSource `toml:"source"`

	// Malformed edges must not prevent extraction from the package records.
	Dependencies toml.Primitive `toml:"dependencies"`
	Optional     toml.Primitive `toml:"optional-dependencies"`
	Development  toml.Primitive `toml:"dev-dependencies"`
	Groups       toml.Primitive `toml:"dependency-groups"`
}

type uvLockSource struct {
	Editable  *string `toml:"editable"`
	Workspace *bool   `toml:"workspace"`
	Virtual   *string `toml:"virtual"`
	Path      *string `toml:"path"`
	Git       *string `toml:"git"`
	URL       *string `toml:"url"`
}

type uvLockEdge struct {
	Name    string  `toml:"name"`
	Version *string `toml:"version"`
	// A pointer distinguishes an omitted source from one that decodes to a nil map.
	Source *map[string]string `toml:"source"`
	Marker string             `toml:"marker"`
	Extra  []string           `toml:"extra"`
}

func newUVLockParser(raw uvLockMatcherConfig) (sourceAnalyzer, error) {
	return uvLockParser{}, nil
}

func (p uvLockParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	var file uvLockFile
	meta, err := toml.NewDecoder(bytes.NewReader(content)).Decode(&file)
	if err != nil {
		return sourceAnalyzerResult{}, fmt.Errorf("parse toml file %q: %w", path, err)
	}
	packages := make([]uvLockPackage, len(file.Packages))
	for i, raw := range file.Packages {
		if err := meta.PrimitiveDecode(raw, &packages[i]); err != nil {
			return sourceAnalyzerResult{}, fmt.Errorf("parse toml file %q: %w", path, err)
		}
	}
	if file.Version == nil {
		return sourceAnalyzerResult{}, nil
	}

	referenced := uvLockReferencedRoots(&meta, packages, file.Packages)
	var projects []ProjectIdentity
	var incomplete []string
	dependencies := make([]DependencyReference, 0, len(packages))
	for i, pkg := range packages {
		if pkg.Name == "" {
			incomplete = append(incomplete, fmt.Sprintf("package[%d]: expected a package name", i))
			continue
		}
		if pkg.Source != nil {
			if kind, path := pkg.Source.project(); kind != "" {
				if strings.TrimSpace(pkg.Name) != "" && strings.TrimSpace(pkg.Version) != "" {
					projects = append(projects, ProjectIdentity{Name: pkg.Name, Version: pkg.Version, Kind: kind, Path: path})
				}
				// A resolved edge can also make an editable root a dependency.
				if kind != "editable" || !referenced[i] {
					continue
				}
			}
			if pkg.Source.Path != nil || (pkg.Version == "" && pkg.Source.Editable != nil && strings.TrimSpace(*pkg.Source.Editable) != "") {
				dependencies = append(dependencies, DependencyReference{
					Raw:               pkg.Name,
					Name:              pkg.Name,
					ResolutionMarkers: pkg.ResolutionMarkers,
					OriginKind:        OriginPath,
				})
				continue
			}
		}
		if pkg.Version == "" {
			incomplete = append(incomplete, fmt.Sprintf("package[%d]: expected a package version", i))
			continue
		}
		origin := OriginRegistry
		if pkg.Source != nil {
			switch {
			case pkg.Source.Git != nil:
				origin = OriginGit
			case pkg.Source.URL != nil:
				origin = OriginURL
			case pkg.Source.Editable != nil:
				origin = OriginPath
			}
		}
		dependencies = append(dependencies, DependencyReference{
			OriginKind:        origin,
			Raw:               pkg.Name + "==" + pkg.Version,
			Name:              pkg.Name,
			Version:           pkg.Version,
			ResolutionMarkers: pkg.ResolutionMarkers,
		})
	}

	if len(dependencies) == 0 {
		dependencies = nil
	}
	if *file.Version != 1 {
		result := semanticAnalyzerResult(dependencies, nil)
		result.Projects = projects
		return withUnsupportedLockfileVersions(result, "uv", fmt.Sprint(*file.Version)), nil
	}
	result := semanticAnalyzerResult(dependencies, incomplete)
	result.Projects = projects
	return result, nil
}

func (s uvLockSource) project() (kind, path string) {
	switch {
	case s.Virtual != nil:
		return "virtual", *s.Virtual
	case s.Workspace != nil && *s.Workspace:
		return "workspace", ""
	case s.Editable != nil && isSelfEditableSource(*s.Editable):
		return "editable", *s.Editable
	}
	return "", ""
}

var uvLockNameSeparators = regexp.MustCompile(`[-_.]+`)

func uvLockName(name string) string {
	name = strings.ToLower(name)
	if strings.ContainsAny(name, "_.") || strings.Contains(name, "--") {
		return uvLockNameSeparators.ReplaceAllString(name, "-")
	}
	return name
}

func uvLockReferencedRoots(meta *toml.MetaData, packages []uvLockPackage, rawPackages []toml.Primitive) map[int]bool {
	roots := make(map[string]int)
	names := make(map[string]int)
	for i, pkg := range packages {
		name := uvLockName(pkg.Name)
		names[name]++
		if strings.TrimSpace(name) == "" || strings.TrimSpace(pkg.Version) == "" ||
			pkg.Source == nil || pkg.Source.Editable == nil || !isSelfEditableSource(*pkg.Source.Editable) {
			continue
		}
		var raw struct {
			Source map[string]string `toml:"source"`
		}
		// Confirm that the source has only an editable path.
		if meta.PrimitiveDecode(rawPackages[i], &raw) == nil && len(raw.Source) == 1 && raw.Source["editable"] == *pkg.Source.Editable {
			roots[name] = i
		}
	}
	// Even a package filtered from inventory can make an edge ambiguous.
	for name := range roots {
		if names[name] != 1 {
			delete(roots, name)
		}
	}
	if len(roots) == 0 {
		return nil
	}

	referenced := make(map[int]bool)
	for i, pkg := range packages {
		if strings.TrimSpace(pkg.Name) == "" {
			continue
		}
		lists := []toml.Primitive{pkg.Dependencies}
		for _, raw := range []toml.Primitive{pkg.Optional, pkg.Development, pkg.Groups} {
			var groups map[string]toml.Primitive
			if meta.PrimitiveDecode(raw, &groups) == nil {
				for _, list := range groups {
					lists = append(lists, list)
				}
			}
		}
		for _, list := range lists {
			var edges []toml.Primitive
			if meta.PrimitiveDecode(list, &edges) != nil {
				continue
			}
			for _, raw := range edges {
				var edge uvLockEdge
				if meta.PrimitiveDecode(raw, &edge) != nil {
					continue
				}
				name := uvLockName(edge.Name)
				target, ok := roots[name]
				if !ok || i == target || !edge.matches(packages[target]) {
					continue
				}
				if uvLockKnownEdgeFields(meta, raw) {
					referenced[target] = true
					delete(roots, name)
				}
			}
		}
		if len(roots) == 0 {
			break
		}
	}
	return referenced
}

func (edge uvLockEdge) matches(pkg uvLockPackage) bool {
	return (edge.Version == nil || *edge.Version == pkg.Version) &&
		(edge.Source == nil || len(*edge.Source) == 1 && (*edge.Source)["editable"] == *pkg.Source.Editable)
}

func uvLockKnownEdgeFields(meta *toml.MetaData, raw toml.Primitive) bool {
	var fields map[string]toml.Primitive
	if meta.PrimitiveDecode(raw, &fields) != nil {
		return false
	}
	for key := range fields {
		switch key {
		case "name", "version", "source", "marker", "extra":
		default:
			return false
		}
	}
	return true
}

func isSelfEditableSource(value string) bool {
	switch strings.TrimSpace(value) {
	case ".", "./":
		return true
	default:
		return false
	}
}
