package analyze

import (
	"fmt"
	"io"
	"strings"

	"go.yaml.in/yaml/v4"
)

// Only decode single documents at known manifest fields. Never render templates.
func decodeEmbeddedImages(raw any, dst any) bool {
	text, _ := raw.(string)
	if !strings.Contains(text, "image:") {
		return false
	}
	decoder := yaml.NewDecoder(strings.NewReader(text))
	var extra any
	return decoder.Decode(dst) == nil && decoder.Decode(&extra) == io.EOF
}

func embeddedManifest(raw any) map[string]any {
	var doc map[string]any
	if !decodeEmbeddedImages(raw, &doc) {
		return nil
	}
	return doc
}

// Delegate to addWorkload only, so a nested document cannot start another decode.
func (images *workloadImages) addEmbeddedImages(root map[string]any) {
	api, _ := root["apiVersion"].(string)
	kind, _ := root["kind"].(string)
	if api == "" || kind == "" {
		if root["apiVersion"] != nil || root["kind"] != nil {
			return
		}
		path, _ := root["path"].(string)
		location, _ := root["Location"].(string)
		name, _ := root["Name"].(string)
		switch {
		case root["type"] == "file" && strings.HasPrefix(path, "/etc/kubernetes/manifests/"):
			images.addWorkload(embeddedManifest(root["contents"]), "contents.")
		case name != "" && strings.HasPrefix(location, "manifests/"):
			images.addWorkload(embeddedManifest(root["Contents"]), "Contents.")
		}
		return
	}

	metadata, _ := asStringMap(root["metadata"])
	annotations, _ := asStringMap(metadata["annotations"])
	const function = "config.kubernetes.io/function"
	fn := embeddedManifest(annotations[function])
	images.addScoped(fn["container"], "metadata.annotations."+function+".container", ScopeBuild)

	switch {
	case api == "v1" && kind == "ConfigMap":
		images.addOLMCatalog(root, "")
		data, _ := asStringMap(root["data"])
		labels, _ := asStringMap(metadata["labels"])
		if labels["workflows.argoproj.io/configmap-type"] == "ExecutorPlugin" {
			images.add(embeddedManifest(data["sidecar.container"]), "data.sidecar.container")
		}
		if metadata["name"] == "workflow-controller-configmap" {
			var drivers []any
			if decodeEmbeddedImages(data["artifactDrivers"], &drivers) {
				images.addList(drivers, "data.artifactDrivers")
			}
		}
		config := embeddedManifest(data["katib-config.yaml"])
		if config["kind"] == "KatibConfig" && config["apiVersion"] == "config.kubeflow.org/v1beta1" {
			runtime, _ := asStringMap(config["runtime"])
			for _, field := range []string{"metricsCollectors", "suggestions", "earlyStoppings"} {
				images.addList(runtime[field], "data.katib-config.yaml.runtime."+field)
			}
		}
	case api == "argoproj.io/v1alpha1" && (kind == "Workflow" || kind == "WorkflowTemplate" || kind == "ClusterWorkflowTemplate"):
		spec, _ := asStringMap(root["spec"])
		templates, _ := spec["templates"].([]any)
		for i, t := range templates {
			resource := workloadMap(t, "resource")
			switch resource["action"] {
			case "create", "apply", "replace":
				images.addWorkload(embeddedManifest(resource["manifest"]), fmt.Sprintf("spec.templates[%d].resource.manifest.", i))
			}
		}
	case api == "policy.open-cluster-management.io/v1" && kind == "Policy":
		images.addPolicyTemplates(root)
	}
}

func (images *workloadImages) addPolicyTemplates(root map[string]any) {
	spec, _ := asStringMap(root["spec"])
	policies, _ := spec["policy-templates"].([]any)
	for i, policy := range policies {
		def := workloadMap(policy, "objectDefinition")
		if def["kind"] != "ConfigurationPolicy" || def["apiVersion"] != "policy.open-cluster-management.io/v1" {
			continue
		}
		cfg, _ := asStringMap(def["spec"])
		objects, _ := cfg["object-templates"].([]any)
		for j, raw := range objects {
			object, _ := asStringMap(raw)
			switch object["complianceType"] {
			case "musthave", "mustonlyhave":
				prefix := fmt.Sprintf("spec.policy-templates[%d].objectDefinition.spec.object-templates[%d].objectDefinition.", i, j)
				images.addWorkload(workloadMap(object, "objectDefinition"), prefix)
			}
		}
	}
}

// OLM stores its operator catalog as a single YAML sequence inside ConfigMap data.
func (images *workloadImages) addOLMCatalog(config map[string]any, prefix string) {
	data, _ := asStringMap(config["data"])
	text, _ := data["clusterServiceVersions"].(string)
	if !strings.Contains(text, "ClusterServiceVersion") {
		return
	}
	decoder := yaml.NewDecoder(strings.NewReader(text))
	var entries []map[string]any
	var extra any
	if decoder.Decode(&entries) != nil || decoder.Decode(&extra) != io.EOF {
		return
	}
	for i, entry := range entries {
		if entry["kind"] == "ClusterServiceVersion" && entry["apiVersion"] == "operators.coreos.com/v1alpha1" {
			images.addWorkload(entry, fmt.Sprintf("%sdata.clusterServiceVersions[%d].", prefix, i))
		}
	}
}
