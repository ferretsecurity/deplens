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
	LockfileVersion  string                      `yaml:"lockfileVersion"`
	Importers        map[string]pnpmLockImporter `yaml:"importers"`
	pnpmLockImporter `yaml:",inline"`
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
	Version    string `yaml:"version"`
	Specifier  string `yaml:"specifier"`
	attributes map[string]string
	originKind OriginKind
	name       string
}

type pnpmLockPackageID struct {
	name    string
	version string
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
	var dependencies []DependencyReference
	// A positive value points to a store dependency (index + 1) whose host must agree across keys.
	seen := make(map[pnpmLockPackageID]int)
	var unsupportedVersions []string
	recognized := false
	for {
		var document yaml.Node
		if err := decoder.Decode(&document); err == io.EOF {
			break
		} else if err != nil {
			return sourceAnalyzerResult{}, fmt.Errorf("parse yaml file %q: %w", path, err)
		}
		var file pnpmLockFile
		if err := document.Decode(&file); err != nil {
			return sourceAnalyzerResult{}, fmt.Errorf("parse yaml file %q: %w", path, err)
		}
		if file.LockfileVersion == "" {
			continue
		}
		recognized = true
		major, _, _ := strings.Cut(file.LockfileVersion, ".")
		if major != "5" && major != "6" && major != "9" && major != "13" && !slices.Contains(unsupportedVersions, file.LockfileVersion) {
			unsupportedVersions = append(unsupportedVersions, file.LockfileVersion)
		}

		importer, hasRoot := file.Importers["."]
		if major == "13" {
			var v13 pnpmLockV13
			if err := document.Decode(&v13); err != nil {
				return sourceAnalyzerResult{}, fmt.Errorf("parse yaml file %q: %w", path, err)
			}
			importer = v13.rootImporter(file.Packages)
		} else if !hasRoot {
			importer = file.pnpmLockImporter
		}
		dependencies = file.appendDependencies(dependencies, seen, "dependencies", importer.Dependencies)
		dependencies = file.appendDependencies(dependencies, seen, "devDependencies", importer.DevDependencies)
		dependencies = file.appendDependencies(dependencies, seen, "optionalDependencies", importer.OptionalDependencies)
		dependencies = file.appendTransitiveFromPackages(dependencies, seen)
	}

	if !recognized {
		return sourceAnalyzerResult{}, nil
	}

	return withUnsupportedLockfileVersions(semanticAnalyzerResult(dependencies, nil), "pnpm", unsupportedVersions...), nil
}

func (file pnpmLockFile) appendTransitiveFromPackages(dependencies []DependencyReference, seen map[pnpmLockPackageID]int) []DependencyReference {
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
	major, _, _ := strings.Cut(file.LockfileVersion, ".")
	for _, key := range keys {
		id, _, registry := file.registryPackageID(key)
		if major == "13" {
			id.name, id.version = pnpmLockLocatorNameVersion(key)
		} else if id.name == "" {
			packageKey, _, _ := strings.Cut(key, "(")
			id.name, id.version = pnpmLockPackageKeyNameVersion(packageKey, file.LockfileVersion)
			id.version, _ = pnpmLockVersionAndPeerContext(id.version)
		}
		name, version := id.name, id.version
		if name == "" {
			continue
		}
		if index, ok := seen[id]; ok {
			if index > 0 {
				dep := &dependencies[index-1]
				// The deduplicated reference cannot name a host unless all its store keys agree.
				if dep.Attributes["registry"] != registry {
					dep.OriginKind = ""
					dep.Attributes = nil
				}
			}
			continue
		}
		raw := name
		if version != "" {
			raw = name + "@" + version
		}
		dep := DependencyReference{Raw: raw, Name: name, Version: version}
		if major == "13" && (strings.HasPrefix(version, "file:") || strings.HasPrefix(version, "link:")) {
			dep = file.importerDependency(name, pnpmLockDependency{Version: version}, "")
		}
		if registry != "" {
			dep.OriginKind = OriginRegistry
			dep.Attributes = map[string]string{"registry": registry}
		}
		seen[id] = len(dependencies) + 1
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

func (file pnpmLockFile) appendDependencies(dependencies []DependencyReference, seen map[pnpmLockPackageID]int, sourceGroup string, values map[string]pnpmLockDependency) []DependencyReference {
	major, _, _ := strings.Cut(file.LockfileVersion, ".")
	for _, name := range sortedPNPMLockDependencyNames(values) {
		dep := file.importerDependency(name, values[name], sourceGroup)
		id := pnpmLockPackageID{name: dep.Name, version: dep.Version}
		if major == "13" && dep.Attributes["protocol"] != "" {
			id.version = dep.Attributes["protocol"] + ":" + dep.Attributes["path"]
		}
		index := seen[id]
		seen[id] = 0
		if index > 0 {
			dependencies[index-1] = dep
		} else {
			dependencies = append(dependencies, dep)
		}
	}
	return dependencies
}

func (file pnpmLockFile) importerDependency(name string, value pnpmLockDependency, sourceGroup string) DependencyReference {
	dep := DependencyReference{
		Raw:         formatPNPMLockDependencyName(name, value),
		Name:        name,
		Version:     value.Version,
		SourceGroup: sourceGroup,
		Attributes:  value.attributes,
		OriginKind:  value.originKind,
	}
	if value.name != "" {
		dep.Name = value.name
	}
	if value.Version == "" {
		dep.VersionConstraint = value.Specifier
		return dep
	}
	attributes := value.attributes
	if attributes == nil {
		attributes = make(map[string]string)
	}
	if value.Specifier != "" {
		attributes["specifier"] = value.Specifier
	}
	major, _, _ := strings.Cut(file.LockfileVersion, ".")
	if major == "13" {
		if target, version := pnpmLockLocatorNameVersion(value.Version); strings.HasPrefix(version, "file:") || strings.HasPrefix(version, "link:") {
			dep.Name, value.Version = target, version
		}
	}
	registryID, peerContext, registry := file.registryPackageID(value.Version)
	switch {
	case registryID.name != "":
		dep.Name = registryID.name
		dep.Version = registryID.version
		dep.OriginKind = OriginRegistry
		attributes["registry"] = registry
	case strings.HasPrefix(value.Version, "link:"), strings.HasPrefix(value.Version, "file:"):
		protocol, path, _ := strings.Cut(value.Version, ":")
		dep.Version = ""
		if dep.OriginKind == OriginWorkspace || (protocol == "link" && strings.HasPrefix(value.Specifier, "workspace:")) {
			dep.OriginKind = OriginWorkspace
		} else {
			dep.OriginKind = OriginPath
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
	return dep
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
