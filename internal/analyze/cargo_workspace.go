package analyze

import (
	"fmt"
	"path"
	"strings"

	"github.com/BurntSushi/toml"
)

type cargoManifest struct {
	root                        string
	ownerRoot                   string
	detector                    DetectorID
	hasDeps                     bool
	application                 bool
	virtualWorkspaceWithMembers bool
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
	for manifestPath, project := range projects {
		project.ownerRoot = lockfileTOMLOwner(project.root, workspaces)
		projects[manifestPath] = project
	}
	return projects, parseErrors
}

func readCargoProject(source DependencySourceResult, discovered map[string]struct{}) (cargoManifest, lockfileTOMLProject, error) {
	var document map[string]any
	var membership lockfileTOMLProject
	if err := toml.Unmarshal(source.content, &document); err != nil {
		return cargoManifest{}, membership, err
	}
	root := repositoryParent(source.Path)
	project := cargoManifest{root: root, detector: source.Detector}
	for _, key := range []string{"dependencies", "dev-dependencies", "build-dependencies"} {
		project.hasDeps = project.hasDeps || nonEmptyValue(document[key])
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
		project.hasDeps = project.hasDeps || nonEmptyValue(workspace["dependencies"])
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
