package analyze

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"net/url"
	"regexp"
	"strings"

	"golang.org/x/mod/semver"
)

// Firefox extensions use versions such as 38.0a1 outside npm range syntax.
var firefoxEngineVersion = regexp.MustCompile(`^([<>]=?|=)?[0-9]+(\.[0-9]+){0,3}([ab][0-9]+)?$`)

func packageJSONConstraints(root map[string]json.RawMessage) ([]DependencyReference, []string) {
	var refs []DependencyReference
	var messages []string
	var engines map[string]json.RawMessage
	if json.Unmarshal(root["engines"], &engines) == nil {
		for _, name := range sortedStringKeys(engines) {
			scope := ScopeRuntime
			switch name {
			case "node", "deno", "bun", "firefox", "vscode", "electron", "atom", "brackets",
				"nylas", "mailspring", "twenty", "dsh", "podman-desktop", "uni-app", "uni-app-x",
				"azdata", "bb", "bbPluginSdk", "iojs", "jan", "kaneo", "magpie",
				"oni", "openclaw", "sketch", "teleport", "zed", "hydrooj", "kitten", "sigmaFileManager":
			case "pnpm", "npm", "yarn", "parcel", "HBuilderX", "git", "install-node":
				scope = ScopeBuild
			default:
				continue
			}
			var spec string
			valid := npmOverrideRegistrySpec
			if name == "firefox" {
				valid = firefoxEngineVersion.MatchString
			}
			if json.Unmarshal(engines[name], &spec) != nil || strings.TrimSpace(spec) == "" || !valid(spec) {
				messages = append(messages, fmt.Sprintf("engines.%s: expected a version constraint", name))
				continue
			}
			// A manager redirect discourages installation with this engine.
			switch spec {
			case "please-use-npm", "please-use-pnpm", "please-use-yarn", "please-use-bun":
				continue
			}
			refs = append(refs, DependencyReference{PackageType: "generic", Raw: name + "@" + spec, Name: name, VersionConstraint: spec, SourceGroup: "engines", Scope: scope, Relationship: RelationshipInconclusive})
		}
	}
	var pnpm struct {
		Overrides json.RawMessage `json:"overrides"`
	}
	_ = json.Unmarshal(root["pnpm"], &pnpm)
	for _, field := range []struct {
		name string
		raw  json.RawMessage
	}{{"resolutions", root["resolutions"]}, {"pnpm.overrides", pnpm.Overrides}} {
		if len(field.raw) == 0 || isJSONNull(field.raw) {
			continue
		}
		var entries map[string]any
		if json.Unmarshal(field.raw, &entries) != nil {
			messages = append(messages, field.name+": expected a mapping")
			continue
		}
		deps, diagnostics := javascriptReplacements(field.name, entries)
		refs = append(refs, deps...)
		messages = append(messages, diagnostics...)
	}
	tools, diagnostics := javascriptDevelopmentTools(root)
	refs = append(refs, tools...)
	messages = append(messages, diagnostics...)
	var manager string
	if json.Unmarshal(root["packageManager"], &manager) == nil {
		if dep, ok := packageManagerRequirement(manager); ok {
			refs = append(refs, dep)
		} else if base, emptyBuild := strings.CutSuffix(manager, "+"); emptyBuild && !strings.Contains(base, "+") {
			// A truncated integrity suffix identifies the manager but leaves its pin incomplete.
			if dep, ok := packageManagerRequirement(base); ok && packageLockExactVersion(dep.VersionConstraint) {
				dep.Raw = manager
				dep.VersionConstraint = ""
				refs = append(refs, dep)
				messages = append(messages, "packageManager: missing build metadata after +")
			}
		}
	}
	return refs, messages
}

func javascriptDevelopmentTools(root map[string]json.RawMessage) ([]DependencyReference, []string) {
	var refs []DependencyReference
	var messages []string
	add := func(group, name string, value json.RawMessage) {
		raw := name
		var version string
		if len(value) != 0 {
			if json.Unmarshal(value, &version) != nil || strings.TrimSpace(version) == "" || !npmOverrideRegistrySpec(version) {
				messages = append(messages, fmt.Sprintf("%s: expected a version constraint for %s", group, name))
				return
			}
			raw += "@" + version
			if group == "devEngines.packageManager" {
				if manager, ok := packageManagerRequirement(raw); ok {
					version = manager.VersionConstraint
				}
			}
		}
		refs = append(refs, DependencyReference{
			PackageType: "generic", Raw: raw, Name: name, VersionConstraint: version,
			SourceGroup: group, Scope: ScopeBuild, Relationship: RelationshipInconclusive,
		})
	}

	var volta map[string]json.RawMessage
	if json.Unmarshal(root["volta"], &volta) == nil {
		for _, name := range []string{"node", "npm", "pnpm", "yarn"} {
			if value, ok := volta[name]; ok {
				add("volta", name, value)
			}
		}
	}

	var engines map[string]json.RawMessage
	if json.Unmarshal(root["devEngines"], &engines) != nil {
		return refs, messages
	}
	for _, field := range []string{"runtime", "packageManager"} {
		raw, ok := engines[field]
		if !ok || isJSONNull(raw) {
			continue
		}
		group := "devEngines." + field
		var entries []json.RawMessage
		if json.Unmarshal(raw, &entries) != nil {
			entries = []json.RawMessage{raw}
		}
		for _, entry := range entries {
			var tool struct {
				Name    string          `json:"name"`
				Version json.RawMessage `json:"version"`
			}
			if json.Unmarshal(entry, &tool) != nil || tool.Name == "" {
				messages = append(messages, group+": expected a named tool")
				continue
			}
			switch field {
			case "runtime":
				if tool.Name != "node" && tool.Name != "bun" && tool.Name != "deno" {
					continue
				}
			case "packageManager":
				if tool.Name != "npm" && tool.Name != "pnpm" && tool.Name != "yarn" && tool.Name != "bun" {
					continue
				}
			}
			add(group, tool.Name, tool.Version)
		}
	}
	return refs, messages
}

