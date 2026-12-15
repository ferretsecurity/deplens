package analyze

import (
	"fmt"
	"strings"

	"go.yaml.in/yaml/v4"
)

type javascriptCatalogConfig struct {
	path     string
	root     string
	manager  string
	catalogs map[string]map[string]string
	err      error
}

func resolveJavaScriptCatalogs(sources []DependencySourceResult, projects javascriptProjects) {
	configs := make(map[string][]javascriptCatalogConfig)
	// Catalog lookup has narrower boundaries than lockfile ownership.
	projects.yarn = make(map[string]bool)
	for _, source := range sources {
		if source.Detector == "js" {
			manifest := projects.manifests[repositoryParent(source.Path)]
			if manifest.hasWorkspaces && manifest.hasCatalogs && manifest.manager != "yarn" {
				config := javascriptCatalogConfig{path: source.Path, root: manifest.root, manager: "bun"}
				config.catalogs, config.err = readBunCatalogs(source.content)
				configs[config.root] = append(configs[config.root], config)
			}
			continue
		}
		if source.Detector != "js-pnpm-workspace" && source.Detector != "js-yarnrc" {
			continue
		}
		config := javascriptCatalogConfig{path: source.Path, root: repositoryParent(source.Path), manager: "pnpm"}
		if source.Detector == "js-yarnrc" {
			config.manager = "yarn"
		}
		config.catalogs, config.err = readJavaScriptCatalogs(source.content, config.manager)
		if config.manager == "yarn" {
			manifest := projects.manifests[config.root]
			if config.err == nil && len(config.catalogs) == 0 && !manifest.hasWorkspaces && manifest.manager == "" {
				continue
			}
			projects.yarn[config.root] = true
		}
		if config.manager == "pnpm" && config.err == nil {
			config.err = projects.pnpm[config.root].err
		}
		configs[config.root] = append(configs[config.root], config)
	}
	for index := range sources {
		source := &sources[index]
		if source.Detector != "js" && source.Detector != "js-pnpm-workspace" {
			continue
		}
		var config *javascriptCatalogConfig
		var ownerErr error
		ownerResolved := false
		for index := range source.Dependencies {
			dependency := &source.Dependencies[index]
			specifier := strings.TrimPrefix(dependency.Raw, dependency.Name+"@")
			if !strings.HasPrefix(specifier, "catalog:") {
				continue
			}
			catalogName := strings.TrimPrefix(specifier, "catalog:")
			if dependency.Attributes == nil {
				dependency.Attributes = make(map[string]string)
			}
			if !ownerResolved {
				config, ownerErr = javascriptCatalogOwner(repositoryParent(source.Path), configs, projects)
				ownerResolved = true
			}
			err := ownerErr
			if config != nil {
				dependency.Attributes["catalog_source"] = config.path
				if config.manager == "bun" {
					catalogName = strings.TrimSpace(catalogName)
				}
				if (config.manager == "pnpm" || config.manager == "bun") && catalogName == "" {
					catalogName = "default"
				}
				if dependency.SourceGroup == "pnpm.overrides" && config.manager != "pnpm" {
					err = fmt.Errorf("pnpm overrides require a pnpm catalog")
				}
				if source.Detector == "js" && dependency.SourceGroup == "overrides" && (config.manager != "bun" || config.path != source.Path) {
					err = fmt.Errorf("catalog overrides require a Bun catalog in the same manifest")
				}
			}
			dependency.Attributes["catalog_name"] = catalogName
			if catalogName == "" {
				dependency.Attributes["catalog_name"] = "default"
			}
			if err == nil {
				target, ok := config.catalogs[catalogName][dependency.Name]
				if !ok {
					err = fmt.Errorf("catalog %q has no entry for %q", dependency.Attributes["catalog_name"], dependency.Name)
				} else {
					dependency.Attributes["catalog_specifier"] = target
					resolved := packageJSONDependency(dependency.Name, target, dependency.SourceGroup, dependency.Scope)
					if strings.HasPrefix(target, "catalog:") || resolved.OriginKind == "" ||
						(config.manager == "bun" && !validBunCatalogTarget(target, resolved)) {
						err = fmt.Errorf("catalog target %q cannot be normalized", target)
					} else {
						resolved.Raw = dependency.Raw
						resolved.PackageType = dependency.PackageType
						resolved.Relationship = dependency.Relationship
						if resolved.Attributes == nil {
							resolved.Attributes = make(map[string]string)
						}
						for key, value := range dependency.Attributes {
							resolved.Attributes[key] = value
						}
						*dependency = resolved
						applyDependencyVERS(source.Dependencies[index : index+1])
					}
				}
			}
			if err != nil {
				source.Analysis.Extraction = ExtractionPartial
				source.Diagnostics = append(source.Diagnostics, Diagnostic{
					Severity: DiagnosticWarning, Code: "javascript-catalog-unresolved",
					Message: fmt.Sprintf("%s.%s: cannot resolve %q: %v", dependency.SourceGroup, dependency.Name, specifier, err),
				})
			}
		}
	}
}

