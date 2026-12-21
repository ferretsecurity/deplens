package analyze

import (
	"fmt"
	"path"

	"strings"
)

type cargoManifest struct {
	root                        string
	ownerRoot                   string
	detector                    DetectorID
	hasDeps                     bool
	application                 bool
	virtualWorkspaceWithMembers bool
	pathDependencies            []string
	inheritedDependencies       []string
	workspacePaths              map[string]string
}

func readCargoProjects(sources []DependencySourceResult, discovered map[string]struct{}) (map[string]cargoManifest, []policyParseError) {
	projects := make(map[string]cargoManifest)
	workspaces := make(map[string]lockfileTOMLProject)
	var parseErrors []policyParseError
	for _, source := range sources {
		cargoFilename := path.Base(source.Path) == "Cargo.toml"
		if source.Detector != "rust-cargo" && !cargoFilename {
			continue
		}
		project, membership, err := readCargoProject(source, discovered)
		if err != nil {
			if source.Detector == "rust-cargo" {
				parseErrors = append(parseErrors, policyParseError{detector: source.Detector, path: source.Path, detail: err.Error()})
			}
			if cargoFilename {
				workspaces[repositoryParent(source.Path)] = lockfileTOMLProject{independent: true}
			}
			continue
		}
		projects[source.Path] = project
		if cargoFilename {
			workspaces[project.root] = membership
		}
	}
	var members []cargoManifest
	for manifestPath, project := range projects {
		project.ownerRoot = lockfileTOMLOwner(project.root, workspaces)
		projects[manifestPath] = project
		if workspaces[project.ownerRoot].workspace != nil {
			members = append(members, project)
		}
	}
	// Only follow path dependencies reachable from a workspace member.
	for len(members) > 0 {
		member := members[0]
		members = members[1:]
		owner := member.ownerRoot
		paths := member.pathDependencies
		for _, name := range member.inheritedDependencies {
			if dep := projects[joinRoot(owner, "Cargo.toml")].workspacePaths[name]; dep != "" && !path.IsAbs(dep) {
				paths = append(paths, path.Join(owner, dep))
			}
		}
		for _, root := range paths {
			manifestPath := joinRoot(root, "Cargo.toml")
			dep, ok := projects[manifestPath]
			if !ok || dep.ownerRoot == owner || tomlWorkspaceOwner(root, workspaces, true) != owner {
				continue
			}
			dep.ownerRoot = owner
			projects[manifestPath] = dep
			members = append(members, dep)
		}
	}
	return projects, parseErrors
}

func readCargoProject(source DependencySourceResult, discovered map[string]struct{}) (cargoManifest, lockfileTOMLProject, error) {
	var membership lockfileTOMLProject
	manifest, err := decodeCargoManifest(source.content)
	if err != nil {
		return cargoManifest{}, membership, err
	}
	document := manifest.root
	root := repositoryParent(source.Path)
	project := cargoManifest{root: root, detector: source.Detector, hasDeps: manifest.hasDependencies()}
	project.workspacePaths = make(map[string]string)
	for _, group := range manifest.groups {
		for name, value := range group.values {
			table, _ := value.(map[string]any)
			dependencyPath, _ := table["path"].(string)
			if group.name == "workspace.dependencies" {
				project.workspacePaths[name] = dependencyPath
				continue
			}
			if dependencyPath != "" && !path.IsAbs(dependencyPath) {
				project.pathDependencies = append(project.pathDependencies, path.Join(root, dependencyPath))
			}
			if inherited, _ := table["workspace"].(bool); inherited {
				project.inheritedDependencies = append(project.inheritedDependencies, name)
			}
		}
	}
	project.application = nonEmptyValue(document["bin"])
	packageTable, hasPackage := document["package"].(map[string]any)
	if hasPackage {
		project.application = project.application || nonEmptyValue(packageTable["default-run"])
	}
	if _, ok := discovered[joinRoot(root, "src/main.rs")]; ok {
		project.application = true
	}
	if value, exists := document["workspace"]; exists {
		workspace, ok := value.(map[string]any)
		if !ok {
			return project, membership, fmt.Errorf("workspace must be a table")
		}
		members, err := cargoWorkspacePatterns(workspace, "members")
		if err != nil {
			return project, membership, err
		}
		exclude, err := cargoWorkspacePatterns(workspace, "exclude")
		if err != nil {
			return project, membership, err
		}
		membership.workspace = &lockfileTOMLWorkspace{Members: members, Exclude: exclude}
		project.virtualWorkspaceWithMembers = !hasPackage && len(cleanPatterns(members)) > 0
	}
	return project, membership, nil
}

func cargoWorkspacePatterns(workspace map[string]any, key string) ([]string, error) {
	value, exists := workspace[key]
	if !exists {
		return nil, nil
	}
	values, ok := value.([]any)
	if !ok {
		return nil, fmt.Errorf("workspace.%s must be an array of strings", key)
	}
	patterns := make([]string, 0, len(values))
	for _, value := range values {
		pattern, ok := value.(string)
		if !ok {
			return nil, fmt.Errorf("workspace.%s must be an array of strings", key)
		}
		patterns = append(patterns, strings.TrimRight(strings.TrimPrefix(pattern, "./"), "/"))
	}
	return patterns, nil
}
