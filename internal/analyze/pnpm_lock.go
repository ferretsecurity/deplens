package analyze

import (
	"bytes"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"
	"golang.org/x/mod/semver"
)

type pnpmLockParser struct{}

var pnpmLockRegistryHost = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.-]*(?::[0-9]+)?$`)

type pnpmLockFile struct {
	LockfileVersion      string                        `yaml:"lockfileVersion"`
	Importers            map[string]pnpmLockImporter   `yaml:"importers"`
	Dependencies         map[string]pnpmLockDependency `yaml:"dependencies"`
	DevDependencies      map[string]pnpmLockDependency `yaml:"devDependencies"`
	OptionalDependencies map[string]pnpmLockDependency `yaml:"optionalDependencies"`
	// `packages` lists every resolved version in the store (transitive, etc.).
	Packages pnpmLockPackages `yaml:"packages"`
}

// pnpmLockPackages avoids yaml.v3's all-pairs duplicate-key check on large
// package stores. Keep the upstream decoder for small or unusual mappings so
// merge semantics, complex keys, and duplicate diagnostics stay unchanged.
type pnpmLockPackages map[string]yaml.Node

func (p *pnpmLockPackages) UnmarshalYAML(node *yaml.Node) error {
	fallback := func() error {
		return node.Decode((*map[string]yaml.Node)(p))
	}
	if node.Kind != yaml.MappingNode || len(node.Content) < 128 {
		return fallback()
	}
	seen := make(map[string]struct{}, len(node.Content)/2)
	for i := 0; i < len(node.Content); i += 2 {
		key := node.Content[i]
		// A string scalar has the same decoded map key as its node value. Other
		// tags, aliases, and merge keys need the upstream conversion rules.
		if key.Kind != yaml.ScalarNode || key.ShortTag() != "!!str" {
			return fallback()
		}
		if _, duplicate := seen[key.Value]; duplicate {
			return fallback()
		}
		seen[key.Value] = struct{}{}
	}
	if *p == nil {
		*p = make(pnpmLockPackages, len(seen))
	}
	for i := 0; i < len(node.Content); i += 2 {
		(*p)[node.Content[i].Value] = *node.Content[i+1]
	}
	return nil
}

type pnpmLockImporter struct {
	Dependencies         map[string]pnpmLockDependency `yaml:"dependencies"`
	DevDependencies      map[string]pnpmLockDependency `yaml:"devDependencies"`
	OptionalDependencies map[string]pnpmLockDependency `yaml:"optionalDependencies"`
}

type pnpmLockDependency struct {
	Version   string `yaml:"version"`
	Specifier string `yaml:"specifier"`
}

type pnpmLockPackageID struct {
	name    string
	version string
}

type pnpmLockSeenPackages struct {
	// A positive value is the one-based index of a store reference with a
	// registry host. Zero marks a coordinate with no store host to reconcile.
	coordinates map[pnpmLockPackageID]int
	storeKeys   map[string]struct{}
}

func (d *pnpmLockDependency) UnmarshalYAML(value *yaml.Node) error {
	if value.Kind == yaml.ScalarNode {
		d.Version = value.Value
		return nil
	}

	type dependency pnpmLockDependency
	var parsed dependency
	if err := value.Decode(&parsed); err != nil {
		return err
	}
	*d = pnpmLockDependency(parsed)
	return nil
}

func newPNPMLockParser(raw pnpmLockMatcherConfig) (sourceAnalyzer, error) {
	return pnpmLockParser{}, nil
}

func (p pnpmLockParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	decoder := yaml.NewDecoder(bytes.NewReader(content))
	dependencies := make([]DependencyReference, 0)
	seen := pnpmLockSeenPackages{coordinates: make(map[pnpmLockPackageID]int)}
	recognized := false
	for {
		var file pnpmLockFile
		if err := decoder.Decode(&file); err == io.EOF {
			break
		} else if err != nil {
			return sourceAnalyzerResult{}, fmt.Errorf("parse yaml file %q: %w", path, err)
		}
		if file.LockfileVersion == "" {
			continue
		}
		recognized = true
		seen.storeKeys = make(map[string]struct{})

		if importer, ok := file.Importers["."]; ok {
			dependencies = file.appendDependencies(dependencies, seen, "dependencies", importer.Dependencies)
			dependencies = file.appendDependencies(dependencies, seen, "devDependencies", importer.DevDependencies)
			dependencies = file.appendDependencies(dependencies, seen, "optionalDependencies", importer.OptionalDependencies)
		} else {
			dependencies = file.appendDependencies(dependencies, seen, "dependencies", file.Dependencies)
			dependencies = file.appendDependencies(dependencies, seen, "devDependencies", file.DevDependencies)
			dependencies = file.appendDependencies(dependencies, seen, "optionalDependencies", file.OptionalDependencies)
		}

		dependencies = file.appendTransitiveFromPackages(dependencies, seen)
	}

	if !recognized {
		return sourceAnalyzerResult{}, nil
	}

	if len(dependencies) == 0 {
		return sourceAnalyzerResult{
			Recognized: true,
			Analysis:   SourceAnalysis{Presence: PresenceAbsent, Extraction: ExtractionComplete},
		}, nil
	}

	return sourceAnalyzerResult{
		Dependencies: dependencies,
		Recognized:   true,
		Analysis:     SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete},
	}, nil
}

func (file pnpmLockFile) appendTransitiveFromPackages(dependencies []DependencyReference, seen pnpmLockSeenPackages) []DependencyReference {
	if len(file.Packages) == 0 {
		return dependencies
	}
	keys := make([]string, 0, len(file.Packages))
	for k := range file.Packages {
		if k != "" {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	for _, key := range keys {
		if _, imported := seen.storeKeys[key]; imported {
			continue
		}
		id, _, registry := file.registryPackageID(key)
		if id.name == "" {
			if resolution := file.nonRegistryPackage(key); resolution.id.name != "" {
				dep := DependencyReference{Raw: key, Attributes: make(map[string]string)}
				resolution.apply(&dep, dep.Attributes)
				dependencies = append(dependencies, dep)
				continue
			}
			packageKey, _, _ := strings.Cut(key, "(")
			id.name, id.version = pnpmLockPackageKeyNameVersion(packageKey, file.LockfileVersion)
			id.version, _ = pnpmLockVersionAndPeerContext(id.version)
		}
		name, version := id.name, id.version
		if name == "" {
			continue
		}
		if index, ok := seen.coordinates[id]; ok {
			if index > 0 {
				dep := &dependencies[index-1]
				// The deduplicated reference cannot name a host unless all its store keys agree.
				if dep.Attributes["registry"] != registry {
					dep.OriginKind = ""
					dep.Attributes = nil
					seen.coordinates[id] = 0
				}
			}
			continue
		}
		raw := name
		if version != "" {
			raw = name + "@" + version
		}
		dep := DependencyReference{Raw: raw, Name: name, Version: version}
		storeIndex := 0
		if registry != "" {
			dep.OriginKind = OriginRegistry
			dep.Attributes = map[string]string{"registry": registry}
			storeIndex = len(dependencies) + 1
		}
		seen.coordinates[id] = storeIndex
		dependencies = append(dependencies, dep)
	}
	return dependencies
}

// Older lockfiles can prefix a package key with the registry host. The store
// records the package name and version separately for these keys.
func (file pnpmLockFile) registryPackageID(key string) (id pnpmLockPackageID, peerContext, registry string) {
	major, _, _ := strings.Cut(file.LockfileVersion, ".")
	var separator string
	switch major {
	case "5":
		separator = "/"
	case "6":
		separator = "@"
	default:
		return pnpmLockPackageID{}, "", ""
	}

	host, locator, ok := strings.Cut(key, "/")
	if !ok || host == "" || strings.HasPrefix(host, "file:") || strings.HasPrefix(host, "link:") ||
		!pnpmLockRegistryHost.MatchString(host) {
		return pnpmLockPackageID{}, "", ""
	}
	record := file.Packages[key]
	if record.Kind != yaml.MappingNode {
		return pnpmLockPackageID{}, "", ""
	}
	var metadata struct {
		Name    string `yaml:"name"`
		Version string `yaml:"version"`
	}
	if err := record.Decode(&metadata); err != nil {
		return pnpmLockPackageID{}, "", ""
	}
	if !npmOverrideName.MatchString(metadata.Name) || strings.Count(metadata.Version, ".") < 2 ||
		!semver.IsValid("v"+strings.TrimPrefix(metadata.Version, "v")) {
		return pnpmLockPackageID{}, "", ""
	}
	peerContext, ok = strings.CutPrefix(locator, metadata.Name+separator+metadata.Version)
	if !ok || (peerContext != "" && peerContext[0] != '(' && peerContext[0] != '_') {
		return pnpmLockPackageID{}, "", ""
	}
	return pnpmLockPackageID{name: metadata.Name, version: metadata.Version}, peerContext, host
}

func pnpmLockVersionAndPeerContext(version string) (string, string) {
	if i := strings.IndexAny(version, "(_"); i != -1 {
		return version[:i], version[i:]
	}
	return version, ""
}

// pnpmLockPackageKeyNameVersion parses a `packages` / lockfile key into name and resolved version.
// v5: "/react/1.0.0". v6: "/react@1.0.0". v9+: "react@1.0.0".
func pnpmLockPackageKeyNameVersion(key, lockfileVersion string) (name, version string) {
	if key == "" {
		return "", ""
	}
	major, _, _ := strings.Cut(lockfileVersion, ".")
	switch major {
	case "5":
		return pnpmLockPackageKeyNameVersionV5Path(key)
	case "6":
		key = strings.TrimPrefix(key, "/")
	}
	return pnpmLockPackageKeyNameVersionV9(key)
}

func pnpmLockPackageKeyNameVersionV5Path(key string) (name, version string) {
	k := strings.TrimPrefix(key, "/")
	if k == "" {
		return "", ""
	}
	last := strings.LastIndex(k, "/")
	if last == -1 {
		return k, ""
	}
	return k[:last], k[last+1:]
}

func pnpmLockPackageKeyNameVersionV9(key string) (name, version string) {
	if strings.HasPrefix(key, "@") {
		rest := key[1:]
		i := strings.LastIndex(rest, "@")
		if i == -1 {
			return key, ""
		}
		if i == 0 { // "@@" weird
			return key, ""
		}
		return "@" + rest[:i], rest[i+1:]
	}
	i := strings.LastIndex(key, "@")
	if i <= 0 {
		return key, ""
	}
	return key[:i], key[i+1:]
}

func pnpmLockLocatorNameVersion(key string) (name, version string) {
	key = strings.TrimPrefix(key, "/")
	start := 0
	if strings.HasPrefix(key, "@") {
		start = strings.Index(key, "/") + 1
		if start == 0 {
			return key, ""
		}
	}
	i := strings.IndexAny(key[start:], "@/")
	if i == -1 {
		return key, ""
	}
	i += start
	return key[:i], key[i+1:]
}

func (file pnpmLockFile) appendDependencies(dependencies []DependencyReference, seen pnpmLockSeenPackages, sourceGroup string, values map[string]pnpmLockDependency) []DependencyReference {
	for _, name := range sortedPNPMLockDependencyNames(values) {
		dep, storeKey := file.importerDependency(name, values[name], sourceGroup)
		if storeKey != "" {
			seen.storeKeys[storeKey] = struct{}{}
		} else {
			id := pnpmLockPackageID{name: dep.Name, version: dep.Version}
			if _, seenBefore := seen.coordinates[id]; !seenBefore {
				seen.coordinates[id] = 0
			}
		}
		dependencies = append(dependencies, dep)
	}
	return dependencies
}

func (file pnpmLockFile) importerDependency(name string, value pnpmLockDependency, sourceGroup string) (DependencyReference, string) {
	dep := DependencyReference{
		Raw:         formatPNPMLockDependencyName(name, value),
		Name:        name,
		Version:     value.Version,
		SourceGroup: sourceGroup,
	}
	if value.Version == "" {
		dep.VersionConstraint = value.Specifier
		return dep, ""
	}
	attributes := make(map[string]string)
	if value.Specifier != "" {
		attributes["specifier"] = value.Specifier
	}
	registryID, peerContext, registry := file.registryPackageID(value.Version)
	resolution, resolutionContext := file.importerStoreResolution(name, value.Version)
	var storeKey string
	switch {
	case registryID.name != "":
		dep.Name = registryID.name
		dep.Version = registryID.version
		dep.OriginKind = OriginRegistry
		attributes["registry"] = registry
	case resolution.id.name != "":
		resolution.apply(&dep, attributes)
		peerContext = resolutionContext
		storeKey = resolution.key
		if dep.OriginKind == OriginPath && strings.HasPrefix(value.Specifier, "workspace:") {
			dep.OriginKind = OriginWorkspace
		}
	case strings.HasPrefix(value.Version, "link:"), strings.HasPrefix(value.Version, "file:"):
		protocol, path, _ := strings.Cut(value.Version, ":")
		dep.Version = ""
		dep.OriginKind = OriginPath
		if protocol == "link" && strings.HasPrefix(value.Specifier, "workspace:") {
			dep.OriginKind = OriginWorkspace
		}
		attributes["protocol"] = protocol
		attributes["path"] = path
	case !strings.Contains(value.Version, ":"):
		var version string
		version, peerContext = pnpmLockVersionAndPeerContext(value.Version)
		// A native version can contain peer names with @. Parse aliases only
		// after ruling out that version prefix, so underscores in names survive.
		if !semver.IsValid("v" + strings.TrimPrefix(version, "v")) {
			targetName, targetVersion := pnpmLockLocatorNameVersion(value.Version)
			version, peerContext = pnpmLockVersionAndPeerContext(targetVersion)
			if !semver.IsValid("v" + strings.TrimPrefix(version, "v")) {
				peerContext = ""
				break
			}
			dep.Name = targetName
		}
		dep.Version = version
		if dep.Name == name && strings.HasPrefix(value.Specifier, "npm:") {
			if targetName, _ := parseNPMAlias(strings.TrimPrefix(value.Specifier, "npm:")); targetName != "" {
				dep.Name = targetName
			}
		}
	}
	if dep.Name != name {
		attributes["declared_name"] = name
	}
	if peerContext != "" {
		attributes["peer_context"] = peerContext
	}
	if len(attributes) > 0 {
		dep.Attributes = attributes
	}
	return dep, storeKey
}

func formatPNPMLockDependencyName(name string, dependency pnpmLockDependency) string {
	if dependency.Version != "" {
		return name + "@" + dependency.Version
	}
	if dependency.Specifier != "" {
		return name + "@" + dependency.Specifier
	}
	return name
}

func sortedPNPMLockDependencyNames(dependencies map[string]pnpmLockDependency) []string {
	if len(dependencies) == 0 {
		return nil
	}

	names := make([]string, 0, len(dependencies))
	for name := range dependencies {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}
