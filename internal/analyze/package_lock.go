package analyze

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"golang.org/x/mod/semver"
)

type packageLockParser struct{}

type packageLockFile struct {
	LockfileVersion json.RawMessage               `json:"lockfileVersion"`
	Dependencies    map[string]json.RawMessage    `json:"dependencies"`
	Packages        map[string]packageLockPackage `json:"packages"`
}

type packageLockPackage struct {
	Name                 string                     `json:"name"`
	Dependencies         map[string]json.RawMessage `json:"dependencies"`
	DevDependencies      map[string]json.RawMessage `json:"devDependencies"`
	OptionalDependencies map[string]json.RawMessage `json:"optionalDependencies"`
	Version              string                     `json:"version"`
	Resolved             string                     `json:"resolved"`
	Link                 bool                       `json:"link"`
}

type packageLockLink struct {
	dependency int
	target     string
}

type packageLockDependency struct {
	Name         string
	DeclaredName string
	Version      string
	RawVersion   string
	SourceGroup  string
	LocalTarget  string
}

func newPackageLockParser(raw packageLockMatcherConfig) (sourceAnalyzer, error) {
	return packageLockParser{}, nil
}

func (p packageLockParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	var file packageLockFile
	if err := json.Unmarshal(content, &file); err != nil {
		return sourceAnalyzerResult{}, fmt.Errorf("parse json file %q: %w", path, err)
	}

	if len(file.LockfileVersion) == 0 && filepath.Base(path) == "npm-shrinkwrap.json" {
		return matchPackageLockV1Dependencies(file.Dependencies), nil
	}
	var version *int
	if len(file.LockfileVersion) != 0 {
		if err := json.Unmarshal(file.LockfileVersion, &version); err != nil {
			return sourceAnalyzerResult{}, fmt.Errorf("parse json file %q: %w", path, err)
		}
	}
	if version == nil {
		return sourceAnalyzerResult{}, nil
	}
	switch *version {
	case 1:
		return matchPackageLockV1Dependencies(file.Dependencies), nil
	case 2, 3:
		return matchPackageLockV2V3(file), nil
	case 4, 5:
		// Meteor uses these versions for nested shrinkwrap dependency trees.
		if file.Dependencies != nil && file.Packages == nil &&
			filepath.Base(path) == "npm-shrinkwrap.json" &&
			slices.Contains(strings.Split(filepath.ToSlash(filepath.Dir(path)), "/"), ".npm") {
			return matchPackageLockV1Dependencies(file.Dependencies), nil
		}
	}
	var result sourceAnalyzerResult
	if len(file.Packages) > 0 {
		result = matchPackageLockV2V3(file)
	} else {
		result = matchPackageLockV1Dependencies(file.Dependencies)
	}
	return withUnsupportedLockfileVersions(result, "npm", fmt.Sprint(*version)), nil
}

func matchPackageLockV1Dependencies(dependencies map[string]json.RawMessage) sourceAnalyzerResult {
	seen := make(map[string]struct{})
	var resolved []packageLockDependency
	var incomplete []string
	var visit func(name string, value any, parents []string)
	visit = func(name string, value any, parents []string) {
		names := append(parents, name)
		warn := func(message string) {
			location := strings.Join(names, " > ")
			incomplete = append(incomplete, fmt.Sprintf("dependency %q: %s", location, message))
		}
		dep, ok := value.(map[string]any)
		if !ok {
			warn("expected a dependency object")
			return
		}

		rawVersion, hasVersion := dep["version"]
		version, isString := rawVersion.(string)
		switch {
		case strings.TrimSpace(name) == "":
			warn("dependency name must not be empty")
		case hasVersion && !isString:
			warn("expected a string version")
		default:
			key := name
			if version != "" {
				key += "@" + version
			}
			if _, ok := seen[key]; !ok {
				seen[key] = struct{}{}
				resolved = append(resolved, packageLockV1Reference(name, version))
			}
		}

		rawChildren, exists := dep["dependencies"]
		if !exists {
			return
		}
		children, ok := rawChildren.(map[string]any)
		if !ok {
			warn("expected dependencies to be an object")
			return
		}
		for _, child := range sortedAnyMapKeys(children) {
			visit(child, children[child], names)
		}
	}
	for _, name := range sortedRawMessageKeys(dependencies) {
		var parsed any
		decoder := json.NewDecoder(bytes.NewReader(dependencies[name]))
		decoder.UseNumber()
		if err := decoder.Decode(&parsed); err != nil {
			incomplete = append(incomplete, fmt.Sprintf("dependency %q: expected a dependency object", name))
			continue
		}
		visit(name, parsed, nil)
	}
	return packageLockResultFromDependencies(resolved, incomplete)
}

