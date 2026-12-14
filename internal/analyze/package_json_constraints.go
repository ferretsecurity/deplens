package analyze

import (
	"encoding/json"
	"fmt"
	"strings"
)

func packageJSONConstraints(root map[string]json.RawMessage) ([]DependencyReference, []string) {
	var refs []DependencyReference
	var messages []string
	var engines map[string]json.RawMessage
	if json.Unmarshal(root["engines"], &engines) == nil {
		for _, name := range sortedStringKeys(engines) {
			scope := ScopeRuntime
			switch name {
			case "node", "deno", "bun", "vscode":
			case "pnpm", "npm", "yarn":
				scope = ScopeBuild
			default:
				continue
			}
			var spec string
			if json.Unmarshal(engines[name], &spec) != nil || strings.TrimSpace(spec) == "" || !npmOverrideRegistrySpec(spec) {
				messages = append(messages, fmt.Sprintf("engines.%s: expected a version constraint", name))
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
	var manager string
	if json.Unmarshal(root["packageManager"], &manager) == nil {
		if dep, ok := packageManagerPin(manager); ok {
			refs = append(refs, dep)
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
		dep, supported := npmOverrideReplacement(name, spec)
		if !supported {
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
			constraint := strings.TrimPrefix(selector[at+2:], "npm:")
			if constraint == "" || !npmOverrideRegistrySpec(constraint) {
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

func packageManagerPin(raw string) (DependencyReference, bool) {
	name, version, _ := strings.Cut(raw, "@")
	switch name {
	case "npm", "pnpm", "yarn", "bun":
	default:
		return DependencyReference{}, false
	}
	if !packageLockExactVersion(version) {
		return DependencyReference{}, false
	}
	// Corepack appends an integrity hash to the version. Keep it in the raw declaration.
	if base, metadata, found := strings.Cut(version, "+"); found {
		algorithm, digest, _ := strings.Cut(metadata, ".")
		if (algorithm == "sha224" || algorithm == "sha256" || algorithm == "sha384" || algorithm == "sha512") && digest != "" && strings.Trim(digest, "0123456789abcdefABCDEF") == "" {
			version = base
		}
	}
	return DependencyReference{Raw: raw, Name: name, PackageType: "generic", VersionConstraint: version, SourceGroup: "packageManager", Scope: ScopeBuild, Relationship: RelationshipDirect}, true
}
