package analyze

import (
	"strings"
	"testing"
)

func TestKubernetesListSkipsUnrelatedImages(t *testing.T) {
	result, err := (kubernetesParser{}).Analyze("items.yaml", []byte(`apiVersion: v1
kind: List
items:
  - apiVersion: custom.example/v1
    kind: Deployment
    spec: {template: {spec: {containers: [{image: wrong}]}}}
  - apiVersion: v1
    kind: Pod
    spec:
      containers: [{image: "${IMAGE}"}]
      ephemeralContainers: [{image: "redis:7@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"}]
`))
	if err != nil || len(result.Dependencies) != 1 || result.Analysis.Extraction != ExtractionPartial {
		t.Fatalf("%+v %v", result, err)
	}
	d := result.Dependencies[0]
	if d.Name != "redis" || d.Version != "7" || d.Attributes["digest"] == "" || d.SourceGroup != "items[1].spec.ephemeralContainers[0].image" {
		t.Fatalf("%+v", d)
	}
}

func TestArgoTemplateImages(t *testing.T) {
	for _, kind := range []string{"Workflow", "WorkflowTemplate", "ClusterWorkflowTemplate"} {
		t.Run(kind, func(t *testing.T) {
			result, err := (kubernetesParser{}).Analyze("workflow.yaml", []byte(`apiVersion: argoproj.io/v1alpha1
kind: `+kind+`
spec:
  templates:
    - container: {image: "redis:7"}
      sidecars: [{image: "proxy:v2"}]
      initContainers: [{image: "init:1"}]
      metadata: {image: wrong}
    - script: {image: "python:3"}
    - container: {image: "{{inputs.parameters.image}}"}
`))
			if err != nil || result.Analysis.Extraction != ExtractionPartial || len(result.Dependencies) != 4 {
				t.Fatalf("%+v %v", result, err)
			}
			want := map[string]string{"redis": "templates[0].container", "proxy": "templates[0].sidecars[0]", "init": "templates[0].initContainers[0]", "python": "templates[1].script"}
			for _, d := range result.Dependencies {
				path, ok := want[d.Name]
				if !ok || d.SourceGroup != "spec."+path+".image" {
					t.Fatalf("%+v", d)
				}
				delete(want, d.Name)
			}
		})
	}
}

func TestArgoIgnoresUnrelatedTemplates(t *testing.T) {
	for _, header := range []string{"other.example/v1alpha1\nkind: Workflow", "argoproj.io/v2\nkind: Workflow", "argoproj.io/v1alpha1\nkind: Task", "argoproj.io/v1alpha1\nkind: CronWorkflow"} {
		result, err := (kubernetesParser{}).Analyze("other.yaml", []byte("apiVersion: "+header+"\nspec: {templates: [{container: {image: wrong}}]}"))
		if err != nil || len(result.Dependencies) != 0 {
			t.Fatalf("%s: %+v %v", header, result, err)
		}
	}
}

func TestKubernetesJSONRequiresWorkloadObject(t *testing.T) {
	const pod = `{"kind":"Pod","apiVersion":"v1","spec":{"containers":[{"image":"redis:7"}]}}`
	for _, content := range []string{
		pod + pod, "[" + pod + "]", `{"example":` + pod + "}",
		`{"kind":"Pod","apiVersion":"other/v1","spec":{"containers":[{"image":"wrong"}]}}`,
		"kind: Pod\napiVersion: v1\nspec: {containers: [{image: wrong}]}",
	} {
		result, err := (kubernetesParser{}).Analyze("fixture.JSON", []byte(content))
		if err != nil || len(result.Dependencies) != 0 {
			t.Fatalf("%s: %+v %v", content, result, err)
		}
	}
}

func TestDynamoAndGrovePodSpecs(t *testing.T) {
	result, err := (kubernetesParser{}).Analyze("graph.yaml", []byte(`apiVersion: nvidia.com/v1alpha1
kind: DynamoGraphDeployment
spec:
  services:
    Gateway:
      extraPodSpec:
        mainContainer: {image: "gateway:3"}
---
apiVersion: nvidia.com/v1beta1
kind: DynamoGraphDeployment
spec:
  components:
    - roles:
        - podTemplate:
            spec:
              initContainers: [{image: "loader:1"}]
---
apiVersion: nvidia.com/v1beta1
kind: DynamoComponentDeployment
spec:
  podTemplate:
    spec:
      containers: [{image: "worker:2"}]
---
apiVersion: grove.io/v1alpha1
kind: PodCliqueSet
spec:
  template:
    cliques:
      - spec:
          podSpec:
            containers: [{image: "proxy:4"}, {image: "${IMAGE}"}]
`))
	want := map[string]string{
		"gateway": "spec.services.Gateway.extraPodSpec.mainContainer.image",
		"loader":  "spec.components[0].roles[0].podTemplate.spec.initContainers[0].image",
		"worker":  "spec.podTemplate.spec.containers[0].image",
		"proxy":   "spec.template.cliques[0].spec.podSpec.containers[0].image",
	}
	if err != nil || len(result.Dependencies) != len(want) || result.Analysis.Extraction != ExtractionPartial {
		t.Fatalf("%+v %v", result, err)
	}
	for _, d := range result.Dependencies {
		if group, ok := want[d.Name]; !ok || d.SourceGroup != group {
			t.Fatalf("%+v", d)
		}
		delete(want, d.Name)
	}
}

func TestDynamoIgnoresUnrelatedTemplates(t *testing.T) {
	for _, header := range []string{"other.example/v1beta1\nkind: DynamoGraphDeployment", "nvidia.com/v1alpha1\nkind: DynamoGraphDeployment", "nvidia.com/v1beta1\nkind: Other"} {
		result, err := (kubernetesParser{}).Analyze("other.yaml", []byte("apiVersion: "+header+"\nspec: {components: [{podTemplate: {spec: {containers: [{image: wrong}]}}}]}"))
		if err != nil || len(result.Dependencies) != 0 {
			t.Fatalf("%s: %+v %v", header, result, err)
		}
	}
}

func TestOpenShiftTemplateWorkloadPaths(t *testing.T) {
	result, err := (kubernetesParser{}).Analyze("template.yaml", []byte(`apiVersion: template.openshift.io/v1
kind: Template
parameters: [{name: IMAGE, value: wrong}]
objects:
  - apiVersion: other.example/v1
    kind: DeploymentConfig
    spec: {template: {spec: {containers: [{image: wrong}]}}}
  - apiVersion: v1
    kind: PodTemplate
    template:
      spec:
        initContainers: [{image: "busybox:1"}]
        containers: [{image: "${IMAGE}"}]
  - apiVersion: v1
    kind: ConfigMap
    data: {image: wrong}
`))
	if err != nil || len(result.Dependencies) != 1 || result.Analysis.Extraction != ExtractionPartial {
		t.Fatalf("%+v %v", result, err)
	}
	d := result.Dependencies[0]
	if d.Name != "busybox" || d.Version != "1" || d.SourceGroup != "objects[1].template.spec.initContainers[0].image" {
		t.Fatalf("%+v", d)
	}
}

func TestIgnoreUnrelatedTemplateObjects(t *testing.T) {
	for _, header := range []string{"other.example/v1\nkind: Template", "template.openshift.io/v2\nkind: Template", "template.openshift.io/v1\nkind: Other", "v1\nkind: List"} {
		result, err := (kubernetesParser{}).Analyze("other.yaml", []byte("apiVersion: "+header+"\nobjects: [{apiVersion: v1, kind: Pod, spec: {containers: [{image: wrong}]}}]"))
		if err != nil || len(result.Dependencies) != 0 {
			t.Fatalf("%s: %+v %v", header, result, err)
		}
	}
}

func TestKubeVelaComponentImages(t *testing.T) {
	result, err := (kubernetesParser{}).Analyze("apps.yaml", []byte(`apiVersion: v1
kind: List
items:
  - apiVersion: example.org/v1beta1
    kind: Application
    spec:
      components: [{type: worker, properties: {image: wrong}}]
  - apiVersion: core.oam.dev/v1beta1
    kind: Application
    spec:
      components:
        - type: myworker
          properties: {image: wrong}
        - type: worker
          properties: {image: "example.org/worker:v2"}
        - type: webservice
          properties: {image: "${IMAGE}"}
`))
	if err != nil || len(result.Dependencies) != 1 || result.Analysis.Extraction != ExtractionPartial {
		t.Fatalf("%+v %v", result, err)
	}
	d := result.Dependencies[0]
	if d.Name != "example.org/worker" || d.Version != "v2" || d.SourceGroup != "items[1].spec.components[1].properties.image" {
		t.Fatalf("%+v", d)
	}
}

