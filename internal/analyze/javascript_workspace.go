package analyze

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"
)

type javascriptManifest struct {
	path           string
	root           string
	localName      string
	localVersion   string
	hasDeps        bool
	manager        string
	managerInvalid bool
	parseFailed    bool
	workspaces     []string
	hasWorkspaces  bool
	hasCatalogs    bool
	owners         map[string]string
}

type javascriptProjects struct {
	manifests   map[string]javascriptManifest
	pnpm        map[string]javascriptPNPMWorkspace
	yarn        map[string]bool
	parseErrors []policyParseError
}

type javascriptPNPMWorkspace struct {
	patterns []string
	err      error
}

var javascriptLockfiles = map[string][]string{
	"npm":  {"package-lock.json", "npm-shrinkwrap.json"},
	"pnpm": {"pnpm-lock.yaml"},
	"yarn": {"yarn.lock"},
	"bun":  {"bun.lock", "bun.lockb"},
}

func readJavaScriptProjects(sources []DependencySourceResult) javascriptProjects {
	projects := javascriptProjects{
		manifests: make(map[string]javascriptManifest),
		pnpm:      make(map[string]javascriptPNPMWorkspace),
		yarn:      make(map[string]bool),
	}
	for _, source := range sources {
		switch source.Detector {
		case "js":
			root := repositoryParent(source.Path)
			manifest, err := readJavaScriptManifest(source.content, source)
			if err != nil {
				manifest = javascriptManifest{path: source.Path, root: root, parseFailed: true}
				projects.parseErrors = append(projects.parseErrors, policyParseError{detector: source.Detector, path: source.Path, detail: err.Error()})
			}
			projects.manifests[root] = manifest
		case "js-pnpm-workspace":
			root := repositoryParent(source.Path)
			var workspace javascriptPNPMWorkspace
			if _, exists := projects.pnpm[root]; exists {
				workspace.err = fmt.Errorf("multiple pnpm workspace definitions in %q", projectSubject(root).ProjectRoot)
			} else {
				var config struct {
					Packages []string `yaml:"packages"`
				}
				workspace.err = yaml.Unmarshal(source.content, &config)
				workspace.patterns = cleanPatterns(config.Packages)
			}
			if workspace.err != nil {
				projects.parseErrors = append(projects.parseErrors, policyParseError{detector: source.Detector, path: source.Path, detail: workspace.err.Error()})
			}
			projects.pnpm[root] = workspace
		case "js-yarnrc":
			projects.yarn[repositoryParent(source.Path)] = true
		}
	}
	for root, manifest := range projects.manifests {
		for manager := range javascriptLockfiles {
			if owner := projects.findOwner(root, manager); owner != root {
				if manifest.owners == nil {
					manifest.owners = make(map[string]string)
				}
				manifest.owners[manager] = owner
			}
		}
		projects.manifests[root] = manifest
	}
	return projects
}

func (projects javascriptProjects) owner(root, manager string) string {
	if owner, ok := projects.manifests[root].owners[manager]; ok {
		return owner
	}
	return root
}

func (projects javascriptProjects) findOwner(root, manager string) string {
	for ancestor := root; ; ancestor = repositoryParent(ancestor) {
		manifest := projects.manifests[ancestor]
		if manifest.parseFailed || manifest.managerInvalid {
			return root
		}

		patterns := manifest.workspaces
		configured := len(patterns) > 0 || projects.yarn[ancestor] || (manager == "bun" && manifest.hasWorkspaces)
		if manager == "pnpm" {
			workspace, exists := projects.pnpm[ancestor]
			if workspace.err != nil {
				return root
			}
			patterns, configured = workspace.patterns, exists
		}
		if configured {
			for member := root; member != ancestor; member = repositoryParent(member) {
				if _, exists := projects.manifests[member]; exists &&
					!workspaceMatches(workspaceRelativePath(ancestor, member), patterns) {
					return root
				}
			}
			return ancestor
		}
		if ancestor == "" || len(manifest.workspaces) > 0 ||
			(ancestor != root && manifest.manager != "" && manifest.manager != manager) {
			return root
		}
	}
}

