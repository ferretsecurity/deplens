package analyze

import (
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
	path string
	dep  DependencyReference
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
		name, ref, _ := strings.Cut(strings.TrimSpace(use.Value), "@")
		local := strings.HasPrefix(name, "./.github/actions/") && !strings.ContainsAny(use.Value, "@\\${}") && fs.ValidPath(name[2:])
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
					l.calls = append(l.calls, localSetupCall{name[2:], dep})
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
				if wrappers[prefix+call.path][call.dep.Name] {
					s.Dependencies = append(s.Dependencies, call.dep)
				}
			}
			sortDependencyReferences(s.Dependencies)
		}
		s.localSetup = nil
	}
}
