package analyze

import (
	"fmt"
	"io/fs"
	"path"
	"strings"

	"go.yaml.in/yaml/v4"
)

// Keep only candidate references and forwarding flags until all action
// metadata has been scanned. Never open a path taken from a uses value.
type localSetup struct {
	calls    []localSetupCall
	forwards map[string]bool
}

type localSetupCall struct {
	path  string
	input string
	dep   DependencyReference
}

func (l *localSetup) collect(steps *yaml.Node, group string, inputs *yaml.Node) {
	if steps == nil || steps.Kind != yaml.SequenceNode {
		return
	}
	for i, step := range steps.Content {
		use := githubYAMLField(step, "uses")
		if use == nil || use.Kind != yaml.ScalarNode {
			continue
		}
		raw := strings.TrimSpace(use.Value)
		name, ref, _ := strings.Cut(raw, "@")
		local := (strings.HasPrefix(raw, "./.github/actions/") || strings.HasPrefix(raw, "$/.github/actions/")) &&
			!strings.ContainsAny(raw[2:], "@\\${}") && fs.ValidPath(raw[2:])
		if !local && inputs == nil {
			continue
		}
		for _, tool := range []string{"node", "python", "go", "java"} {
			action := "actions/setup-" + tool
			if !local && (!strings.EqualFold(name, action) || ref == "" || strings.ContainsAny(ref, "$ {}@")) {
				continue
			}
			if tool == "java" && !local {
				pkg := githubYAMLField(step, "with", "java-package")
				if pkg != nil && (pkg.Kind != yaml.ScalarNode || pkg.Value != "jdk") {
					continue
				}
			}
			field := tool + "-version"
			arg := githubYAMLField(step, "with", field)
			if arg == nil || arg.Kind != yaml.ScalarNode {
				continue
			}
			if local {
				input := githubSetupInput{field, tool}
				for _, dep := range input.appendDependencies(nil, step, action, group, i) {
					l.calls = append(l.calls, localSetupCall{name[2:], tool, dep})
				}
			} else if githubYAMLField(inputs, field) != nil && strings.TrimSpace(arg.Value) == "${{ inputs."+field+" }}" {
				if l.forwards == nil {
					l.forwards = make(map[string]bool)
				}
				l.forwards[tool] = true
			}
		}
	}
}

func resolveLocalSetup(sources []DependencySourceResult) {
	wrappers := make(map[string]map[string]bool)
	for i := range sources {
		s := &sources[i]
		if s.localSetup != nil && len(s.localSetup.forwards) > 0 && strings.Contains("/"+s.Path, "/.github/workflows/") {
			wrappers[s.Path] = s.localSetup.forwards
		}
		switch path.Base(s.Path) {
		case "action.yml", "action.yaml":
			key := path.Dir(s.Path)
			if _, ambiguous := wrappers[key]; ambiguous || s.localSetup == nil {
				wrappers[key] = nil
			} else {
				wrappers[key] = s.localSetup.forwards
			}
		}
	}
	for i := range sources {
		s := &sources[i]
		if s.localSetup == nil {
			continue
		}
		// The scan can include multiple repositories. Keep the caller’s project prefix.
		idx := strings.LastIndex("/"+s.Path, "/.github/")
		if idx >= 0 && len(s.localSetup.calls) > 0 {
			prefix := s.Path[:idx]
			for _, call := range s.localSetup.calls {
				if wrappers[prefix+call.path][call.input] {
					s.Dependencies = append(s.Dependencies, call.dep)
				}
			}
			sortDependencyReferences(s.Dependencies)
		}
		s.localSetup = nil
	}
}

// A reusable workflow can forward serialized step lists to Toolshed.
// Require both the declared input and the forwarding step in the scanned file.
func (l *localSetup) collectWorkflowSteps(root, job *yaml.Node, uses, group string) {
	steps := githubYAMLField(job, "steps")
	if steps != nil && steps.Kind == yaml.SequenceNode {
		for _, step := range steps.Content {
			use := githubYAMLField(step, "uses")
			if use == nil {
				continue
			}
			name, ref, _ := strings.Cut(use.Value, "@")
			if name != "envoyproxy/toolshed/actions/github/run" || ref == "" || strings.ContainsAny(ref, "@ $%{}") {
				continue
			}
			for _, field := range []string{"steps-pre", "steps-post"} {
				declaration := githubYAMLField(root, "on", "workflow_call", "inputs", field, "type")
				arg := githubYAMLField(step, "with", field)
				if declaration != nil && declaration.Value == "string" && arg != nil && strings.TrimSpace(arg.Value) == "${{ inputs."+field+" }}" {
					if l.forwards == nil {
						l.forwards = make(map[string]bool)
					}
					l.forwards[field] = true
				}
			}
		}
	}
	file, ok := strings.CutPrefix(uses, "./.github/workflows/")
	if !ok || !fs.ValidPath(file) || strings.Contains(file, "/") || (path.Ext(file) != ".yml" && path.Ext(file) != ".yaml") {
		return
	}
	for _, field := range []string{"steps-pre", "steps-post"} {
		arg := githubYAMLField(job, "with", field)
		if arg == nil || arg.Kind != yaml.ScalarNode {
			continue
		}
		if strings.TrimSpace(arg.Value) != "${{ matrix."+field+" }}" {
			l.collectStepList(uses[2:], field, group+".with."+field, arg)
			continue
		}
		include := githubYAMLField(job, "strategy", "matrix", "include")
		if include == nil || include.Kind != yaml.SequenceNode {
			continue
		}
		for i, item := range include.Content {
			l.collectStepList(uses[2:], field, fmt.Sprintf("%s.strategy.matrix.include[%d].%s", group, i, field), githubYAMLField(item, field))
		}
	}
}

func (l *localSetup) collectStepList(file, field, group string, arg *yaml.Node) {
	if arg == nil || arg.Kind != yaml.ScalarNode || !strings.Contains(arg.Value, "uses:") {
		return
	}
	// Make Toolshed placeholders valid plain YAML scalars without evaluating them.
	var steps []struct{ Uses string }
	if yaml.Unmarshal([]byte(strings.ReplaceAll(arg.Value, "%{{", "${{")), &steps) != nil {
		return
	}
	for _, step := range steps {
		if strings.ContainsAny(step.Uses, "$%{} \t\r\n") {
			continue
		}
		dep, ok := (githubActionsWorkflowParser{}).repositoryDependency(step.Uses, group)
		if ok && dep.OriginKind == OriginGit {
			l.calls = append(l.calls, localSetupCall{file, field, dep})
		}
	}
}