func javascriptReplacements(group string, entries map[string]any) ([]DependencyReference, []string) {
	var refs []DependencyReference
	var messages []string
	for _, selector := range sortedStringKeys(entries) {
		spec, ok := entries[selector].(string)
		if group != "resolutions" && spec == "-" {
			continue
		}
		name := replacementPackageName(group, selector)
		if !ok || name == "" || strings.TrimSpace(spec) == "" {
			messages = append(messages, fmt.Sprintf("%s %q: expected a package selector and replacement", group, selector))
			continue
		}
		dep, supported := javascriptReplacement(group, name, spec)
		if group == "resolutions" && spec == "workspace:" {
			// Defer bare workspace selectors until all member manifests are known.
			dep = packageJSONDependency(name, spec, group, "")
			dep.Relationship = RelationshipInconclusive
		} else if !supported {
			messages = append(messages, fmt.Sprintf("%s %q: unsupported replacement", group, selector))
			continue
		}
		dep.SourceGroup = group
		if name != selector {
			ensureDependencyAttribute(&dep, "selector", selector)
		}
		refs = append(refs, dep)
	}
	return refs, messages
}

// A Yarn workspace path may include scoped directories. A leading scope
// or a version suffix could instead be a package alias.
var yarnWorkspacePath = regexp.MustCompile(`^[a-zA-Z0-9_.-]+(/@?[a-zA-Z0-9_.-]+)+$`)

// esy resolutions can select a JSON manifest in a pinned repository.
var esyManifestResolution = regexp.MustCompile(`^([A-Za-z0-9_-]+/[A-Za-z0-9_-][A-Za-z0-9_.-]*):([A-Za-z0-9_-][A-Za-z0-9_.-]*\.json)#([a-fA-F0-9]{40})$`)

var pnpmArchiveTemplate = regexp.MustCompile(`^@[A-Za-z_][A-Za-z0-9_]*@/[A-Za-z0-9_@./-]+\.(tgz|tar\.gz)$`)

func javascriptReplacement(group, name, spec string) (DependencyReference, bool) {
	protocol, target, found := strings.Cut(spec, ":")
	if !found {
		if group == "pnpm.overrides" && pnpmArchiveTemplate.MatchString(spec) && fs.ValidPath(spec) {
			// Keep the template literal. No substitution or filesystem lookup.
			return DependencyReference{
				Name: name, Raw: name + "@" + spec, OriginKind: OriginPath,
				Relationship: RelationshipInconclusive, SourceGroup: group,
				Attributes: map[string]string{"path": spec},
			}, true
		}
		return npmOverrideReplacement(name, spec)
	}
	switch protocol {
	case "catalog":
		dep := packageJSONDependency(name, spec, group, "")
		dep.Relationship = RelationshipInconclusive
		return dep, true
	case "patch":
		if group == "resolutions" {
			return yarnPatchReplacement(name, spec)
		}
		return DependencyReference{}, false
	case "portal":
		if group != "resolutions" {
			return DependencyReference{}, false
		}
	case "link", "workspace":
	default:
		if group == "resolutions" {
			if match := esyManifestResolution.FindStringSubmatch(spec); match != nil {
				dep := packageJSONDependency(name, spec, group, "")
				dep.OriginKind = OriginGit
				dep.Relationship = RelationshipInconclusive
				dep.Attributes = map[string]string{"source_url": match[1], "manifest": match[2], "source_ref": match[3]}
				return dep, true
			}
		}
		return npmOverrideReplacement(name, spec)
	}

	if strings.TrimSpace(target) == "" || strings.ContainsAny(target, "\r\n\x00") || (strings.Contains(target, ":") && !isWindowsAbsolutePath(target)) {
		return DependencyReference{}, false
	}
	dep := packageJSONDependency(name, spec, group, "")
	dep.Relationship = RelationshipInconclusive
	if protocol == "link" {
		return dep, true
	}
	if protocol == "workspace" {
		path := strings.HasPrefix(target, "./") || strings.HasPrefix(target, "../") ||
			(group == "resolutions" && fs.ValidPath(target) && yarnWorkspacePath.MatchString(target))
		if !path {
			// A workspace alias needs its own package identity.
			valid := target == "^" || target == "~" || (npmOverrideRangeToken.MatchString(target) && strings.ContainsAny(target, "0123456789*xX"))
			return dep, valid
		}
	}
	if protocol == "portal" {
		dep.OriginKind = OriginPath
	}
	dep.VersionConstraint = ""
	dep.Attributes = map[string]string{"path": target, "protocol": protocol}
	return dep, true
}