func javascriptCatalogOwner(root string, configs map[string][]javascriptCatalogConfig, projects javascriptProjects) (*javascriptCatalogConfig, error) {
	owner := root
	for {
		if candidates := configs[owner]; len(candidates) > 0 {
			if len(candidates) != 1 {
				return nil, fmt.Errorf("multiple catalog configurations at %q", projectSubject(owner).ProjectRoot)
			}
			config := &candidates[0]
			if config.err != nil {
				return config, fmt.Errorf("parse %s: %w", config.path, config.err)
			}
			manifest := projects.manifests[root]
			ownerManifest := projects.manifests[owner]
			if manifest.managerInvalid || ownerManifest.managerInvalid ||
				(manifest.manager != "" && manifest.manager != config.manager) ||
				(ownerManifest.manager != "" && ownerManifest.manager != config.manager) {
				return config, fmt.Errorf("package manager conflicts with %s", config.path)
			}
			memberOf := projects.owner(root, config.manager)
			if config.manager == "yarn" && memberOf != config.root {
				memberOf = projects.findOwner(root, "yarn")
			}
			if memberOf != config.root {
				return config, fmt.Errorf("manifest is not a member of %s", config.path)
			}
			return config, nil
		}
		if owner == "" {
			return nil, fmt.Errorf("no catalog configuration owns this manifest")
		}
		owner = repositoryParent(owner)
	}
}

func readJavaScriptCatalogs(content []byte, manager string) (map[string]map[string]string, error) {
	var document yaml.Node
	if err := yaml.Unmarshal(content, &document); err != nil {
		return nil, err
	}
	if len(document.Content) != 1 {
		return nil, fmt.Errorf("expected a configuration mapping")
	}
	root, err := javascriptCatalogMapping(document.Content[0])
	if err != nil {
		return nil, err
	}
	catalogs := make(map[string]map[string]string)
	if node, ok := root["catalog"]; ok {
		name := ""
		if manager == "pnpm" {
			name = "default"
		}
		catalogs[name], err = readJavaScriptCatalogEntries(node)
		if err != nil {
			return nil, fmt.Errorf("catalog: %w", err)
		}
	}
	if node, ok := root["catalogs"]; ok {
		named, err := javascriptCatalogMapping(node)
		if err != nil {
			return nil, fmt.Errorf("catalogs: %w", err)
		}
		for _, name := range sortedStringKeys(named) {
			if name == "" {
				return nil, fmt.Errorf("catalog name must not be empty")
			}
			if _, exists := catalogs[name]; exists {
				return nil, fmt.Errorf("catalog %q is defined more than once", name)
			}
			catalogs[name], err = readJavaScriptCatalogEntries(named[name])
			if err != nil {
				return nil, fmt.Errorf("catalogs.%s: %w", name, err)
			}
		}
	}
	return catalogs, nil
}

func readJavaScriptCatalogEntries(node *yaml.Node) (map[string]string, error) {
	entries, err := javascriptCatalogMapping(node)
	if err != nil {
		return nil, err
	}
	result := make(map[string]string, len(entries))
	for _, name := range sortedStringKeys(entries) {
		value := javascriptCatalogValue(entries[name])
		if name == "" || value == nil || value.Kind != yaml.ScalarNode || value.Tag != "!!str" || strings.TrimSpace(value.Value) == "" {
			return nil, fmt.Errorf("%q: expected a non-empty string dependency specifier", name)
		}
		result[name] = value.Value
	}
	return result, nil
}

func javascriptCatalogMapping(node *yaml.Node) (map[string]*yaml.Node, error) {
	node = javascriptCatalogValue(node)
	if node == nil || node.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("expected a mapping")
	}
	result := make(map[string]*yaml.Node, len(node.Content)/2)
	for index := 0; index < len(node.Content); index += 2 {
		key := node.Content[index]
		if key.Kind != yaml.ScalarNode || key.Tag != "!!str" {
			return nil, fmt.Errorf("expected a string mapping key")
		}
		if _, exists := result[key.Value]; exists {
			return nil, fmt.Errorf("duplicate mapping key %q", key.Value)
		}
		result[key.Value] = node.Content[index+1]
	}
	return result, nil
}

func javascriptCatalogValue(node *yaml.Node) *yaml.Node {
	seen := make(map[*yaml.Node]bool)
	for node != nil && node.Kind == yaml.AliasNode {
		if seen[node] {
			return nil
		}
		seen[node] = true
		node = node.Alias
	}
	return node
}
