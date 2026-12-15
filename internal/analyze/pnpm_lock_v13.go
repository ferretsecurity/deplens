package analyze

import (
	"encoding/json"
	"path"
	"strings"

	"go.yaml.in/yaml/v4"
	"golang.org/x/mod/semver"
)

type pnpmLockV13 struct {
	Projects map[string]pnpmLockProject `yaml:"projects"`
	Settings struct {
		Catalogs map[string]map[string]pnpmLockProjectDependency `yaml:"catalogs"`
	} `yaml:"settings"`
	workspaceVersions map[string]string
}

type pnpmLockProject struct {
	Name                 string                               `yaml:"name"`
	Dependencies         map[string]pnpmLockProjectDependency `yaml:"dependencies"`
	DevDependencies      map[string]pnpmLockProjectDependency `yaml:"devDependencies"`
	OptionalDependencies map[string]pnpmLockProjectDependency `yaml:"optionalDependencies"`
}

// V13 scalars are specifiers, unlike scalar resolutions in older importers.
type pnpmLockProjectDependency struct {
	Specifier   string `yaml:"specifier"`
	Version     string `yaml:"version"`
	Optional    bool   `yaml:"optional"`
	PeerContext string `yaml:"-"`
}

func (d *pnpmLockProjectDependency) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind == yaml.ScalarNode {
		d.Specifier = node.Value
		return nil
	}
	type dependency pnpmLockProjectDependency
	var wire struct {
		dependency `yaml:",inline"`
		With       map[string]any `yaml:"with"`
	}
	if err := node.Decode(&wire); err != nil {
		return err
	}
	*d = pnpmLockProjectDependency(wire.dependency)
	if wire.With != nil {
		context, err := json.Marshal(wire.With)
		if err != nil {
			return err
		}
		d.PeerContext = string(context)
	}
	return nil
}

func (file pnpmLockV13) rootImporter(packages pnpmLockPackages) pnpmLockImporter {
	file.workspaceVersions = make(map[string]string)
	record := func(name, version string) {
		if _, exists := file.workspaceVersions[name]; exists {
			version = ""
		}
		file.workspaceVersions[name] = version
	}
	for dir, project := range file.Projects {
		if project.Name != "" {
			record(project.Name, "link:"+path.Clean(dir))
		}
	}
	for key := range packages {
		name, version := pnpmLockLocatorNameVersion(key)
		if strings.HasPrefix(version, "file:") {
			record(name, version)
		}
	}
	project := file.Projects["."]
	return pnpmLockImporter{
		Dependencies:         file.projectDependencies(project.Dependencies),
		DevDependencies:      file.projectDependencies(project.DevDependencies),
		OptionalDependencies: file.projectDependencies(project.OptionalDependencies),
	}
}

func (file pnpmLockV13) projectDependencies(values map[string]pnpmLockProjectDependency) map[string]pnpmLockDependency {
	result := make(map[string]pnpmLockDependency, len(values))
	for name, value := range values {
		dep := pnpmLockDependency{
			Specifier:  value.Specifier,
			Version:    value.Version,
			attributes: map[string]string{},
		}
		if value.Specifier != "" {
			dep.attributes["specifier"] = value.Specifier
		}
		if value.Optional {
			dep.attributes["optional"] = "true"
		}
		if value.PeerContext != "" {
			dep.attributes["peer_context"] = value.PeerContext
		}
		resolvedSpecifier := value.Specifier
		if catalog, ok := strings.CutPrefix(value.Specifier, "catalog:"); ok {
			if catalog == "" {
				catalog = "default"
			}
			dep.attributes["catalog_name"] = catalog
			if entry, found := file.Settings.Catalogs[catalog][name]; found {
				resolvedSpecifier = entry.Specifier
				dep.attributes["catalog_specifier"] = entry.Specifier
				if dep.Version == "" {
					dep.Version = entry.Version
				}
			}
		}
		targetName := name
		if target, ok := strings.CutPrefix(resolvedSpecifier, "workspace:"); ok {
			dep.originKind = OriginWorkspace
			if alias, constraint := parseNPMAlias(target); constraint != "" && alias != "" && alias != name {
				targetName = alias
				dep.name = alias
				dep.attributes["declared_name"] = name
			}
		}
		if dep.Version == "" {
			dep.Version = file.impliedProjectVersion(targetName, resolvedSpecifier)
		}
		if alias, ok := strings.CutPrefix(resolvedSpecifier, "npm:"); ok && dep.Version != "" {
			if targetName, _ := parseNPMAlias(alias); targetName != "" && isPNPMLockExactVersion(dep.Version) {
				dep.Version = targetName + "@" + dep.Version
			}
		}
		if len(dep.attributes) == 0 {
			dep.attributes = nil
		}
		result[name] = dep
	}
	return result
}

func (file pnpmLockV13) impliedProjectVersion(name, specifier string) string {
	switch {
	case isPNPMLockExactVersion(specifier):
		return specifier
	case strings.HasPrefix(specifier, "npm:"):
		target, version := parseNPMAlias(strings.TrimPrefix(specifier, "npm:"))
		if target != "" && (isPNPMLockExactVersion(version) || strings.Contains(version, ":")) {
			return target + "@" + version
		}
	case strings.HasPrefix(specifier, "workspace:"):
		target := strings.TrimPrefix(specifier, "workspace:")
		if strings.HasPrefix(target, "./") || strings.HasPrefix(target, "../") {
			return "link:" + target
		}
		return file.workspaceVersions[name]
	case !strings.HasPrefix(specifier, "catalog:") && strings.Contains(specifier, ":"):
		return specifier
	}
	return ""
}

func isPNPMLockExactVersion(version string) bool {
	core, _, _ := strings.Cut(version, "-")
	core, _, _ = strings.Cut(core, "+")
	return strings.Count(core, ".") == 2 && semver.IsValid("v"+strings.TrimPrefix(version, "v"))
}
