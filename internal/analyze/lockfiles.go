package analyze

import (
	"path"
	"slices"
	"strings"
)

func mapCandidateLockfiles(sources []DependencySourceResult, ctx evaluationContext, discovered map[string]struct{}) {
	for i := range sources {
		source := &sources[i]
		if source.Form != FormManifest && source.Form != FormBuildDefinition {
			continue
		}
		root := repositoryParent(source.Path)
		owners := map[string]string{}
		switch path.Base(source.Path) {
		case "package.json":
			for manager, filenames := range javascriptLockfiles {
				owner := ctx.javascript.owner(root, manager)
				for _, filename := range filenames {
					owners[filename] = owner
				}
			}
		case "pyproject.toml":
			uvOwner := root
			if project, ok := ctx.uv[root]; ok {
				uvOwner = project.ownerRoot
			}
			owners = map[string]string{"uv.lock": uvOwner, "poetry.lock": root, "pdm.lock": root}
		case "Pipfile":
			owners["Pipfile.lock"] = root
		case "Cargo.toml":
			owner := root
			if manifest, ok := ctx.cargo[source.Path]; ok {
				owner = manifest.ownerRoot
			}
			owners["Cargo.lock"] = owner
		case "composer.json":
			disabled := false
			for _, manifest := range ctx.composer {
				if manifest.path == source.Path {
					disabled = manifest.lockDisabled
				}
			}
			if !disabled {
				owners["composer.lock"] = root
			}
		case "build.gradle", "build.gradle.kts":
			owners["gradle.lockfile"] = root
			owners["buildscript-gradle.lockfile"] = root
		case "Gemfile":
			owners["Gemfile.lock"] = root
		default:
			switch path.Ext(source.Path) {
			case ".csproj", ".fsproj", ".vbproj":
				owners["packages.lock.json"] = root
			default:
				continue
			}
		}
		source.Lockfiles = []string{}
		for name, owner := range owners {
			for _, dir := range []string{root, owner} {
				candidate := joinRoot(dir, name)
				if _, exists := discovered[candidate]; exists && !slices.Contains(source.Lockfiles, candidate) {
					source.Lockfiles = append(source.Lockfiles, candidate)
				}
			}
		}
		slices.Sort(source.Lockfiles)
	}
}

type lockfileTOMLProject struct {
	workspace   *lockfileTOMLWorkspace
	independent bool
}

type lockfileTOMLWorkspace struct {
	Members []string
	Exclude []string
}

func lockfileTOMLOwner(root string, projects map[string]lockfileTOMLProject) string {
	return tomlWorkspaceOwner(root, projects, false)
}

func tomlWorkspaceOwner(root string, projects map[string]lockfileTOMLProject, implicit bool) string {
	for ancestor := root; ; ancestor = repositoryParent(ancestor) {
		project := projects[ancestor]
		if project.independent || (ancestor == root && project.workspace != nil) {
			return root
		}
		if workspace := project.workspace; workspace != nil {
			relative := workspaceRelativePath(ancestor, root)
			if !implicit && !workspaceMatches(relative, workspace.Members) {
				return root
			}
			for member := root; member != ancestor; member = repositoryParent(member) {
				if _, exists := projects[member]; !exists {
					continue
				}
				for _, excluded := range workspace.Exclude {
					if pathGlobMatches(strings.TrimPrefix(excluded, "!"), workspaceRelativePath(ancestor, member)) {
						return root
					}
				}
			}
			return ancestor
		}
		if ancestor == "" {
			return root
		}
	}
}
