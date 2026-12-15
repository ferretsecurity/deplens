package analyze

import (
	"bytes"
	"fmt"
	"io"
	"strings"

	"github.com/distribution/reference"
	"go.yaml.in/yaml/v4"
)

type kubernetesConfig struct{}
type kubernetesParser struct{}

func newKubernetesParser(kubernetesConfig) (sourceAnalyzer, error) {
	return kubernetesParser{}, nil
}

func (kubernetesParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	if !bytes.Contains(content, []byte("apiVersion")) || !bytes.Contains(content, []byte("image")) {
		return sourceAnalyzerResult{}, nil
	}
	var dependencies []DependencyReference
	var incomplete []string
	decoder := yaml.NewDecoder(bytes.NewReader(content))
	for {
		var document any
		err := decoder.Decode(&document)
		if err == io.EOF {
			break
		}
		if err != nil {
			if len(dependencies) == 0 && len(incomplete) == 0 {
				return sourceAnalyzerResult{}, nil
			}
			incomplete = append(incomplete, fmt.Sprintf("parse %q: %v", path, err))
			break
		}
		root, _ := asStringMap(document)
		if root["kind"] == "List" && root["apiVersion"] == "v1" {
			items, _ := root["items"].([]any)
			for i, item := range items {
				workload, _ := asStringMap(item)
				images, messages := kubernetesImages(workload, fmt.Sprintf("items[%d].", i))
				dependencies = append(dependencies, images...)
				incomplete = append(incomplete, messages...)
			}
			continue
		}
		images, messages := kubernetesImages(root, "")
		dependencies = append(dependencies, images...)
		incomplete = append(incomplete, messages...)
	}
	if len(dependencies) == 0 && len(incomplete) == 0 {
		return sourceAnalyzerResult{}, nil
	}
	sortDependencyReferences(dependencies)
	return semanticAnalyzerResult(dependencies, incomplete), nil
}

func kubernetesImages(root map[string]any, prefix string) ([]DependencyReference, []string) {
	kind, _ := root["kind"].(string)
	api, _ := root["apiVersion"].(string)
	var path string
	switch {
	case api == "argoproj.io/v1alpha1":
		return argoWorkflowImages(root, kind, prefix)
	case kind == "Pod" && api == "v1":
		path = "spec"
	case kind == "CronJob" && (api == "batch/v1" || api == "batch/v1beta1"):
		path = "spec.jobTemplate.spec.template.spec"
	case kind == "Job" && api == "batch/v1", kind == "ReplicationController" && api == "v1":
		path = "spec.template.spec"
	case api == "apps/v1" || api == "apps/v1beta1" || api == "apps/v1beta2" || api == "extensions/v1beta1":
		switch kind {
		case "Deployment", "ReplicaSet", "StatefulSet", "DaemonSet":
			path = "spec.template.spec"
		default:
			return nil, nil
		}
	default:
		return nil, nil
	}
	spec := root
	for _, field := range strings.Split(path, ".") {
		spec, _ = asStringMap(spec[field])
	}
	var images workloadImages
	for _, field := range []string{"containers", "initContainers", "ephemeralContainers"} {
		images.addList(spec[field], prefix+path+"."+field)
	}
	return images.dependencies, images.incomplete
}

func argoWorkflowImages(root map[string]any, kind, prefix string) ([]DependencyReference, []string) {
	spec, _ := asStringMap(root["spec"])
	path := prefix + "spec"
	switch kind {
	case "Workflow", "WorkflowTemplate", "ClusterWorkflowTemplate":
	case "CronWorkflow":
		spec, _ = asStringMap(spec["workflowSpec"])
		path += ".workflowSpec"
	default:
		return nil, nil
	}
	var images workloadImages
	templates, _ := spec["templates"].([]any)
	for i, raw := range templates {
		template, _ := asStringMap(raw)
		base := fmt.Sprintf("%s.templates[%d].", path, i)
		for _, field := range []string{"container", "script"} {
			images.add(template[field], base+field)
		}
		for _, field := range []string{"initContainers", "sidecars"} {
			images.addList(template[field], base+field)
		}
		set, _ := asStringMap(template["containerSet"])
		images.addList(set["containers"], base+"containerSet.containers")
	}
	return images.dependencies, images.incomplete
}

type workloadImages struct {
	dependencies []DependencyReference
	incomplete   []string
}

func (images *workloadImages) addList(raw any, path string) {
	containers, _ := raw.([]any)
	for i, container := range containers {
		images.add(container, fmt.Sprintf("%s[%d]", path, i))
	}
}

func (images *workloadImages) add(raw any, path string) {
	container, _ := asStringMap(raw)
	image, exists := container["image"]
	if !exists {
		return
	}
	group := path + ".image"
	text, _ := image.(string)
	dep, ok := dockerImageDependency(text)
	if _, err := reference.Parse(text); err != nil || !ok {
		images.incomplete = append(images.incomplete, group+" is not a literal container image")
		return
	}
	dep.SourceGroup = group
	dep.Relationship = RelationshipDirect
	dep.Scope = ScopeRuntime
	images.dependencies = append(images.dependencies, dep)
}