func TestTektonBuildImages(t *testing.T) {
	result, err := (kubernetesParser{}).Analyze("tasks.yaml", []byte(`apiVersion: v1
kind: List
items:
  - apiVersion: tekton.dev/v1
    kind: Task
    spec:
      steps: [{ref: {name: external}}, {image: "golang:1.24"}, {image: "$(params.image)"}]
      sidecars: [{image: "redis:7"}]
      params: [{image: wrong}]
  - apiVersion: tekton.dev/v1beta1
    kind: TaskRun
    spec:
      taskSpec: {steps: [{image: "node:22"}]}
  - apiVersion: tekton.dev/v1beta1
    kind: StepAction
    spec: {image: "python:3"}
  - apiVersion: tekton.dev/v1
    kind: Pipeline
    spec:
      tasks:
        - taskRef: {name: external}
        - pipelineSpec:
            tasks:
              - taskSpec: {steps: [{image: "busybox:1"}]}
  - apiVersion: custom.example/v1
    kind: Task
    spec: {steps: [{image: wrong}]}
`))
	want := map[string]string{
		"golang":  "items[0].spec.steps[1].image",
		"redis":   "items[0].spec.sidecars[0].image",
		"node":    "items[1].spec.taskSpec.steps[0].image",
		"python":  "items[2].spec.image",
		"busybox": "items[3].spec.tasks[1].pipelineSpec.tasks[0].taskSpec.steps[0].image",
	}
	if err != nil || len(result.Dependencies) != len(want) || result.Analysis.Extraction != ExtractionPartial {
		t.Fatalf("%+v %v", result, err)
	}
	for _, d := range result.Dependencies {
		if d.Scope != ScopeBuild || d.SourceGroup != want[d.Name] {
			t.Fatalf("%+v", d)
		}
		delete(want, d.Name)
	}
}

func TestSandboxPodTemplates(t *testing.T) {
	result, err := (kubernetesParser{}).Analyze("sandbox.yaml", []byte(`apiVersion: v1
kind: List
items:
  - apiVersion: agents.x-k8s.io/v1beta1
    kind: Sandbox
    spec:
      podTemplate: {spec: {containers: [{image: "python:3"}]}}
      template: {spec: {containers: [{image: wrong}]}}
  - apiVersion: extensions.agents.x-k8s.io/v1beta1
    kind: SandboxTemplate
    spec:
      podTemplate: {spec: {initContainers: [{image: "busybox:1"}]}}
  - apiVersion: agents.x-k8s.io/v1beta1
    kind: SandboxTemplate
    spec: {podTemplate: {spec: {containers: [{image: wrong}]}}}
  - apiVersion: custom.example/v1alpha1
    kind: Rollout
    spec: {template: {spec: {containers: [{image: wrong}]}}}
  - apiVersion: argoproj.io/v1alpha1
    kind: Rollout
    status: {template: {spec: {containers: [{image: wrong}]}}}
`))
	if err != nil || len(result.Dependencies) != 2 {
		t.Fatalf("%+v %v", result, err)
	}
	want := map[string]string{
		"python":  "items[0].spec.podTemplate.spec.containers[0].image",
		"busybox": "items[1].spec.podTemplate.spec.initContainers[0].image",
	}
	for _, d := range result.Dependencies {
		if d.SourceGroup != want[d.Name] || d.Scope != ScopeRuntime || d.Relationship != RelationshipDirect {
			t.Fatalf("%+v", d)
		}
		delete(want, d.Name)
	}
}

func TestOperatorImages(t *testing.T) {
	result, err := (kubernetesParser{}).Analyze("operators.yaml", []byte(`apiVersion: v1
kind: List
items:
  - apiVersion: operators.coreos.com/v1alpha1
    kind: ClusterServiceVersion
    spec:
      relatedImages:
        - name: database
          image: redis:7
        - image: "${IMAGE}"
      install:
        strategy: deployment
        spec:
          deployments:
            - spec:
                template:
                  spec:
                    initContainers: [{image: "busybox:1"}]
                    containers: [{image: "example/operator:2"}]
                    volumes: [{rbd: {image: wrong}}]
    status: {relatedImages: [{image: wrong}]}
  - apiVersion: operators.coreos.com/v1alpha1
    kind: ClusterServiceVersion
    spec:
      install:
        strategy: other
        spec:
          deployments: [{spec: {template: {spec: {containers: [{image: wrong}]}}}}]
  - apiVersion: custom.example/v1alpha1
    kind: ClusterServiceVersion
    spec: {relatedImages: [{image: wrong}]}
  - apiVersion: custom.example/v1alpha4
    kind: Cluster
    nodes: [{image: wrong}]
`))
	const base = "items[0].spec.install.spec.deployments[0].spec.template.spec."
	want := map[string]string{
		"redis":            "items[0].spec.relatedImages[0].image",
		"busybox":          base + "initContainers[0].image",
		"example/operator": base + "containers[0].image",
	}
	if err != nil || len(result.Dependencies) != len(want) || result.Analysis.Extraction != ExtractionPartial {
		t.Fatalf("%+v %v", result, err)
	}
	for _, d := range result.Dependencies {
		if d.SourceGroup != want[d.Name] || d.Scope != ScopeRuntime || d.Relationship != RelationshipDirect {
			t.Fatalf("%+v", d)
		}
		delete(want, d.Name)
	}
}

func TestRenderedManifestBoundaries(t *testing.T) {
	result, err := (kubernetesParser{}).Analyze("rendered.yaml", []byte(`resources:
  - apiVersion: custom.example/v1
    kind: Pod
    spec: {containers: [{image: wrong}]}
  - apiVersion: v1
    kind: Pod
    spec: {initContainers: [{image: "busybox:1"}]}
---
calls: {}
outputs: {metadata: {image: wrong}}
output:
  apiVersion: v1
  kind: Pod
  spec: {containers: [{image: "redis:7"}]}
---
apiVersion: custom.example/v1
kind: Record
resources:
  - apiVersion: v1
    kind: Pod
    spec: {containers: [{image: wrong}]}
---
output:
  apiVersion: v1
  kind: Pod
  spec: {containers: [{image: wrong}]}
---
calls: []
outputs: {}
output:
  apiVersion: v1
  kind: Pod
  spec: {containers: [{image: wrong}]}
`))
	want := map[string]string{
		"busybox": "resources[1].spec.initContainers[0].image",
		"redis":   "output.spec.containers[0].image",
	}
	if err != nil || len(result.Dependencies) != len(want) || result.Analysis.Extraction != ExtractionComplete {
		t.Fatalf("%+v %v", result, err)
	}
	for _, d := range result.Dependencies {
		if d.SourceGroup != want[d.Name] || d.Scope != ScopeRuntime {
			t.Fatalf("%+v", d)
		}
		delete(want, d.Name)
	}
}

func TestTalosComponentImages(t *testing.T) {
	result, err := (kubernetesParser{}).Analyze("components.yaml", []byte(`apiVersion: v1alpha1
kind: KubeletConfig
image: example/kubelet:1
---
apiVersion: v1alpha1
kind: UnattendedInstallConfig
installer: {image: "example/installer:1"}
---
apiVersion: v1alpha1
kind: KubeStaticPodConfig
pod:
  apiVersion: v1
  kind: Pod
  spec: {containers: [{image: "nginx:1"}]}
---
apiVersion: v1alpha1
kind: ImageVerificationConfig
rules: [{image: "wrong:1"}]
---
apiVersion: other/v1alpha1
kind: KubeletConfig
image: wrong
---
version: v1alpha1
machine: {type: other, install: {image: wrong}}
cluster: {}
`))
	want := map[string]string{
		"example/kubelet":   "image",
		"example/installer": "installer.image",
		"nginx":             "pod.spec.containers[0].image",
	}
	if err != nil || len(result.Dependencies) != len(want) || result.Analysis.Extraction != ExtractionComplete {
		t.Fatalf("%+v %v", result, err)
	}
	for _, d := range result.Dependencies {
		if d.SourceGroup != want[d.Name] || d.Scope != ScopeRuntime || d.Relationship != RelationshipDirect {
			t.Fatalf("%+v", d)
		}
		delete(want, d.Name)
	}
}