func readJavaScriptManifest(data []byte, source DependencySourceResult) (javascriptManifest, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return javascriptManifest{}, err
	}
	manifest := javascriptManifest{path: source.Path, root: repositoryParent(source.Path), hasDeps: source.Analysis.Presence == PresencePresent && !source.constraintsOnly}
	if source.packageJSON {
		var name, version string
		if json.Unmarshal(raw["name"], &name) == nil && npmOverrideName.MatchString(name) &&
			json.Unmarshal(raw["version"], &version) == nil {
			manifest.localName = name
			manifest.localVersion = version
		}
	}
	var packageManager string
	if value, ok := raw["packageManager"]; ok {
		if err := json.Unmarshal(value, &packageManager); err != nil {
			manifest.managerInvalid = true
		} else if packageManager != "" {
			manifest.manager = normalizeJavaScriptManager(packageManager)
			manifest.managerInvalid = manifest.manager == ""
		}
	}
	manifest.hasCatalogs = hasBunCatalogs(raw)
	_, manifest.hasWorkspaces = raw["workspaces"]
	manifest.workspaces = decodeJavaScriptWorkspaces(raw["workspaces"])
	return manifest, nil
}

func normalizeJavaScriptManager(value string) string {
	name := value
	if index := strings.Index(value, "@"); index >= 0 {
		name = value[:index]
	}
	switch strings.ToLower(name) {
	case "npm", "pnpm", "yarn", "bun":
		return strings.ToLower(name)
	default:
		return ""
	}
}

func decodeJavaScriptWorkspaces(raw json.RawMessage) []string {
	if len(raw) == 0 {
		return nil
	}
	var list []string
	if json.Unmarshal(raw, &list) == nil {
		return cleanPatterns(list)
	}
	var object struct {
		Packages []string `json:"packages"`
	}
	if json.Unmarshal(raw, &object) == nil {
		return cleanPatterns(object.Packages)
	}
	return nil
}

func workspaceRelativePath(root, child string) string {
	return strings.TrimPrefix(strings.TrimPrefix(child, root), "/")
}

func workspaceMatches(relative string, patterns []string) bool {
	included := false
	for _, pattern := range patterns {
		if strings.HasPrefix(pattern, "!") {
			if pathGlobMatches(strings.TrimPrefix(pattern, "!"), relative) {
				return false
			}
		} else if pathGlobMatches(pattern, relative) {
			included = true
		}
	}
	return included
}

// A bare workspace: resolution has no path or range. Only a unique member
// of the declaring Yarn workspace can establish its target.
func resolveYarnWorkspaceSelectors(sources []DependencySourceResult, projects javascriptProjects) {
	type member struct{ owner, name string }
	var counts map[member]int
	for i := range sources {
		s := &sources[i]
		if s.Detector != "js" {
			continue
		}
		before := len(s.Dependencies)
		s.Dependencies = slices.DeleteFunc(s.Dependencies, func(d DependencyReference) bool {
			if d.OriginKind != OriginWorkspace || d.SourceGroup != "resolutions" || d.Raw != d.Name+"@workspace:" {
				return false
			}
			if counts == nil {
				counts = make(map[member]int)
				for root, manifest := range projects.manifests {
					owner := projects.owner(root, "yarn")
					if root != owner && manifest.localName != "" {
						counts[member{owner, manifest.localName}]++
					}
				}
			}
			root := repositoryParent(s.Path)
			if s.packageJSON && projects.manifests[root].manager == "yarn" && counts[member{root, d.Name}] == 1 {
				return false
			}
			s.Diagnostics = append(s.Diagnostics, Diagnostic{
				Severity: DiagnosticWarning, Code: incompleteExtractionCode,
				Message: fmt.Sprintf("resolutions %q: expected a unique Yarn workspace member", d.Name),
			})
			s.Analysis.Extraction = ExtractionPartial
			return true
		})
		if before > 0 && len(s.Dependencies) == 0 {
			s.Analysis.Extraction = ExtractionUnsupported
		}
	}
}
