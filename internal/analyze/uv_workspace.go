package analyze

import (
	"fmt"

	"github.com/BurntSushi/toml"
)

type uvProject struct {
	path      string
	ownerRoot string
	hasDeps   bool
	managed   bool
}

func readUVProjects(inputs []policyInput) (map[string]uvProject, []policyParseError) {
	projects := make(map[string]uvProject, len(inputs))
	workspaces := make(map[string]lockfileTOMLProject, len(inputs))
	var parseErrors []policyParseError
	for _, input := range inputs {
		root := repositoryParent(input.path)
		project, membership, err := readUVProject(input)
		if err != nil {
			parseErrors = append(parseErrors, policyParseError{detector: "python-pyproject", path: input.path, detail: err.Error()})
			workspaces[root] = lockfileTOMLProject{independent: true}
			continue
		}
		projects[root] = project
		workspaces[root] = membership
	}
	for root, project := range projects {
		project.ownerRoot = lockfileTOMLOwner(root, workspaces)
		projects[root] = project
	}
	return projects, parseErrors
}

func readUVProject(input policyInput) (uvProject, lockfileTOMLProject, error) {
	var project uvProject
	var membership lockfileTOMLProject
	if input.readError != nil {
		return project, membership, input.readError
	}
	var document map[string]any
	if err := toml.Unmarshal(input.content, &document); err != nil {
		return project, membership, err
	}
	declarations, _ := document["project"].(map[string]any)
	project.path = input.path
	project.hasDeps = nonEmptyValue(declarations["dependencies"]) || nonEmptyValue(declarations["optional-dependencies"]) ||
		nonEmptyValue(document["dependency-groups"])
	tool, _ := document["tool"].(map[string]any)
	settings, exists := tool["uv"]
	if !exists {
		return project, membership, nil
	}
	uv, ok := settings.(map[string]any)
	if !ok {
		return project, membership, fmt.Errorf("tool.uv must be a table")
	}
	if !project.hasDeps {
		dev, _ := uv["dev-dependencies"].([]any)
		for _, entry := range dev {
			if _, err := parseDevelopmentRequirement(entry); err == nil {
				project.hasDeps = true
				break
			}
		}
	}
	project.managed = true
	if value, exists := uv["managed"]; exists {
		managed, ok := value.(bool)
		if !ok {
			return project, membership, fmt.Errorf("tool.uv.managed must be a boolean")
		}
		project.managed = managed
		membership.independent = !managed
	}
	if value, exists := uv["workspace"]; exists {
		workspace, ok := value.(map[string]any)
		if !ok {
			return project, membership, fmt.Errorf("tool.uv.workspace must be a table")
		}
		members, err := uvWorkspacePatterns(workspace, "members")
		if err != nil {
			return project, membership, err
		}
		exclude, err := uvWorkspacePatterns(workspace, "exclude")
		if err != nil {
			return project, membership, err
		}
		membership.workspace = &lockfileTOMLWorkspace{Members: members, Exclude: exclude}
	}
	return project, membership, nil
}

func uvWorkspacePatterns(workspace map[string]any, key string) ([]string, error) {
	value, exists := workspace[key]
	if !exists {
		return nil, nil
	}
	values, ok := value.([]any)
	if !ok {
		return nil, fmt.Errorf("tool.uv.workspace.%s must be an array of strings", key)
	}
	patterns := make([]string, 0, len(values))
	for _, value := range values {
		pattern, ok := value.(string)
		if !ok {
			return nil, fmt.Errorf("tool.uv.workspace.%s must be an array of strings", key)
		}
		patterns = append(patterns, pattern)
	}
	return cleanPatterns(patterns), nil
}