func TestKubernetesComponentImagePaths(t *testing.T) {
	result, err := (kubernetesParser{}).Analyze("components.yaml", []byte(`apiVersion: v1
kind: List
items:
  - apiVersion: kops.k8s.io/v1alpha2
    kind: Cluster
    spec:
      etcdClusters: [{image: etcd, manager: {image: manager}}]
      hooks: [{execContainer: {image: hook}}]
      networking: {kindnet: {image: kindnet}}
  - apiVersion: serving.kserve.io/v1alpha1
    kind: ClusterServingRuntime
    spec: {containers: [{image: serving}]}
  - apiVersion: serving.knative.dev/v1
    kind: Service
    spec: {template: {spec: {containers: [{image: server}]}}}
  - apiVersion: caching.internal.knative.dev/v1alpha1
    kind: Image
    spec: {image: cache}
  - apiVersion: sparkoperator.k8s.io/v1beta2
    kind: SparkApplication
    spec: {image: spark}
  - apiVersion: ceph.rook.io/v1
    kind: CephCluster
    spec: {cephVersion: {image: ceph}}
    status: {image: wrong}
  - apiVersion: nemoclaw.nvidia.com/managed-inference/v1
    kind: ServingRecipe
    spec: {runtime: {image: inference}}
  - apiVersion: kops.k8s.io/v1alpha2
    kind: InstanceGroup
    spec: {image: wrong}
  - apiVersion: v1
    kind: Service
    spec: {template: {spec: {containers: [{image: wrong}]}}}
`))
	want := map[string]string{
		"etcd":      "items[0].spec.etcdClusters[0].image",
		"manager":   "items[0].spec.etcdClusters[0].manager.image",
		"hook":      "items[0].spec.hooks[0].execContainer.image",
		"kindnet":   "items[0].spec.networking.kindnet.image",
		"serving":   "items[1].spec.containers[0].image",
		"server":    "items[2].spec.template.spec.containers[0].image",
		"cache":     "items[3].spec.image",
		"spark":     "items[4].spec.image",
		"ceph":      "items[5].spec.cephVersion.image",
		"inference": "items[6].spec.runtime.image",
	}
	if err != nil || len(result.Dependencies) != len(want) || result.Analysis.Extraction != ExtractionComplete {
		t.Fatalf("%+v %v", result, err)
	}
	for _, d := range result.Dependencies {
		if d.SourceGroup != want[d.Name] || d.Scope != ScopeRuntime || d.Relationship != RelationshipDirect {
			t.Fatalf("%+v", d)
		}
		delete(want, d.Name)
	}
}

func TestKubeVirtInstanceDisks(t *testing.T) {
	result, err := (kubernetesParser{}).Analyze("disks.yaml", []byte(`apiVersion: kubevirt.io/v1
kind: VirtualMachineInstance
spec:
  volumes:
    - rbd: {image: wrong}
    - containerDisk: {image: "example/disk:1"}
---
apiVersion: example.org/v1
kind: VirtualMachineInstance
spec:
  volumes: [{containerDisk: {image: wrong}}]
`))
	if err != nil || len(result.Dependencies) != 1 {
		t.Fatalf("%+v %v", result, err)
	}
	d := result.Dependencies[0]
	if d.Name != "example/disk" || d.SourceGroup != "spec.volumes[1].containerDisk.image" {
		t.Fatalf("%+v", d)
	}
}