// Yarn escapes the source descriptor separately from the patch fragment.
func yarnPatchReplacement(name, spec string) (DependencyReference, bool) {
	declared := name
	source := spec
	var patch string
	// Bound repeated unescaping of nested patch descriptors.
	for depth := 0; strings.HasPrefix(source, "patch:"); depth++ {
		encoded, fragment, found := strings.Cut(strings.TrimPrefix(source, "patch:"), "#")
		if depth >= 8 || !found || strings.TrimSpace(fragment) == "" {
			return DependencyReference{}, false
		}
		if depth == 0 {
			patch = fragment
		}
		descriptor, err := url.PathUnescape(encoded)
		inner, ok := strings.CutPrefix(descriptor, name+"@")
		if err != nil {
			return DependencyReference{}, false
		}
		if !ok {
			// Only the outer descriptor can rename a package at an exact release.
			target, version := parseNPMAlias(descriptor)
			if depth != 0 || !npmOverrideName.MatchString(target) || !packageLockExactVersion(version) {
				return DependencyReference{}, false
			}
			name, inner = target, version
		}
		source = inner
	}
	if patch == "" {
		return DependencyReference{}, false
	}
	if path, local := strings.CutPrefix(source, "file:"); local {
		if strings.TrimSpace(path) == "" {
			return DependencyReference{}, false
		}
	} else if requirement, registry := strings.CutPrefix(source, "npm:"); registry {
		if !npmOverrideRegistrySpec(requirement) || !strings.ContainsAny(requirement, "0123456789*") && !packageJSONRegistryTag.MatchString(requirement) {
			return DependencyReference{}, false
		}
		source = requirement
	} else if !packageLockExactVersion(source) {
		return DependencyReference{}, false
	}
	dep := packageJSONDependency(name, source, "resolutions", "")
	dep.Raw = declared + "@" + spec
	if declared != name {
		ensureDependencyAttribute(&dep, "declared_name", declared)
	}
	dep.Relationship = RelationshipInconclusive
	ensureDependencyAttribute(&dep, "patch", patch)
	return dep, true
}

func replacementPackageName(group, selector string) string {
	if group == "resolutions" {
		// A scoped package occupies the last two segments of a Yarn selector.
		parts := strings.Split(selector, "/")
		start := len(parts) - 1
		if start > 0 && strings.HasPrefix(parts[start-1], "@") {
			start--
		}
		selector = strings.Join(parts[start:], "/")
	} else {
		// A pnpm parent selector uses > before a package, unlike a >= comparator.
		for i := len(selector) - 2; i > 0; i-- {
			if selector[i] == '>' && selector[i-1] != '@' && selector[i-1] != ' ' && selector[i+1] != '=' {
				selector = selector[i+1:]
				break
			}
		}
	}
	if len(selector) > 1 {
		if at := strings.IndexByte(selector[1:], '@'); at >= 0 {
			suffix := selector[at+2:]
			// A pnpm workspace convergence selector ends in a bare @.
			convergence := group == "overrides" && suffix == ""
			constraint := strings.TrimPrefix(suffix, "npm:")
			if !convergence && (constraint == "" || !npmOverrideRegistrySpec(constraint)) {
				return ""
			}
			selector = selector[:at+1]
		}
	}
	if !npmOverrideName.MatchString(selector) || strings.Contains(selector, "*") {
		return ""
	}
	return selector
}

func packageManagerRequirement(raw string) (DependencyReference, bool) {
	name, version, _ := strings.Cut(raw, "@")
	switch name {
	case "npm", "pnpm", "yarn", "bun", "vlt", "nub", "aube":
	default:
		return DependencyReference{}, false
	}
	// Keep partial requirements as written. Canonicalizing would invent a release.
	if !semver.IsValid("v" + strings.TrimPrefix(version, "v")) {
		return DependencyReference{}, false
	}
	// Corepack appends an integrity hash to the version. Keep it in the raw declaration.
	if base, metadata, found := strings.Cut(version, "+"); found {
		algorithm, digest, _ := strings.Cut(metadata, ".")
		sha1 := algorithm == "sha1" && len(digest) == 40
		sha2 := algorithm == "sha224" || algorithm == "sha256" || algorithm == "sha384" || algorithm == "sha512"
		if (sha1 || sha2) && digest != "" && strings.Trim(digest, "0123456789abcdefABCDEF") == "" {
			version = base
		}
	}
	return DependencyReference{Raw: raw, Name: name, PackageType: "generic", VersionConstraint: version, SourceGroup: "packageManager", Scope: ScopeBuild, Relationship: RelationshipDirect}, true
}
