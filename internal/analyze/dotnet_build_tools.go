package analyze

import "strings"

// Only versioned SDK declarations identify a package here. Built-in SDK names
// alone do not imply a NuGet reference.
func dotnetBuildResult(root *dotnetXMLNode, deps []DependencyReference, warnings []string) sourceAnalyzerResult {
	add := func(group, name, version, condition string) {
		name = strings.TrimSpace(name)
		version = strings.TrimSpace(version)
		if version == "" {
			return
		}
		if !literalNuGetName.MatchString(name) || !dotnetThreePartVersion.MatchString(version) {
			warnings = append(warnings, "unresolved MSBuild "+group+" declaration")
			return
		}
		dep := DependencyReference{
			Raw: name + "@" + version, Name: name, VersionConstraint: version, PackageType: "nuget",
			SourceGroup: group, Scope: ScopeBuild, Relationship: RelationshipDirect, OriginKind: OriginRegistry,
		}
		if condition != "" {
			dep.Attributes = map[string]string{"condition": condition}
		}
		deps = append(deps, dep)
	}
	for entry := range strings.SplitSeq(root.attributes["Sdk"], ";") {
		if name, version, ok := strings.Cut(entry, "/"); ok {
			add("Project.Sdk", name, version, "")
		}
	}
	addImport := func(node *dotnetXMLNode, parent string) {
		a := node.attributes
		if a["Sdk"] != "" && strings.TrimSpace(a["Project"]) != "" {
			add("Import.Sdk", a["Sdk"], a["Version"], combineMSBuildConditions(parent, a["Condition"]))
		}
	}
	for _, node := range root.children {
		a := node.attributes
		switch node.name {
		case "Sdk":
			add("Sdk", a["Name"], a["Version"], strings.TrimSpace(a["Condition"]))
		case "Import":
			addImport(node, "")
		case "ImportGroup", "ItemGroup":
			for _, item := range node.children {
				attrs := item.attributes
				if node.name == "ImportGroup" && item.name == "Import" {
					addImport(item, a["Condition"])
				}
				if node.name == "ItemGroup" && item.name == "DotNetCliToolReference" && attrs["Include"] != "" {
					add(item.name, attrs["Include"], attrs["Version"], combineMSBuildConditions(a["Condition"], attrs["Condition"]))
				}
			}
		}
	}
	return semanticAnalyzerResult(deps, warnings)
}