func TestOpenSandboxReleaseImages(t *testing.T) {
	const digest = "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	result, err := (kubernetesParser{}).Analyze("release.yaml", []byte(`apiVersion: opensandbox.io/v1
kind: UmbrellaRelease
images:
  server: {image: "example/server", tag: release-1, digest: "`+digest+`"}
  pending: {image: example/pending, tag: release-1, digest: PENDING}
  invalid: {image: example/invalid, tag: "bad:tag", digest: "`+digest+`"}
  missing: {image: example/missing}
metadata: {image: wrong}
`))
	if err != nil || len(result.Dependencies) != 1 || result.Analysis.Extraction != ExtractionPartial {
		t.Fatalf("%+v %v", result, err)
	}
	d := result.Dependencies[0]
	if d.Name != "example/server" || d.Version != "release-1" || d.Attributes["digest"] != digest || d.SourceGroup != "images.server.image" || d.Scope != ScopeRuntime || d.Relationship != RelationshipDirect {
		t.Fatalf("%+v", d)
	}
}

func TestWorkloadComponentPaths(t *testing.T) {
	result, err := (kubernetesParser{}).Analyze("workloads.yaml", []byte(`apiVersion: v1
kind: List
items:
  - apiVersion: numaflow.numaproj.io/v1alpha1
    kind: MonoVertex
    spec:
      source: {udsource: {container: {image: input}}, transformer: {container: {image: transform}}}
      sink: {udsink: {container: {image: output}}}
      metadata: {container: {image: wrong}}
  - apiVersion: numaplane.numaproj.io/v1alpha1
    kind: PipelineRollout
    spec:
      pipeline: {spec: {vertices: [{}, {udf: {container: {image: process}}}]}}
  - apiVersion: agones.dev/v1
    kind: Fleet
    spec: {template: {spec: {template: {spec: {containers: [{image: game}]}}}}}
  - apiVersion: minio.min.io/v2
    kind: Tenant
    spec: {image: storage}
    status: {image: wrong}
  - apiVersion: ray.io/v1
    kind: RayJob
    spec: {rayClusterSpec: {workerGroupSpecs: [{template: {spec: {initContainers: [{image: setup}]}}}]}}
  - apiVersion: custom.example/v1
    kind: Tenant
    spec: {image: wrong}
  - apiVersion: ray.io/v1
    kind: Other
    spec: {headGroupSpec: {template: {spec: {containers: [{image: wrong}]}}}}
`))
	want := map[string]string{
		"input":     "items[0].spec.source.udsource.container.image",
		"transform": "items[0].spec.source.transformer.container.image",
		"output":    "items[0].spec.sink.udsink.container.image",
		"process":   "items[1].spec.pipeline.spec.vertices[1].udf.container.image",
		"game":      "items[2].spec.template.spec.template.spec.containers[0].image",
		"storage":   "items[3].spec.image",
		"setup":     "items[4].spec.rayClusterSpec.workerGroupSpecs[0].template.spec.initContainers[0].image",
	}
	if err != nil || len(result.Dependencies) != len(want) || result.Analysis.Extraction != ExtractionComplete {
		t.Fatalf("%+v %v", result, err)
	}
	for _, d := range result.Dependencies {
		if d.SourceGroup != want[d.Name] || d.Scope != ScopeRuntime || d.Relationship != RelationshipDirect {
			t.Fatalf("%+v", d)
		}
		delete(want, d.Name)
	}
}

func TestKubernetesTemplateLiteralImages(t *testing.T) {
	content := []byte(`{{- if .Values.enabled }}
apiVersion: apps/v1
kind: Deployment
metadata:
  name: {{ .Release.Name }}
spec:
  template:
    spec:
      initContainers:
        - image: "example/init:2"
      containers:
        - image: "example/app:{{ .Values.tag }}"
        - image: {{ .Values.image }}
        - image: 'nginx:1.27'
{{- end }}
`)
	result, err := (kubernetesParser{}).Analyze("chart/templates/app.yaml", content)
	if err != nil || len(result.Dependencies) != 3 || result.Analysis.Extraction != ExtractionPartial {
		t.Fatalf("%+v %v", result, err)
	}
	want := map[string]string{"example/app": "spec.template.spec.containers[0].image", "example/init": "spec.template.spec.initContainers[0].image", "nginx": "spec.template.spec.containers[2].image"}
	for _, d := range result.Dependencies {
		if d.SourceGroup != want[d.Name] || d.Scope != ScopeRuntime || d.Relationship != RelationshipDirect {
			t.Fatalf("%+v", d)
		}
		if d.Name == "example/app" && (d.Raw != "example/app:{{ .Values.tag }}" || d.Version != "" || d.VersionConstraint != "") {
			t.Fatal(d)
		}
		delete(want, d.Name)
	}
	for _, tc := range []struct {
		path    string
		content []byte
	}{
		{"app.yaml", content},
		{"templates/app.yaml", append([]byte("{{/*\n"), content...)},
		{"templates/app.yaml", append(content, []byte("bad: [")...)},
		{"templates/other.yaml", []byte("{{ if .enabled }}\napiVersion: v1\nkind: ConfigMap\ndata:\n  image: wrong\n{{ end }}")},
		{"templates/invalid.yaml", []byte("{{ if .enabled }}\napiVersion: v1\nkind: Pod\nspec:\n  containers:\n    - image: invalid!\n{{ end }}")},
		{"templates/invalid.yaml", []byte("{{ if .enabled }}\napiVersion: v1\nkind: Pod\nspec:\n  containers:\n    - image: TEMPLATE$\n{{ end }}")},
	} {
		got, err := (kubernetesParser{}).Analyze(tc.path, tc.content)
		if err != nil || got.Recognized || len(got.Dependencies) != 0 {
			t.Fatalf("%s: %+v %v", tc.path, got, err)
		}
	}
}

func TestKubernetesOperatorReferences(t *testing.T) {
	for _, tc := range []struct{ api, kind, spec, group string }{
		{"core.strimzi.io/v1", "StrimziPodSet", "{pods: [{spec: {containers: [{image: example/app:1}]}}]}", "spec.pods[0].spec.containers[0].image"},
		{"apps.kruise.io/v1alpha1", "SidecarSet", "{containers: [{image: example/app:1}]}", "spec.containers[0].image"},
		{"sandbox.opensandbox.io/v1alpha1", "Pool", "{template: {spec: {initContainers: [{image: example/app:1}]}}}", "spec.template.spec.initContainers[0].image"},
		{"workspace.devfile.io/v1alpha2", "DevWorkspace", "{template: {components: [{container: {image: example/app:1}}]}}", "spec.template.components[0].container.image"},
		{"fission.io/v1", "Environment", "{runtime: {podspec: {containers: [{image: example/app:1}]}}}", "spec.runtime.podspec.containers[0].image"},
		{"fission.io/v1", "Environment", "{runtime: {image: example/app:1}}", "spec.runtime.image"},
		{"openfaas.com/v1", "Function", "{image: example/app:1}", "spec.image"},
		{"operator.tigera.io/v1", "ImageSet", "{images: [{image: example/app}]}", "spec.images[0].image"},
		{"apps.kruise.io/v1alpha1", "Other", "{template: {spec: {containers: [{image: wrong:1}]}}}", ""},
		{"core.strimzi.io/v1", "StrimziPodSet", "{pods: [{status: {image: wrong:1}}]}", ""},
		{"example.org/v1", "Function", "{image: wrong:1}", ""},
		{"monitoring.coreos.com/v1", "Prometheus", "{image: example/app:1}", "spec.image"},
		{"image.toolkit.fluxcd.io/v1", "ImageRepository", "{image: example/app}", "spec.image"},
		{"postgresql.cnpg.io/v1", "ClusterImageCatalog", "{images: [{image: example/app:1}]}", "spec.images[0].image"},
		{"keda.sh/v1alpha1", "ScaledJob", "{jobTargetRef: {template: {spec: {containers: [{image: example/app:1}]}}}}", "spec.jobTargetRef.template.spec.containers[0].image"},
		{"argoproj.io/v1alpha1", "Experiment", "{templates: [{template: {spec: {initContainers: [{image: example/app:1}]}}}]}", "spec.templates[0].template.spec.initContainers[0].image"},
		{"pkg.crossplane.io/v1alpha1", "Provider", "{package: example/app:1}", "spec.package"},
		{"pkg.crossplane.io/v1", "Provider", "{package: '${PACKAGE}'}", ""},
		{"pkg.crossplane.io/v1", "Provider", "{image: example/app:1}", ""},
		{"monitoring.coreos.com/v1", "Unknown", "{image: example/app:1}", ""},
		{"example.org/v1", "Provider", "{package: example/app:1}", ""},
	} {
		content := "apiVersion: " + tc.api + "\nkind: " + tc.kind + "\nspec: " + tc.spec + "\nstatus: {image: wrong:1}"
		got, err := (kubernetesParser{}).Analyze("operator.yaml", []byte(content))
		if err != nil {
			t.Fatal(err)
		}
		if tc.group == "" {
			if len(got.Dependencies) != 0 {
				t.Fatalf("%s: %+v", content, got)
			}
			continue
		}
		if len(got.Dependencies) != 1 || got.Dependencies[0].SourceGroup != tc.group || got.Dependencies[0].Name != "example/app" {
			t.Fatalf("%s: %+v", content, got)
		}
	}
}

func TestEmbeddedManifestBoundaries(t *testing.T) {
	const pod = "  apiVersion: v1\n  kind: Pod\n  spec: {containers: [{image: 'example/app:1'}]}\n"
	const task = "type: file\npath: /etc/kubernetes/manifests/app.yaml\ncontents: |\n"
	for _, tc := range []struct{ content, group string }{
		{task + pod, "contents.spec.containers[0].image"},
		{"Name: app\nLocation: manifests/app.yaml\nContents: |\n" + pod, "Contents.spec.containers[0].image"},
		{"type: file\npath: /tmp/app.yaml\ncontents: |\n" + pod, ""},
		{task + pod + "  ---\n" + pod, ""},
		{task + "  kind: [\n" + pod, ""},
		{"apiVersion: v1\nkind: ConfigMap\ndata:\n  example: |\n  " + pod, ""},
		{`apiVersion: v1
kind: ConfigMap
data:
  katib-config.yaml: |
    apiVersion: config.kubeflow.org/v1beta1
    kind: KatibConfig
    runtime:
      suggestions: [{image: example/app:1}]
`, "data.katib-config.yaml.runtime.suggestions[0].image"},
		{`apiVersion: policy.open-cluster-management.io/v1
kind: Policy
spec:
  policy-templates:
    - objectDefinition:
        kind: ConfigurationPolicy
        apiVersion: policy.open-cluster-management.io/v1
        spec:
          object-templates:
            - complianceType: mustnothave
              objectDefinition: {apiVersion: v1, kind: Pod, spec: {containers: [{image: wrong:1}]}}
            - complianceType: musthave
              objectDefinition: {apiVersion: v1, kind: Pod, spec: {containers: [{image: example/app:1}]}}
`, "spec.policy-templates[0].objectDefinition.spec.object-templates[1].objectDefinition.spec.containers[0].image"},
	} {
		got, err := (kubernetesParser{}).Analyze("embedded.yaml", []byte(tc.content))
		if err != nil {
			t.Fatal(err)
		}
		if tc.group == "" && len(got.Dependencies) == 0 {
			continue
		}
		if len(got.Dependencies) != 1 || got.Dependencies[0].SourceGroup != tc.group || got.Dependencies[0].Name != "example/app" {
			t.Fatalf("%s: %+v", tc.content, got)
		}
	}
}

func TestKubernetesTemplateSourceWithoutLiteralImages(t *testing.T) {
	for _, value := range []string{"{{ .image }}", "'{{ .repository }}:1'", "app:{{ .tag }}"} {
		content := "{{ if .enabled }}\napiVersion: v1\nkind: Pod\nspec:\n  containers:\n    - image: " + value + "\n{{ end }}"
		got, err := (kubernetesParser{}).Analyze("templates/dynamic.yaml", []byte(content))
		if err != nil || !got.Recognized || got.Analysis.Presence != PresencePresent || got.Analysis.Extraction != ExtractionUnsupported || len(got.Dependencies) != 0 {
			t.Fatalf("%s: %+v %v", value, got, err)
		}
	}
}

func TestKubernetesInlineTemplateBranches(t *testing.T) {
	const prefix = "apiVersion: v1\nkind: Pod\nspec:\n  containers:\n    - image: example/app:1\n"
	for _, tc := range []struct {
		extra string
		want  int
	}{
		{"      name: {{ .Name }}", 1},
		{"      {{ if .Flag }}\n      name: a\n      {{ else }}\n      name: b\n      {{ end }}", 1},
		{"      {{ if .Flag }}\n      image: other:1\n      {{ end }}", 0},
		{"      name: {{ .Name }}\n  containers: []", 0},
		{"      name: [BAD]-suffix\n      broken: [", 0},
	} {
		got, err := (kubernetesParser{}).Analyze("pod.yaml", []byte(prefix+tc.extra))
		if err != nil || len(got.Dependencies) != tc.want || got.Recognized != (tc.want > 0) {
			t.Fatalf("%s: %+v %v", tc.extra, got, err)
		}
	}
}

func TestKubernetesTemplateDocumentHeaders(t *testing.T) {
	for path, prefix := range map[string]string{
		"templates/job.yaml": "{{if .Values.enabled}}{{/* comment */}}\n",
		"pod.yaml":           "\uFEFF",
	} {
		got, err := (kubernetesParser{}).Analyze(path, []byte(prefix+"---\napiVersion: v1\nkind: Pod\nmetadata:\n  name: {{ .Name }}\nspec:\n  containers:\n    - image: example/app:1\n"))
		if err != nil || len(got.Dependencies) != 1 || got.Dependencies[0].Name != "example/app" {
			t.Fatalf("%s: %+v %v", path, got, err)
		}
	}
}

func TestKubernetesOperatorImagePaths(t *testing.T) {
	for _, tc := range []struct{ api, kind, fields, path string }{
		{"source.toolkit.fluxcd.io/v1beta2", "OCIRepository", "spec: {url: 'oci://registry.example/app:1'}", "spec.url"},
		{"extensions.higress.io/v1alpha1", "WasmPlugin", "spec: {url: file:///plugin.wasm}", ""},
		{"postgresql.cnpg.io/v1", "Cluster", "spec: {imageName: 'registry.example/app:1'}", "spec.imageName"},
		{"postgresql.cnpg.io/v1", "ImageCatalog", "spec: {componentImages: [{image: 'registry.example/app:1'}]}", "spec.componentImages[0].image"},
		{"cr.kanister.io/v1alpha1", "Blueprint", "actions: {backup: {phases: [{func: KubeTask, args: {image: 'registry.example/app:1'}}]}}", "actions.backup.phases[0].args.image"},
		{"cr.kanister.io/v1alpha1", "Blueprint", "actions: {backup: {phases: [{func: Other, args: {image: wrong}}]}}", ""},
		{"argoproj.io/v1alpha1", "Workflow", "spec: {templates: [{steps: [[{inline: {script: {image: 'registry.example/app:1'}}}]]}]}", "spec.templates[0].steps[0][0].inline.script.image"},
		{"serving.kserve.io/v1beta1", "InferenceService", "spec: {transformer: {containers: [{image: 'registry.example/app:1'}]}}", "spec.transformer.containers[0].image"},
		{"core.oam.dev/v1beta1", "ApplicationRevision", "spec: {application: {spec: {components: [{type: worker, properties: {image: 'registry.example/app:1'}}]}}}", "spec.application.spec.components[0].properties.image"},
		{"v1", "PodList", "items: [{spec: {containers: [{image: 'registry.example/app:1'}]}}]", "items[0].spec.containers[0].image"},
		{"serving.kserve.io/v1alpha2", "LLMInferenceService", "spec: {template: {containers: [{image: 'registry.example/app:1'}]}}", "spec.template.containers[0].image"},
		{"mlplatform.volcengine.com/v1", "MLService", "spec: {roles: [{template: {spec: {template: {spec: {containers: [{image: 'registry.example/app:1'}]}}}}}]}", "spec.roles[0].template.spec.template.spec.containers[0].image"},
		{"elasticsearch.k8s.elastic.co/v1", "Elasticsearch", "spec: {image: 'registry.example/app:1'}", "spec.image"},
		{"nvidia.com/v1alpha1", "DynamoGraphDeployment", "spec: {services: {Worker: {extraPodSpec: {initContainers: [{image: 'registry.example/app:1'}]}}}}", "spec.services.Worker.extraPodSpec.initContainers[0].image"},
		{"run.googleapis.com/v1", "Job", "spec: {template: {spec: {template: {spec: {containers: [{image: 'registry.example/app:1'}]}}}}}", "spec.template.spec.template.spec.containers[0].image"},
		{"run.googleapis.com/v1", "WorkerPool", "spec: {template: {spec: {containers: [{image: 'registry.example/app:1'}]}}}", "spec.template.spec.containers[0].image"},
		{"gateway.traefik.io/v1alpha1", "TraefikProxy", "spec: {deployment: {image: 'registry.example/app:1'}}", "spec.deployment.image"},
		{"milvus.io/v1alpha1", "MilvusCluster", "spec: {components: {image: 'registry.example/app:1'}}", "spec.components.image"},
		{"tailscale.com/v1alpha1", "ProxyClass", "spec: {statefulSet: {pod: {tailscaleContainer: {image: 'registry.example/app:1'}}}}", "spec.statefulSet.pod.tailscaleContainer.image"},
		{"tailscale.com/v1alpha1", "ProxyClass", "spec: {statefulSet: {pod: {tailscaleInitContainer: {image: 'registry.example/app:1'}}}}", "spec.statefulSet.pod.tailscaleInitContainer.image"},
		{"infinispan.org/v1", "Infinispan", "spec: {image: 'registry.example/app:1'}", "spec.image"},
		{"batch.volcano.sh/v1alpha1", "Job", "spec: {tasks: [{template: {spec: {containers: [{image: 'registry.example/app:1'}]}}}]}", "spec.tasks[0].template.spec.containers[0].image"},
		{"argoproj.io/v1alpha1", "AnalysisRun", "spec: {metrics: [{provider: {job: {spec: {template: {spec: {containers: [{image: 'registry.example/app:1'}]}}}}}}]}", "spec.metrics[0].provider.job.spec.template.spec.containers[0].image"},
		{"sandbox.fast.io/v1alpha2", "SandboxPool", "spec: {fastletTemplate: {spec: {containers: [{image: 'registry.example/app:1'}]}}}", "spec.fastletTemplate.spec.containers[0].image"},
		{"ax.io/v1alpha1", "Workspace", "spec: {profile: {image: 'registry.example/app:1'}}", "spec.profile.image"},
		{"serving.kserve.io/v1beta1", "InferenceService", "spec: {predictor: {sklearn: {image: 'registry.example/app:1'}}}", "spec.predictor.sklearn.image"},
		{"kubeflow.org/v1", "TFJob", "spec: {tfReplicaSpecs: {Worker: {template: {spec: {containers: [{image: 'registry.example/app:1'}]}}}}}", "spec.tfReplicaSpecs.Worker.template.spec.containers[0].image"},
		{"frameworkcontroller.microsoft.com/v1", "Framework", "spec: {taskRoles: [{task: {pod: {spec: {initContainers: [{image: 'registry.example/app:1'}]}}}}]}", "spec.taskRoles[0].task.pod.spec.initContainers[0].image"},
		{"frameworkcontroller.microsoft.com/v1", "Framework", "spec: {taskRoles: [{task: {pod: {spec: {containers: [{image: 'registry.example/app:1'}]}}}}]}", "spec.taskRoles[0].task.pod.spec.containers[0].image"},
		{"pkg.crossplane.io/v1beta1", "DeploymentRuntimeConfig", "spec: {deploymentTemplate: {spec: {template: {spec: {containers: [{image: 'registry.example/app:1'}]}}}}}", "spec.deploymentTemplate.spec.template.spec.containers[0].image"},
		{"leaderworkerset.x-k8s.io/v1", "LeaderWorkerSet", "spec: {leaderWorkerTemplate: {leaderTemplate: {spec: {containers: [{image: 'registry.example/app:1'}]}}}}", "spec.leaderWorkerTemplate.leaderTemplate.spec.containers[0].image"},
		{"leaderworkerset.x-k8s.io/v1", "LeaderWorkerSet", "spec: {leaderWorkerTemplate: {workerTemplate: {spec: {containers: [{image: 'registry.example/app:1'}]}}}}", "spec.leaderWorkerTemplate.workerTemplate.spec.containers[0].image"},
		{"agentgateway.dev/v1alpha1", "AgentgatewayParameters", "spec: {deployment: {spec: {template: {spec: {initContainers: [{image: 'registry.example/app:1'}]}}}}}", "spec.deployment.spec.template.spec.initContainers[0].image"},
		{"agentgateway.dev/v1alpha1", "AgentgatewayParameters", "spec: {deployment: {spec: {template: {spec: {containers: [{image: 'registry.example/app:1'}]}}}}}", "spec.deployment.spec.template.spec.containers[0].image"},
		{"mesh.agentmesh.ai/v1", "GovernedAgent", "spec: {sidecar: {image: 'registry.example/app:1'}}", "spec.sidecar.image"},
		{"actions.summerwind.dev/v1alpha1", "RunnerDeployment", "spec: {template: {spec: {image: 'registry.example/app:1'}}}", "spec.template.spec.image"},
		{"databases.spotahome.com/v1", "RedisFailover", "spec: {redis: {exporter: {image: 'registry.example/app:1'}}}", "spec.redis.exporter.image"},
		{"runway/v1", "RunwayService", "spec: {sidecars: [{image: 'registry.example/app:1'}]}", "spec.sidecars[0].image"},
		{"k3d.io/v1alpha4", "Simple", "image: 'registry.example/app:1'", "image"},
		{"k3d.io/v1alpha5", "Simple", "image: 'registry.example/app:1'", "image"},
		{"jib/v1alpha1", "BuildFile", "from: {image: 'registry.example/app:1'}", "from.image"},
		{"jobset.x-k8s.io/v1alpha2", "JobSet", "spec: {replicatedJobs: [{template: {spec: {template: {spec: {containers: [{image: 'registry.example/app:1'}]}}}}}]}", "spec.replicatedJobs[0].template.spec.template.spec.containers[0].image"},
		{"kubevirt.io/v1", "VirtualMachineInstance", "spec: {domain: {firmware: {kernelBoot: {container: {image: 'registry.example/app:1'}}}}}", "spec.domain.firmware.kernelBoot.container.image"},
		{"pool.kubevirt.io/v1beta1", "VirtualMachinePool", "spec: {virtualMachineTemplate: {spec: {template: {spec: {volumes: [{containerDisk: {image: 'registry.example/app:1'}}]}}}}}", "spec.virtualMachineTemplate.spec.template.spec.volumes[0].containerDisk.image"},
		{"kubevirt.io/v1", "VirtualMachineInstanceReplicaSet", "spec: {template: {spec: {volumes: [{containerDisk: {image: 'registry.example/app:1'}}]}}}", "spec.template.spec.volumes[0].containerDisk.image"},
		{"fairway/v1", "FairwayManifest", "spec: {image: 'registry.example/app:1'}", "spec.image"},
		{"flink.apache.org/v1beta1", "FlinkDeployment", "spec: {image: 'registry.example/app:1'}", "spec.image"},
		{"sparkoperator.k8s.io/v1beta1", "SparkApplication", "spec: {image: 'registry.example/app:1'}", "spec.image"},
		{"pkg.crossplane.io/v1", "ConfigurationRevision", "spec: {image: 'registry.example/app:1'}", "spec.image"},
		{"bench.opensandbox.io/v1alpha1", "BenchmarkProfile", "environment: {registry: {image: 'registry.example/app:1'}}", "environment.registry.image"},
		{"serving.knative.dev/v1alpha1", "Service", "spec: {runLatest: {configuration: {revisionTemplate: {spec: {container: {image: 'registry.example/app:1'}}}}}}", "spec.runLatest.configuration.revisionTemplate.spec.container.image"},
		{"monitoring.coreos.com/v1", "Prometheus", "spec: {containers: [{image: 'registry.example/app:1'}]}", "spec.containers[0].image"},
		{"mssql.microsoft.com/v1", "SqlServer", "spec: {sqlServerContainer: {image: 'registry.example/app:1'}}", "spec.sqlServerContainer.image"},
		{"postgresql.cnpg.io/v1", "Pooler", "spec: {pgbouncer: {image: 'registry.example/app:1'}}", "spec.pgbouncer.image"},
		{"databases.spotahome.com/v1", "RedisFailover", "spec: {redis: {image: 'registry.example/app:1'}}", "spec.redis.image"},
		{"databases.spotahome.com/v1", "RedisFailover", "spec: {sentinel: {image: 'registry.example/app:1'}}", "spec.sentinel.image"},
		{"opstrace.com/v1alpha1", "Tenant", "spec: {goui: {image: 'registry.example/app:1'}}", "spec.goui.image"},
		{"gateway.envoyproxy.io/v1alpha1", "EnvoyProxy", "spec: {provider: {kubernetes: {envoyDeployment: {patch: {value: {spec: {template: {spec: {containers: [{image: 'registry.example/app:1'}]}}}}}}}}}", "spec.provider.kubernetes.envoyDeployment.patch.value.spec.template.spec.containers[0].image"},
		{"couchbase.com/v2", "CouchbaseCluster", "spec: {image: 'registry.example/app:1'}", "spec.image"},
		{"couchbase.com/v2", "CouchbaseCluster", "spec: {monitoring: {prometheus: {image: 'registry.example/app:1'}}}", "spec.monitoring.prometheus.image"},
		{"couchbase.com/v2", "CouchbaseCluster", "spec: {backup: {image: 'registry.example/app:1'}}", "spec.backup.image"},
		{"data.packaging.carvel.dev/v1alpha1", "Package", "spec: {template: {spec: {fetch: [{imgpkgBundle: {image: 'registry.example/app:1'}}]}}}", "spec.template.spec.fetch[0].imgpkgBundle.image"},
		{"dataflow.argoproj.io/v1alpha1", "Pipeline", "spec: {steps: [{container: {image: 'registry.example/app:1'}}]}", "spec.steps[0].container.image"},
		{"dataflow.argoproj.io/v1alpha1", "Pipeline", "spec: {steps: [{git: {image: 'registry.example/app:1'}}]}", "spec.steps[0].git.image"},
		{"e2etest.grpc.io/v1", "LoadTest", "spec: {clients: [{run: [{image: 'registry.example/app:1'}]}]}", "spec.clients[0].run[0].image"},
		{"other.io/v1", "Simple", "image: ignored", ""},
		{"jib/v1alpha1", "BuildFile", "to: {image: ignored}", ""},
		{"kubevirt.io/v1", "VirtualMachineInstance", "spec: {volumes: [{rbd: {image: ignored}}]}", ""},
		{"v1", "Template", "parameters: []\nobjects: [{kind: Deployment, apiVersion: apps/v1, spec: {template: {spec: {containers: [{image: 'registry.example/app:1'}]}}}}]", "objects[0].spec.template.spec.containers[0].image"},
		{"other.io/v1", "PodList", "items: [{spec: {containers: [{image: wrong}]}}]", ""},
	} {
		got, err := (kubernetesParser{}).Analyze("resource.yaml", []byte("apiVersion: "+tc.api+"\nkind: "+tc.kind+"\n"+tc.fields+"\nstatus: {image: ignored}"))
		if err != nil {
			t.Fatal(err)
		}
		if tc.path == "" && len(got.Dependencies) == 0 {
			continue
		}
		if len(got.Dependencies) != 1 || got.Dependencies[0].SourceGroup != tc.path || got.Dependencies[0].Name != "registry.example/app" {
			t.Fatalf("%s: %+v", tc.kind, got)
		}
	}
}

func TestKubernetesKoImportPaths(t *testing.T) {
	result, err := (kubernetesParser{}).Analyze("pod.yaml", []byte(`apiVersion: v1
kind: Pod
spec:
  containers:
    - image: ko://
    - image: ko://example.org/...
    - image: ko://example.org/tool:tag
    - image: redis:7
`))
	if err != nil || len(result.Dependencies) != 1 || result.Dependencies[0].Raw != "redis:7" || result.Analysis.Extraction != ExtractionPartial {
		t.Fatal(result, err)
	}
}

func TestKubeVelaWorkloadsAndPresets(t *testing.T) {
	result, err := (kubernetesParser{}).Analyze("app.yaml", []byte(`apiVersion: core.oam.dev/v1beta1
kind: Application
spec:
  components:
    - type: daemon
      properties: {image: nginx:1}
      traits:
        - {type: nocalhost, properties: {image: go}}
        - {type: nocalhost, properties: {image: python}}
        - {type: nocalhost, properties: {image: java}}
        - {type: nocalhost, properties: {image: ruby}}
        - {type: nocalhost, properties: {image: node}}
    - type: statefulset
      properties: {image: postgres:16}
    - type: k8s-objects
      properties:
        objects:
          - {apiVersion: example.org/v1, kind: Pod, spec: {containers: [{image: wrong}]}}
          - apiVersion: core.oam.dev/v1beta1
            kind: Application
            spec: {components: [{type: worker, properties: {image: wrong}}]}
`))
	if err != nil || len(result.Dependencies) != 2 || result.Analysis.Extraction != ExtractionComplete {
		t.Fatal(result, err)
	}
	for _, d := range result.Dependencies {
		if d.Raw != "nginx:1" && d.Raw != "postgres:16" {
			t.Fatal(d)
		}
	}
}

func TestOLMConfigMapCatalog(t *testing.T) {
	const header = "apiVersion: v1\nkind: ConfigMap\ndata:\n  clusterServiceVersions: |\n"
	const entry = `    - apiVersion: operators.coreos.com/v1alpha1
      kind: ClusterServiceVersion
      spec: {relatedImages: [{image: example.org/helper:3}]}
`
	for _, tc := range []struct {
		body  string
		count int
	}{
		{entry, 1},
		{entry + "    ---\n    []\n", 0},
		{entry + "    - [\n", 0},
		{"    - {kind: ClusterServiceVersion, apiVersion: other/v1, spec: {relatedImages: [{image: wrong}]}}", 0},
		{"    - {kind: Pod, apiVersion: v1, metadata: {name: ClusterServiceVersion}, spec: {containers: [{image: wrong}]}}", 0},
	} {
		got, err := (kubernetesParser{}).Analyze("catalog.yaml", []byte(header+tc.body))
		if err != nil || len(got.Dependencies) != tc.count {
			t.Fatal(tc, got, err)
		}
	}
}

func TestOpenShiftKindParameter(t *testing.T) {
	for _, tc := range []struct {
		params, api string
		count       int
	}{
		{"name: TYPE", "apps/v1", 1},
		{"name: TYPE", "batch/v1", 1},
		{"name: OTHER", "apps/v1", 0},
		{"name: TYPE, value: Other", "apps/v1", 0},
		{"name: TYPE, generate: expression", "apps/v1", 0},
		{"name: TYPE", "other/v1", 0},
	} {
		doc := "apiVersion: template.openshift.io/v1\nkind: Template\nparameters: [{" + tc.params + "}]\nobjects:\n- apiVersion: " + tc.api + `
  kind: "${TYPE}"
  spec: {template: {spec: {containers: [{image: example.org/api:4}]}}}
`
		got, err := (kubernetesParser{}).Analyze("app.yaml", []byte(doc))
		if err != nil || len(got.Dependencies) != tc.count {
			t.Fatal(tc, got, err)
		}
	}
}

func TestKubernetesVariableTags(t *testing.T) {
	const repo = "localhost:5000/team/app"
	for _, tag := range []string{"$VERSION", "${VERSION}", "v{{ version }}", "{version}", "[YOUR-VERSION]", "release-${TAG}-alpine", "{{ .Values.tag }}", "{{ $cfg.image.tag }}", "{{ .AppVersion }}"} {
		raw := repo + ":" + tag
		var images workloadImages
		images.addReference(raw, "spec.image", ScopeRuntime)
		if len(images.dependencies) != 1 || len(images.incomplete) != 1 {
			t.Fatal(raw, images)
		}
		d := images.dependencies[0]
		if d.Name != repo || d.Raw != raw || d.Version != "" || d.Scope != ScopeRuntime {
			t.Fatal(d)
		}
	}
	for _, raw := range []string{"${HOST}/app:$TAG", "host:$PORT/app", "repo:1:$TAG", "repo@sha256:$TAG", "repo:$TAG@sha256:abc", "repo:{{ .Values..tag }}", "repo:{{ .Values.tag | quote }}", "{{ .Values.repo }}:{{ .Values.tag }}", "repo:{{ version | quote }}", "repo:{{tag}", "repo:$", "repo:$TAG/$OTHER", "repo:{{}}", "repo:${TAG:-latest}", "repo:TEMPLATE$", "repo:TEMPLATE$tail", "repo:---$TAG", "repo:{{tag}}:suffix"} {
		if d, ok := incompleteWorkloadImage(raw); ok {
			t.Fatal(raw, d)
		}
	}
}

func TestKubernetesIncompleteImageSelectors(t *testing.T) {
	const repo = "localhost:5000/team/app"
	for _, suffix := range []string{":<IMAGE_TAG>", ":<LATEST TAGGED RELEASE>", "@sha256:REPLACED_BY_RELEASE", "@sha256:abc", ":1.2@sha256:123456"} {
		var images workloadImages
		images.addReference(repo+suffix, "spec.image", ScopeRuntime)
		if len(images.dependencies) != 1 || len(images.incomplete) != 1 {
			t.Fatal(suffix, images)
		}
		d := images.dependencies[0]
		if d.Name != repo || d.Raw != repo+suffix || d.Version != "" || d.Attributes["digest"] != "" || d.OriginKind != OriginRegistry {
			t.Fatal(d)
		}
	}
	for _, raw := range []string{"repo@sha256:", "repo@sha256:not-hex", "repo@sha256:abc@sha256:123", "repo@sha256:REPLACEMENT", "$HOST/repo@sha256:123", "repo:bad!@sha256:abc", "registry:5000/repo:<tag", "repo:<a/b>", "repo:< >", "repo:<>", "repo:1:<tag>"} {
		var images workloadImages
		images.addReference(raw, "spec.image", ScopeRuntime)
		if len(images.dependencies) != 0 || len(images.incomplete) != 1 {
			t.Fatal(raw, images)
		}
	}
}

func TestKubernetesVelaDeploymentImage(t *testing.T) {
	const output = "output: {spec: {template: {spec: {containers: [{image: parameter.image}]}}}}"
	for _, tc := range []struct {
		cue  string
		want bool
	}{
		{output, true},
		{"output: apps.#Deployment\n" + output, true},
		{"output: {\napiVersion: \"apps/v1\"\nkind: \"Deployment\"\n}\n" + output, true},
		{"output: apps.#Service\n" + output, false},
		{"output: {\napiVersion: \"apps/v1\"\nkind: \"Service\"\n}\n" + output, false},
		{output + "\n" + output, false},
		{"// " + output, false},
		{"/*\n" + output + "\n*/", false},
		{strings.Replace(output, "parameter.image", "parameter.imageName", 1), false},
		{strings.Replace(output, "parameter.image", "parameter.image + tag", 1), false},
		{strings.Replace(output, "containers", "annotations", 1), false},
	} {
		doc := map[string]any{"spec": map[string]any{
			"workload":  map[string]any{"definition": map[string]any{"apiVersion": "apps/v1", "kind": "Deployment"}},
			"schematic": map[string]any{"cue": map[string]any{"template": tc.cue}},
		}}
		if got := velaWorkloadImage(doc); got != tc.want {
			t.Errorf("%q got %v", tc.cue, got)
		}
	}
}

func TestKubernetesArgoAndChainsawFields(t *testing.T) {
	for _, tc := range []struct {
		api, kind, body string
		count           int
	}{
		{"v1", "ConfigMap", "data: {sidecar.container: 'image: ignored', artifactDrivers: '- image: ignored'}", 0},
		{"v1", "ConfigMap", "metadata: {name: workflow-controller-configmap}\ndata:\n  artifactDrivers: |\n    - image: ignored\n    ---\n    - image: ignored", 0},
		{"argoproj.io/v1alpha1", "Workflow", "metadata: {labels: {app: unused}}\nspec: {templates: [{container: {image: '{{workflow.labels.missing}}'}}]}", 0},
		{"argoproj.io/v1alpha1", "WorkflowTemplate", "metadata: {labels: {app: unused}}\nspec: {templates: [{container: {image: '{{workflow.labels.app}}'}}]}", 0},
		{"chainsaw.kyverno.io/v1alpha1", "Test", "spec: {steps: [{try: [{apply: {resource: {kind: Deployment, apiVersion: apps/v1, spec: {template: {spec: {containers: [{image: alpine}]}}}}}}]}]}", 1},
		{"chainsaw.kyverno.io/v1alpha1", "Test", "spec: {steps: [{try: [{create: {resource: {kind: Pod, apiVersion: other/v1, spec: {containers: [{image: ignored}]}}}}]}]}", 0},
	} {
		got, err := (kubernetesParser{}).Analyze("case.yaml", []byte("apiVersion: "+tc.api+"\nkind: "+tc.kind+"\n"+tc.body))
		if err != nil || len(got.Dependencies) != tc.count {
			t.Fatalf("%s: %+v %v", tc.body, got, err)
		}
		if tc.count == 1 && got.Dependencies[0].Scope != ScopeTest {
			t.Fatal(got)
		}
	}
}

func TestKubernetesConditionalHeaders(t *testing.T) {
	const body = "kind: CronJob\nspec: {jobTemplate: {spec: {template: {spec: {containers: [{image: wrong}]}}}}}\n"
	for _, prefix := range []string{
		"{{ if .flag }}\napiVersion: batch/v1\n{{ else }}\napiVersion: other/v1\n{{ end }}\n",
		"{{ if .flag }}\napiVersion: batch/v1\napiVersion: batch/v1beta1\n{{ end }}\n",
		"{{/*\napiVersion: batch/v1\n",
		"{{/*\n*/}}extra\napiVersion: batch/v1\n",
	} {
		result, err := (kubernetesParser{}).Analyze("templates/job.yaml", []byte(prefix+body))
		if err != nil || result.Recognized {
			t.Fatal(prefix, result, err)
		}
	}
}

func TestKubernetesIstioAutoImage(t *testing.T) {
	result, err := (kubernetesParser{}).Analyze("proxy.yaml", []byte(`apiVersion: v1
kind: Pod
spec:
  containers:
    - {name: istio-proxy, image: auto}
    - {name: app, image: auto}
    - {name: istio-proxy, image: 'auto:1'}
`))
	if err != nil || len(result.Dependencies) != 2 || result.Analysis.Extraction != ExtractionPartial {
		t.Fatal(result, err)
	}
	for _, d := range result.Dependencies {
		if d.SourceGroup == "spec.containers[0].image" || d.Name != "auto" {
			t.Fatal(d)
		}
	}
}

func TestKubernetesTemplateWorkloadKinds(t *testing.T) {
	const body = `spec:
  template:
    spec:
      containers:
      - image: example/app:2
`
	const header = "apiVersion: apps/v1\n"
	const choice = "{{ if .stateful }}\nkind: StatefulSet\n{{ else }}\nkind: Deployment\n{{ end }}\n"
	const fallback = "kind: {{ .Values.kind | default \"Deployment\" }}\n"
	for _, prefix := range []string{header + fallback, header + choice} {
		got, err := (kubernetesParser{}).Analyze("templates/app.yaml", []byte(prefix+body))
		if err != nil || len(got.Dependencies) != 1 || got.Dependencies[0].Name != "example/app" || got.Dependencies[0].Version != "2" {
			t.Fatal(prefix, got, err)
		}
	}
	for _, input := range []string{
		"apiVersion: other/v1\n" + fallback + body,
		header + strings.Replace(fallback, "Deployment", "Other", 1) + body,
		header + strings.Replace(choice, "StatefulSet", "Job", 1) + body,
		header + strings.Replace(choice, "{{ else }}", "", 1) + body,
		header + choice + "kind: Other\n" + body,
		header + fallback + strings.Replace(body, "image: example/app:2", "image: {{ .Image }}\n        image: example/app:2", 1),
	} {
		got, err := (kubernetesParser{}).Analyze("templates/app.yaml", []byte(input))
		if err != nil || got.Recognized {
			t.Fatal(input, got, err)
		}
	}
}

func TestKubernetesVelaExplicitWorkload(t *testing.T) {
	const cue = `output: {
 apiVersion: "apps.kruise.io/v1alpha1"
 kind: "CloneSet"
 metadata: {name: context.name}
 spec: {template: {spec: containers: [{
  env: [{name: "PORT", value: "80"}]
  image: parameter.image
 }]}}
}`
	for _, tc := range []struct {
		from, to string
		want     bool
	}{
		{"", "", true},
		{"CloneSet", "Deployment", false},
		{"apps.kruise.io/v1alpha1", "apps/v1", false},
		{"image: parameter.image", "// image: parameter.image", false},
		{"image: parameter.image", "notes: {image: parameter.image}", false},
		{"image: parameter.image", "image: parameter.image, image: other", false},
		{"image: parameter.image", "image: parameter.image + tag", false},
		{"containers: [{", "containers: [{name: context.name}, {", false},
		{"template:", "other:", false},
		{"output:", "outputs:", false},
		{"env: [", "env: (", false},
	} {
		doc := map[string]any{"spec": map[string]any{
			"workload":  map[string]any{"definition": map[string]any{"apiVersion": "apps.kruise.io/v1alpha1", "kind": "CloneSet"}},
			"schematic": map[string]any{"cue": map[string]any{"template": strings.Replace(cue, tc.from, tc.to, 1)}},
		}}
		if got := velaWorkloadImage(doc); got != tc.want {
			t.Errorf("%q => %q got %v", tc.from, tc.to, got)
		}
	}
}

func TestKubernetesVelaTraitImages(t *testing.T) {
	const cue = `outputs: {helper: {apiVersion: "v1", kind: "Pod", spec: containers: [{image: "alpine:3"}]}}`
	for _, tc := range []struct {
		from, to string
		want     int
	}{
		{"", "", 1},
		{"outputs:", "notes:", 0},
		{"containers:", "labels:", 0},
		{"Pod", "Service", 0},
		{"v1", "v2", 0},
		{`"alpine:3"`, "parameter.image", 0},
		{`"alpine:3"`, "string", 0},
		{`"alpine:3"`, `"alpine:" + parameter.tag + extra`, 0},
		{`"alpine:3"`, `"alpine:3", image: "redis:7"`, 0},
		{"helper:", "helper: {}, helper:", 0},
	} {
		body := "apiVersion: core.oam.dev/v1beta1\nkind: TraitDefinition\nspec:\n  schematic:\n    cue:\n      template: |\n        " + strings.Replace(cue, tc.from, tc.to, 1) + "\n"
		got, err := (kubernetesParser{}).Analyze("trait.yaml", []byte(body))
		if err != nil || len(got.Dependencies) != tc.want || got.Recognized != (tc.want > 0) {
			t.Fatal(body, got, err)
		}
		if tc.want > 0 && got.Dependencies[0].SourceGroup != "spec.schematic.cue.template.outputs.helper.spec.containers[0].image" {
			t.Fatal(got)
		}
	}
}

func TestKubernetesVelaDevPreset(t *testing.T) {
	const body = `apiVersion: core.oam.dev/v1beta1
kind: TraitDefinition
spec:
  schematic:
    cue:
      template: |
        import "encoding/json"
        patch: metadata: annotations: {
          "dev.nocalhost": json.Marshal({
            containers: [{dev: {
              if parameter.image == "go" {
                image: "example.org/dev:2"
              }
            }}]
          })
        }
`
	for _, tc := range []struct {
		from, to string
		want     int
	}{
		{"", "", 1},
		{"dev.nocalhost", "other", 0},
		{"encoding/json", "other", 0},
		{"json.Marshal", "other.Marshal", 0},
		{"parameter.image", "parameter.name", 0},
		{"==", "!=", 0},
		{`"go"`, `"unknown"`, 0},
	} {
		got, err := (kubernetesParser{}).Analyze("trait.yaml", []byte(strings.Replace(body, tc.from, tc.to, 1)))
		if err != nil || len(got.Dependencies) != tc.want {
			t.Fatal(tc, got, err)
		}
		if tc.want == 1 && (got.Dependencies[0].Scope != ScopeDevelopment || got.Dependencies[0].Name != "example.org/dev") {
			t.Fatal(got)
		}
	}
}

func TestKubernetesVelaWorkflowSteps(t *testing.T) {
	const body = `apiVersion: core.oam.dev/v1beta1
kind: WorkflowStepDefinition
spec:
  schematic:
    cue:
      template: |
        import ("vela/op")
        build: op.#Task & {steps: [{image: "example.org/tool:1"}]}
`
	for _, tc := range []struct{ from, to string }{
		{"vela/op", "other/op"},
		{"WorkflowStepDefinition", "TraitDefinition"},
		{"#Task", "#Load"},
		{"steps", "notes"},
		{`"example.org/tool:1"`, `"example.org/tool:\(parameter.tag)"`},
		{`"example.org/tool:1"`, "parameter.name"},
		{"build:", `script: """
        build:`},
	} {
		got, err := (kubernetesParser{}).Analyze("step.yaml", []byte(strings.Replace(body, tc.from, tc.to, 1)))
		if err != nil || got.Recognized {
			t.Fatal(tc, got, err)
		}
	}
}

func TestKubernetesSparkWrapper(t *testing.T) {
	const body = `spark:
  apiVersion: sparkoperator.k8s.io/v1beta1
  kind: SparkApplication
  spec: {image: spark:3}
kubernetes: {image: ignored:1}
`
	for _, tc := range []struct {
		from, to string
		want     bool
	}{
		{"", "", true},
		{"sparkoperator.k8s.io", "other", false},
		{"SparkApplication", "Pod", false},
		{"spark:", "other:", false},
		{"kubernetes:", "notes:", false},
		{"kubernetes:", "extra: {}\nkubernetes:", false},
		{"{image: ignored:1}", "[]", false},
	} {
		got, err := (kubernetesParser{}).Analyze("app.yaml", []byte(strings.Replace(body, tc.from, tc.to, 1)))
		if err != nil || got.Recognized != tc.want || (tc.want && (len(got.Dependencies) != 1 || got.Dependencies[0].Name != "spark")) {
			t.Fatal(tc, got, err)
		}
	}
}

func TestKubernetesHelmFlowMappings(t *testing.T) {
	const body = `apiVersion: apps/v1
kind: Deployment
spec:
  selector: {matchLabels: {app: {{ .Release.Name }}-worker}}
  template:
    spec:
      containers:
      - image: {{ .Values.image | quote }}
`
	for _, tc := range []struct {
		from, to string
		want     bool
	}{
		{"", "", true},
		{"-worker}}", "-worker}}}", false},
		{"-worker}}", "-worker}", false},
		{"{{ .Release.Name }}", "{{ .Release.Name", false},
		{"{{ .Values.image | quote }}", "example.org/app:3", true},
	} {
		got, err := (kubernetesParser{}).Analyze("templates/worker.yaml", []byte(strings.Replace(body, tc.from, tc.to, 1)))
		if err != nil || got.Recognized != tc.want {
			t.Fatal(tc, got, err)
		}
		if tc.to == "example.org/app:3" {
			if len(got.Dependencies) != 1 || got.Dependencies[0].Raw != tc.to {
				t.Fatal(got)
			}
		} else if len(got.Dependencies) != 0 {
			t.Fatal(got)
		}
	}
}