func packageLockV1Reference(name, version string) packageLockDependency {
	dep := packageLockDependency{Name: name, Version: version}
	spec, ok := strings.CutPrefix(version, "npm:")
	if !ok {
		return dep
	}
	target, selected := parseNPMAlias(spec)
	// Go's semver validator also accepts bare major and major.minor versions.
	if !npmOverrideName.MatchString(target) || !packageLockExactVersion(selected) {
		return dep
	}
	dep.Name = target
	dep.Version = selected
	dep.RawVersion = version
	if target != name {
		dep.DeclaredName = name
	}
	return dep
}

func packageLockExactVersion(version string) bool {
	return strings.Count(version, ".") >= 2 && semver.IsValid("v"+strings.TrimPrefix(version, "v"))
}

func buildPackageLockRootSourceGroupByName(packages map[string]packageLockPackage) map[string]string {
	root, ok := packages[""]
	if !ok {
		return nil
	}
	sourceGroup := make(map[string]string)
	assign := func(names []string, sec string) {
		for _, name := range names {
			if name == "" {
				continue
			}
			if _, ok := sourceGroup[name]; !ok {
				sourceGroup[name] = sec
			}
		}
	}
	assign(mapKeys(root.Dependencies), "dependencies")
	assign(mapKeys(root.DevDependencies), "devDependencies")
	assign(mapKeys(root.OptionalDependencies), "optionalDependencies")
	return sourceGroup
}

func packageNameFromNodeModulesPath(path string) string {
	idx := strings.LastIndex(path, "node_modules/")
	if idx == -1 {
		return ""
	}
	rest := path[idx+len("node_modules/"):]
	if strings.HasPrefix(rest, "@") {
		parts := strings.SplitN(rest, "/", 3)
		if len(parts) >= 2 {
			return parts[0] + "/" + parts[1]
		}
	}
	return strings.SplitN(rest, "/", 2)[0]
}

func matchPackageLockV2V3FromRootOnly(file packageLockFile, root packageLockPackage) sourceAnalyzerResult {
	seen := make(map[string]struct{})
	var resolved []packageLockDependency
	appendWithDedupe := func(names []string, sec string) {
		for _, name := range names {
			if name == "" {
				continue
			}
			if _, ok := seen[name]; ok {
				continue
			}
			seen[name] = struct{}{}
			dep := packageLockDependency{Name: name, SourceGroup: sec}
			if p, ok := file.Packages[packagePathForPackageName(name)]; ok {
				dep.Version = p.Version
			}
			resolved = append(resolved, dep)
		}
	}
	appendWithDedupe(mapKeys(root.Dependencies), "dependencies")
	appendWithDedupe(mapKeys(root.DevDependencies), "devDependencies")
	appendWithDedupe(mapKeys(root.OptionalDependencies), "optionalDependencies")
	return packageLockResultFromDependencies(resolved, nil)
}

func packagePathForPackageName(name string) string {
	// lockfile "packages" key for a top-level install (v2+). Scoped names include one slash in the name.
	if strings.HasPrefix(name, "@") {
		if idx := strings.Index(name, "/"); idx != -1 {
			return "node_modules/" + name
		}
	}
	return "node_modules/" + name
}

