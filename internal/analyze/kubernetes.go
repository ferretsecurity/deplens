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
	var dependencies []DependencyReference
	var incomplete []string
	for _, field := range []string{"containers", "initContainers", "ephemeralContainers"} {
		containers, _ := spec[field].([]any)
		for i, raw := range containers {
			container, _ := asStringMap(raw)
			image, exists := container["image"]
			if !exists {
				continue
			}
			group := fmt.Sprintf("%s%s.%s[%d].image", prefix, path, field, i)
			text, _ := image.(string)
			dep, ok := dockerImageDependency(text)
			if _, err := reference.Parse(text); err != nil || !ok {
				incomplete = append(incomplete, group+" is not a literal container image")
				continue
			}
			dep.SourceGroup = group
			dep.Relationship = RelationshipDirect
			dep.Scope = ScopeRuntime
			dependencies = append(dependencies, dep)
		}
	}
	return dependencies, incomplete
}
