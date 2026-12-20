package analyze

import (
	"bytes"
	"fmt"
	"io"

	"github.com/distribution/reference"
	"go.yaml.in/yaml/v4"
)

type ansibleTasksParser struct{}

func newAnsibleTasksParser(struct{}) (sourceAnalyzer, error) { return ansibleTasksParser{}, nil }

type ansibleImages struct {
	deps  []DependencyReference
	notes []string
}

func (a *ansibleImages) tasks(value any, group string, depth int) {
	tasks, ok := value.([]any)
	if !ok {
		return
	}
	if depth > 64 {
		a.notes = append(a.notes, "Ansible task nesting limit reached")
		return
	}
	for i, item := range tasks {
		task, _ := asStringMap(item)
		prefix := fmt.Sprintf("%s[%d].", group, i)
		for _, module := range []string{"docker_container", "community.docker.docker_container", "docker_swarm_service", "community.docker.docker_swarm_service", "execution_environment", "awx.awx.execution_environment"} {
			args, _ := asStringMap(task[module])
			image, present := args["image"]
			if !present {
				continue
			}
			raw, _ := image.(string)
			dep, valid := dockerImageDependency(raw)
			path := prefix + module + ".image"
			if _, err := reference.Parse(raw); err != nil || !valid {
				a.notes = append(a.notes, "unresolved Ansible image in "+path)
				continue
			}
			dep.SourceGroup = path
			dep.Scope = ScopeRuntime
			dep.Relationship = RelationshipDirect
			a.deps = append(a.deps, dep)
		}
		for _, key := range []string{"block", "rescue", "always"} {
			if children, found := task[key]; found {
				a.tasks(children, prefix+key, depth+1)
			}
		}
	}
}

func (ansibleTasksParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	if !bytes.Contains(content, []byte("image")) {
		return sourceAnalyzerResult{}, nil
	}
	var images ansibleImages
	decoder := yaml.NewDecoder(bytes.NewReader(content))
	for {
		var doc any
		if err := decoder.Decode(&doc); err != nil {
			if err == io.EOF {
				break
			}
			return sourceAnalyzerResult{}, fmt.Errorf("parse Ansible tasks %q: %w", path, err)
		}
		images.tasks(doc, "tasks", 0)
	}
	if len(images.deps) == 0 && len(images.notes) == 0 {
		return sourceAnalyzerResult{}, nil
	}
	return semanticAnalyzerResult(images.deps, images.notes), nil
}