func matchPackageLockV2V3(file packageLockFile) sourceAnalyzerResult {
	if len(file.Packages) == 0 {
		return sourceAnalyzerResult{
			Recognized: true,
			Analysis:   SourceAnalysis{Presence: PresenceAbsent, Extraction: ExtractionComplete},
		}
	}
	sourceGroupByName := buildPackageLockRootSourceGroupByName(file.Packages)
	paths := make([]string, 0, len(file.Packages))
	for p := range file.Packages {
		if p == "" {
			continue
		}
		paths = append(paths, p)
	}
	// `packages` with only the root `""` entry (no `node_modules/*` yet) is valid; use root's dep maps.
	if len(paths) == 0 {
		root, ok := file.Packages[""]
		if !ok {
			return sourceAnalyzerResult{
				Recognized: true,
				Analysis:   SourceAnalysis{Presence: PresenceAbsent, Extraction: ExtractionComplete},
			}
		}
		return matchPackageLockV2V3FromRootOnly(file, root)
	}
	slices.Sort(paths)
	linkedTargets := make(map[string]bool)
	for packagePath, pkg := range file.Packages {
		if pkg.Link && pkg.Resolved != "" && packageNameFromNodeModulesPath(packagePath) != "" {
			linkedTargets[pkg.Resolved] = true
		}
	}
	var resolved []packageLockDependency
	for _, path := range paths {
		name := packageNameFromNodeModulesPath(path)
		pkg := file.Packages[path]
		if name == "" {
			if pkg.Name != "" && !linkedTargets[path] {
				resolved = append(resolved, packageLockDependency{Name: pkg.Name, Version: pkg.Version})
			}
			continue
		}
		var localTarget string
		if pkg.Link && pkg.Resolved != "" {
			if target, ok := file.Packages[pkg.Resolved]; ok {
				if pkg.Name == "" && target.Name == "" && !target.Link && packageLockExactVersion(target.Version) &&
					isPackageLockInstallPath(path, name) && isPackageLockLocalTarget(pkg.Resolved) {
					localTarget = pkg.Resolved
				}
				pkg = target
			}
		}
		dep := packageLockDependency{
			Name:        name,
			Version:     pkg.Version,
			LocalTarget: localTarget,
		}
		if pkg.Name != "" && pkg.Name != name {
			dep.Name = pkg.Name
			dep.DeclaredName = name
		}
		if s, ok := sourceGroupByName[name]; ok {
			dep.SourceGroup = s
		}
		resolved = append(resolved, dep)
	}
	return packageLockResultFromDependencies(resolved, nil)
}

func isPackageLockInstallPath(installPath, name string) bool {
	if !npmOverrideName.MatchString(name) || !fs.ValidPath(installPath) ||
		strings.ContainsAny(installPath, "\\:") || strings.ContainsFunc(installPath, unicode.IsControl) {
		return false
	}
	installed := "node_modules/" + name
	return installPath == installed || strings.HasSuffix(installPath, "/"+installed)
}

func isPackageLockLocalTarget(target string) bool {
	return target != "." && !path.IsAbs(target) && path.Clean(target) == target &&
		!strings.ContainsAny(target, "\\:") && !strings.ContainsFunc(target, unicode.IsControl) &&
		packageNameFromNodeModulesPath(target) == ""
}

func resolvePackageLockLinks(source *DependencySourceResult, manifests map[string]javascriptManifest) {
	for _, link := range source.packageLockLinks {
		manifestPath := path.Join(path.Dir(source.Path), link.target, "package.json")
		manifest := manifests[repositoryParent(manifestPath)]
		dependency := &source.Dependencies[link.dependency]
		if manifest.localName == "" || manifest.localName == dependency.Name || manifest.localVersion != dependency.Version {
			continue
		}
		dependency.Attributes = map[string]string{"declared_name": dependency.Name}
		dependency.Name = manifest.localName
	}
	source.packageLockLinks = nil
}

func packageLockResultFromDependencies(resolved []packageLockDependency, incomplete []string) sourceAnalyzerResult {
	if len(resolved) == 0 {
		return semanticAnalyzerResult(nil, incomplete)
	}

	deps := make([]DependencyReference, 0, len(resolved))
	var links []packageLockLink
	for _, r := range resolved {
		if r.Name == "" {
			continue
		}
		dep := DependencyReference{
			Raw:         r.Name,
			Name:        r.Name,
			Version:     r.Version,
			SourceGroup: r.SourceGroup,
		}
		if r.DeclaredName != "" {
			dep.Raw = r.DeclaredName
			dep.Attributes = map[string]string{"declared_name": r.DeclaredName}
		}
		if r.Version != "" {
			rawVersion := r.Version
			if r.RawVersion != "" {
				rawVersion = r.RawVersion
			}
			dep.Raw += "@" + rawVersion
		}
		if r.LocalTarget != "" {
			links = append(links, packageLockLink{dependency: len(deps), target: r.LocalTarget})
		}
		deps = append(deps, dep)
	}
	result := semanticAnalyzerResult(deps, incomplete)
	result.packageLockLinks = links
	return result
}

func mapKeys(values map[string]json.RawMessage) []string {
	if len(values) == 0 {
		return nil
	}

	names := make([]string, 0, len(values))
	for name := range values {
		if name == "" {
			continue
		}
		names = append(names, name)
	}
	if len(names) == 0 {
		return nil
	}
	slices.Sort(names)
	return slices.Compact(names)
}
