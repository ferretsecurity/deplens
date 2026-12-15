package analyze

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/distribution/reference"
	"go.yaml.in/yaml/v4"
	"golang.org/x/mod/module"
)

type kubernetesConfig struct{}
type kubernetesParser struct{ vela *velaDefinitions }

func newKubernetesParser(kubernetesConfig) (sourceAnalyzer, error) {
	return kubernetesParser{}, nil
}

func (parser kubernetesParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	if (!bytes.Contains(content, []byte("image")) && !bytes.Contains(content, []byte("pkg.crossplane.io/")) && !bytes.Contains(content, []byte("oci://"))) ||
		(!bytes.Contains(content, []byte("apiVersion")) && !bytes.Contains(content, []byte("v1alpha1"))) {
		return sourceAnalyzerResult{}, nil
	}
	images := workloadImages{vela: parser.vela, file: path}
	if strings.EqualFold(filepath.Ext(path), ".json") {
		var root map[string]any
		if err := json.Unmarshal(content, &root); err != nil {
			return sourceAnalyzerResult{}, nil
		}
		images.addDocument(root)
	} else {
		decoder := yaml.NewDecoder(bytes.NewReader(content))
		for {
			var document any
			err := decoder.Decode(&document)
			if err == io.EOF {
				break
			}
			if err != nil {
				if len(images.dependencies) == 0 && len(images.incomplete) == 0 {
					images = templateWorkloadImages(path, content)
				} else {
					images.incomplete = append(images.incomplete, fmt.Sprintf("parse %q: %v", path, err))
				}
				break
			}
			root, _ := asStringMap(document)
			images.addDocument(root)
		}
	}
	if len(images.dependencies) == 0 && len(images.incomplete) == 0 {
		return sourceAnalyzerResult{}, nil
	}
	sortDependencyReferences(images.dependencies)
	return semanticAnalyzerResult(images.dependencies, images.incomplete), nil
}

func (images *workloadImages) addDocument(root map[string]any) {
	images.addEmbeddedImages(root)
	var field string
	switch {
	case root["apiVersion"] == "v1alpha1":
		images.addTalosComponent(root)
		return
	case root["version"] == "v1alpha1" && root["apiVersion"] == nil && root["kind"] == nil:
		machine, _ := asStringMap(root["machine"])
		cluster, ok := asStringMap(root["cluster"])
		if !ok || (machine["type"] != "controlplane" && machine["type"] != "worker") {
			return
		}
		images.add(machine["install"], "machine.install")
		images.add(machine["kubelet"], "machine.kubelet")
		for _, field := range []string{"apiServer", "controllerManager", "proxy", "scheduler", "etcd", "coreDNS"} {
			images.add(cluster[field], "cluster."+field)
		}
		return
	case len(root) == 2 && root["spark"] != nil && root["kubernetes"] != nil:
		// Airflow SparkKubernetesOperator wraps a SparkApplication alongside
		// Kubernetes scheduling options. Only inspect the nested Spark resource.
		spark, _ := asStringMap(root["spark"])
		if _, ok := asStringMap(root["kubernetes"]); ok && spark["kind"] == "SparkApplication" {
			images.addWorkload(spark, "spark.")
		}
		return
	case len(root) == 1 && root["resources"] != nil:
		field = "resources"
	case root["calls"] != nil && root["outputs"] != nil && root["output"] != nil &&
		(len(root) == 3 || len(root) == 4 && root["traits"] != nil):
		// KubeVela renders the primary workload under output.
		for _, raw := range root {
			if _, ok := asStringMap(raw); !ok {
				return
			}
		}
		output, _ := asStringMap(root["output"])
		images.addWorkload(output, "output.")
		return
	case root["kind"] == "List" && root["apiVersion"] == "v1":
		field = "items"
	case root["kind"] == "Template" && (root["apiVersion"] == "template.openshift.io/v1" || (root["apiVersion"] == "v1" && root["parameters"] != nil)):
		field = "objects"
	default:
		images.addWorkload(root, "")
		return
	}
	items, _ := root[field].([]any)
	for i, item := range items {
		workload, _ := asStringMap(item)
		prefix := fmt.Sprintf("%s[%d].", field, i)
		if field == "objects" {
			images.addParameterizedPod(root, workload, prefix)
		}
		if workload["apiVersion"] == "v1" && workload["kind"] == "ConfigMap" {
			images.addOLMCatalog(workload, prefix)
		}
		images.addWorkload(workload, prefix)
	}
}

var openShiftKindParameter = regexp.MustCompile(`^\$\{([A-Za-z_][A-Za-z0-9_]*)\}$`)

// A template can leave the workload kind open while specifying a concrete pod template.
func (images *workloadImages) addParameterizedPod(template, object map[string]any, prefix string) {
	kind, _ := object["kind"].(string)
	match := openShiftKindParameter.FindStringSubmatch(kind)
	if match == nil {
		return
	}
	for _, raw := range workloadItems(template["parameters"]) {
		param, _ := asStringMap(raw)
		if param["name"] != match[1] {
			continue
		}
		if param["value"] != nil && param["value"] != "" || param["generate"] != nil {
			return
		}
		switch object["apiVersion"] {
		case "apps/v1":
			images.addPodSpec(object, prefix, "spec.template.spec")
		case "batch/v1":
			if workloadMap(object, "spec")["jobTemplate"] != nil {
				images.addPodSpec(object, prefix, "spec.jobTemplate.spec.template.spec")
			} else {
				images.addPodSpec(object, prefix, "spec.template.spec")
			}
		}
		return
	}
}

func (images *workloadImages) addTalosComponent(root map[string]any) {
	switch root["kind"] {
	case "KubeletConfig", "KubeAPIServerConfig", "KubeControllerManagerConfig", "KubeProxyConfig",
		"KubeSchedulerConfig", "EtcdMemberConfig", "KubeCoreDNSConfig":
		images.add(root, "")
	case "UnattendedInstallConfig":
		images.add(root["installer"], "installer")
	case "KubeStaticPodConfig":
		pod, _ := asStringMap(root["pod"])
		if pod["apiVersion"] == "v1" && pod["kind"] == "Pod" {
			images.addPodSpec(pod, "pod.", "spec")
		}
	}
}

func (images *workloadImages) addWorkload(root map[string]any, prefix string) {
	kind, _ := root["kind"].(string)
	api, _ := root["apiVersion"].(string)
	var path string
	switch {
	case kind == "WasmPlugin" && api == "extensions.higress.io/v1alpha1",
		kind == "OCIRepository" && (api == "source.toolkit.fluxcd.io/v1" || api == "source.toolkit.fluxcd.io/v1beta2"):
		url, _ := workloadMap(root, "spec")["url"].(string)
		if ref, ok := strings.CutPrefix(url, "oci://"); ok && strings.Contains(ref, "/") {
			images.addReference(ref, prefix+"spec.url", ScopeRuntime)
		}
		return
	case kind == "Cluster" && api == "postgresql.cnpg.io/v1":
		if image, ok := workloadMap(root, "spec")["imageName"]; ok {
			images.addReference(image, prefix+"spec.imageName", ScopeRuntime)
		}
		return
	case kind == "PodList" && api == "v1":
		for i, item := range workloadItems(root["items"]) {
			pod, _ := asStringMap(item)
			if (pod["kind"] == nil || pod["kind"] == "Pod") && (pod["apiVersion"] == nil || pod["apiVersion"] == "v1") {
				images.addPodSpec(pod, fmt.Sprintf("%sitems[%d].", prefix, i), "spec")
			}
		}
		return
	case kind == "Blueprint" && api == "cr.kanister.io/v1alpha1":
		actions, _ := asStringMap(root["actions"])
		for _, name := range slices.Sorted(maps.Keys(actions)) {
			action, _ := asStringMap(actions[name])
			for i, raw := range workloadItems(action["phases"]) {
				phase, _ := asStringMap(raw)
				if phase["func"] == "KubeTask" {
					images.add(phase["args"], fmt.Sprintf("%sactions.%s.phases[%d].args", prefix, name, i))
				}
			}
		}
		return
	case kind == "ClickHouseInstallation" && api == "clickhouse.altinity.com/v1",
		kind == "ClickHouseKeeperInstallation" && api == "clickhouse-keeper.altinity.com/v1":
		for i, cluster := range workloadItems(workloadMap(root, "spec.configuration")["clusters"]) {
			for j, shard := range workloadItems(workloadMap(cluster, "layout")["shards"]) {
				replicaSet, _ := asStringMap(shard)
				for k, replica := range workloadItems(replicaSet["replicas"]) {
					base := fmt.Sprintf("%sspec.configuration.clusters[%d].layout.shards[%d].replicas[%d].", prefix, i, j, k)
					images.addPodSpec(replica, base, "template.spec")
				}
			}
		}
		return
	case kind == "LLMInferenceService" && api == "serving.kserve.io/v1alpha2":
		path = "spec.template"
	case kind == "Job" && api == "run.googleapis.com/v1":
		path = "spec.template.spec.template.spec"
	case kind == "WorkerPool" && api == "run.googleapis.com/v1":
		path = "spec.template.spec"
	case kind == "SandboxPool" && api == "sandbox.fast.io/v1alpha2":
		path = "spec.fastletTemplate.spec"
	case kind == "DeploymentRuntimeConfig" && api == "pkg.crossplane.io/v1beta1":
		path = "spec.deploymentTemplate.spec.template.spec"
	case kind == "AgentgatewayParameters" && api == "agentgateway.dev/v1alpha1":
		path = "spec.deployment.spec.template.spec"
	case kind == "LeaderWorkerSet" && api == "leaderworkerset.x-k8s.io/v1":
		images.addPodSpec(root, prefix, "spec.leaderWorkerTemplate.leaderTemplate.spec")
		path = "spec.leaderWorkerTemplate.workerTemplate.spec"
	case kind == "TFJob" && api == "kubeflow.org/v1":
		replicas := workloadMap(root, "spec.tfReplicaSpecs")
		for _, name := range slices.Sorted(maps.Keys(replicas)) {
			images.addPodSpec(replicas[name], prefix+"spec.tfReplicaSpecs."+name+".", "template.spec")
		}
		return
	case kind == "ProxyClass" && api == "tailscale.com/v1alpha1":
		for _, field := range []string{"spec.statefulSet.pod.tailscaleContainer", "spec.statefulSet.pod.tailscaleInitContainer"} {
			images.add(workloadMap(root, field), prefix+field)
		}
		return
	case kind == "Workspace" && api == "ax.io/v1alpha1":
		images.add(workloadMap(root, "spec.profile"), prefix+"spec.profile")
		return
	case kind == "RunnerDeployment" && api == "actions.summerwind.dev/v1alpha1":
		images.add(workloadMap(root, "spec.template.spec"), prefix+"spec.template.spec")
		return
	case kind == "Simple" && (api == "k3d.io/v1alpha4" || api == "k3d.io/v1alpha5"):
		if image, ok := root["image"]; ok {
			images.addReference(image, prefix+"image", ScopeRuntime)
		}
		return
	case kind == "BuildFile" && api == "jib/v1alpha1":
		images.addScoped(root["from"], prefix+"from", ScopeBuild)
		return
	case kind == "JobSet" && api == "jobset.x-k8s.io/v1alpha2":
		images.addPodTemplates(root, prefix, "replicatedJobs", "template.spec.template.spec")
		return
	case kind == "EnvoyProxy" && api == "gateway.envoyproxy.io/v1alpha1":
		path = "spec.provider.kubernetes.envoyDeployment.patch.value.spec.template.spec"
	case kind == "RedisFailover" && api == "databases.spotahome.com/v1":
		images.addImageFields(root, prefix, "spec.redis", "spec.redis.exporter", "spec.sentinel")
		return
	case kind == "CouchbaseCluster" && api == "couchbase.com/v2":
		images.addImageFields(root, prefix, "spec", "spec.monitoring.prometheus", "spec.backup")
		return
	case kind == "Service" && api == "serving.knative.dev/v1alpha1":
		images.addImageFields(root, prefix, "spec.runLatest.configuration.revisionTemplate.spec.container")
		return
	case kind == "BenchmarkProfile" && api == "bench.opensandbox.io/v1alpha1":
		images.addImageFields(root, prefix, "environment.registry")
		return
	case kind == "SqlServer" && api == "mssql.microsoft.com/v1":
		images.addImageFields(root, prefix, "spec.sqlServerContainer")
		return
	case kind == "Pooler" && api == "postgresql.cnpg.io/v1":
		images.addImageFields(root, prefix, "spec.pgbouncer")
		return
	case kind == "Tenant" && api == "opstrace.com/v1alpha1":
		images.addImageFields(root, prefix, "spec.goui")
		return
	case kind == "Package" && api == "data.packaging.carvel.dev/v1alpha1":
		for i, item := range workloadItems(workloadMap(root, "spec.template.spec")["fetch"]) {
			images.addImageFields(item, fmt.Sprintf("%sspec.template.spec.fetch[%d].", prefix, i), "imgpkgBundle")
		}
		return
	case kind == "Pipeline" && api == "dataflow.argoproj.io/v1alpha1":
		for i, item := range workloadItems(workloadMap(root, "spec")["steps"]) {
			images.addImageFields(item, fmt.Sprintf("%sspec.steps[%d].", prefix, i), "container", "git")
		}
		return
	case kind == "LoadTest" && api == "e2etest.grpc.io/v1":
		for i, item := range workloadItems(workloadMap(root, "spec")["clients"]) {
			client, _ := asStringMap(item)
			images.addList(client["run"], fmt.Sprintf("%sspec.clients[%d].run", prefix, i))
		}
		return
	case kind == "TraefikProxy" && api == "gateway.traefik.io/v1alpha1":
		images.add(workloadMap(root, "spec.deployment"), prefix+"spec.deployment")
		return
	case kind == "OBCluster" && api == "oceanbase.oceanbase.com/v1alpha1":
		images.addImageFields(root, prefix, "spec.observer", "spec.monitor")
		return
	case kind == "RunwayService" && api == "runway/v1":
		images.addList(workloadMap(root, "spec")["sidecars"], prefix+"spec.sidecars")
		return
	case kind == "InferenceService" && api == "serving.kserve.io/v1beta1":
		images.add(workloadMap(root, "spec.predictor.sklearn"), prefix+"spec.predictor.sklearn")
		for _, role := range []string{"predictor", "transformer", "explainer"} {
			images.addPodSpec(root, prefix, "spec."+role)
		}
		return
	case kind == "Milvus" && api == "milvus.io/v1beta1", kind == "MilvusCluster" && api == "milvus.io/v1alpha1":
		images.add(workloadMap(root, "spec.components"), prefix+"spec.components")
		return
	case kind == "Template" && api == "zeabur.com/v1":
		for i, item := range workloadItems(workloadMap(root, "spec")["services"]) {
			images.add(workloadMap(item, "spec.source"), fmt.Sprintf("%sspec.services[%d].spec.source", prefix, i))
		}
		return
	case kind == "Workflow" && api == "chaos-mesh.org/v1alpha1":
		for i, item := range workloadItems(workloadMap(root, "spec")["templates"]) {
			images.add(workloadMap(item, "task.container"), fmt.Sprintf("%sspec.templates[%d].task.container", prefix, i))
		}
		return
	case kind == "Provider" && (api == "pkg.crossplane.io/v1" || api == "pkg.crossplane.io/v1alpha1"):
		spec, _ := asStringMap(root["spec"])
		if pkg, ok := spec["package"]; ok {
			images.addReference(pkg, prefix+"spec.package", ScopeRuntime)
		}
		return
	case (kind == "ClusterImageCatalog" || kind == "ImageCatalog") && api == "postgresql.cnpg.io/v1",
		kind == "ImageSet" && api == "operator.tigera.io/v1":
		spec, _ := asStringMap(root["spec"])
		images.addList(spec["images"], prefix+"spec.images")
		if api == "postgresql.cnpg.io/v1" {
			images.addList(spec["componentImages"], prefix+"spec.componentImages")
		}
		return
	case kind == "Experiment" && api == "argoproj.io/v1alpha1":
		images.addPodTemplates(root, prefix, "templates", "template.spec")
		return
	case kind == "AnalysisRun" && api == "argoproj.io/v1alpha1":
		images.addPodTemplates(root, prefix, "metrics", "provider.job.spec.template.spec")
		return
	case kind == "MLService" && api == "mlplatform.volcengine.com/v1":
		images.addPodTemplates(root, prefix, "roles", "template.spec.template.spec")
		return
	case kind == "Framework" && api == "frameworkcontroller.microsoft.com/v1":
		images.addPodTemplates(root, prefix, "taskRoles", "task.pod.spec")
		return
	case kind == "Job" && api == "batch.volcano.sh/v1alpha1":
		images.addPodTemplates(root, prefix, "tasks", "template.spec")
		return
	case kind == "ScaledJob" && api == "keda.sh/v1alpha1":
		path = "spec.jobTargetRef.template.spec"
	case kind == "SidecarSet" && api == "apps.kruise.io/v1alpha1":
		path = "spec"
	case kind == "StrimziPodSet" && api == "core.strimzi.io/v1":
		spec, _ := asStringMap(root["spec"])
		pods, _ := spec["pods"].([]any)
		for i, pod := range pods {
			images.addPodSpec(pod, fmt.Sprintf("%sspec.pods[%d].", prefix, i), "spec")
		}
		return
	case kind == "Environment" && api == "fission.io/v1":
		for _, field := range []string{"spec.runtime", "spec.builder"} {
			images.add(workloadMap(root, field), prefix+field)
			images.addPodSpec(root, prefix, field+".podspec")
		}
		return
	case kind == "DevWorkspace" && api == "workspace.devfile.io/v1alpha2":
		template := workloadMap(root, "spec.template")
		components, _ := template["components"].([]any)
		for i, raw := range components {
			component, _ := asStringMap(raw)
			images.add(component["container"], fmt.Sprintf("%sspec.template.components[%d].container", prefix, i))
		}
		return
	case (kind == "BroadcastJob" || kind == "CloneSet" || kind == "DaemonSet") && api == "apps.kruise.io/v1alpha1",
		kind == "StatefulSet" && api == "apps.kruise.io/v1beta1",
		(kind == "Pool" || kind == "BatchSandbox") && api == "sandbox.opensandbox.io/v1alpha1",
		kind == "SpotDeployment" && api == "spot.io/v1beta1":
		path = "spec.template.spec"
	case kind == "AdvancedCronJob" && api == "apps.kruise.io/v1alpha1":
		path = "spec.template.broadcastJobTemplate.spec.template.spec"
	case kind == "Grafana" && api == "grafana.integreatly.org/v1beta1":
		path = "spec.deployment.spec.template.spec"
	case kind == "GameServer" && api == "agones.dev/v1":
		path = "spec.template.spec"
	case kind == "Fleet" && api == "agones.dev/v1":
		path = "spec.template.spec.template.spec"
	case api == "ray.io/v1" || api == "ray.io/v1alpha1":
		images.addRayCluster(root, kind, prefix)
		return
	case api == "numaflow.numaproj.io/v1alpha1" && (kind == "MonoVertex" || kind == "Pipeline"):
		images.addNumaflow(root["spec"], prefix+"spec", kind == "Pipeline")
		return
	case api == "numaplane.numaproj.io/v1alpha1" && (kind == "MonoVertexRollout" || kind == "PipelineRollout"):
		path = "spec.monoVertex.spec"
		if kind == "PipelineRollout" {
			path = "spec.pipeline.spec"
		}
		images.addNumaflow(workloadMap(root, path), prefix+path, kind == "PipelineRollout")
		return
	case api == "kubevirt.io/v1" && (kind == "VirtualMachine" || kind == "VirtualMachineInstance" || kind == "VirtualMachineInstanceReplicaSet"),
		api == "pool.kubevirt.io/v1beta1" && kind == "VirtualMachinePool":
		path = "spec.template.spec"
		switch kind {
		case "VirtualMachineInstance":
			path = "spec"
		case "VirtualMachinePool":
			path = "spec.virtualMachineTemplate.spec.template.spec"
		}
		spec := workloadMap(root, path)
		images.addImageFields(spec, prefix+path+".", "domain.firmware.kernelBoot.container")
		for i, raw := range workloadItems(spec["volumes"]) {
			images.addImageFields(raw, fmt.Sprintf("%s%s.volumes[%d].", prefix, path, i), "containerDisk")
		}
		return
	case api == "opensandbox.io/v1" && kind == "UmbrellaRelease":
		images.addReleaseImages(root, prefix)
		return
	case kind == "Cluster" && api == "kops.k8s.io/v1alpha2":
		images.addKopsCluster(root, prefix)
		return
	case kind == "Configuration" && api == "scorecard.operatorframework.io/v1alpha3":
		stages, _ := root["stages"].([]any)
		for i, raw := range stages {
			stage, _ := asStringMap(raw)
			tests, _ := stage["tests"].([]any)
			for j, test := range tests {
				images.addScoped(test, fmt.Sprintf("%sstages[%d].tests[%d]", prefix, i, j), ScopeTest)
			}
		}
		return
	case kind == "Service" && api == "serving.knative.dev/v1":
		path = "spec.template.spec"
	case kind == "GovernedAgent" && api == "mesh.agentmesh.ai/v1":
		images.add(root["spec"], prefix+"spec")
		images.add(workloadMap(root, "spec.sidecar"), prefix+"spec.sidecar")
		return
	case kind == "OpenTelemetryCollector" && api == "opentelemetry.io/v1beta1",
		kind == "CatalogSource" && api == "operators.coreos.com/v1alpha1",
		kind == "RabbitmqCluster" && api == "rabbitmq.com/v1beta1",
		(kind == "Prometheus" || kind == "Alertmanager" || kind == "ThanosRuler") && api == "monitoring.coreos.com/v1",
		kind == "WebApplication" && api == "kro.run/v1alpha1",
		kind == "ClickHouse" && api == "clickhouse.gitlab.com/v1alpha1",
		kind == "SpinApp" && api == "core.spinkube.dev/v1alpha1",
		kind == "Keycloak" && api == "k8s.keycloak.org/v2alpha1",
		kind == "KafkaConnect" && api == "kafka.strimzi.io/v1beta1",
		kind == "Function" && api == "openfaas.com/v1",
		kind == "DynamoGraphDeploymentRequest" && api == "nvidia.com/v1beta1",
		kind == "Elasticsearch" && api == "elasticsearch.k8s.elastic.co/v1",
		kind == "Infinispan" && api == "infinispan.org/v1",
		kind == "HumioCluster" && api == "core.humio.com/v1alpha1",
		kind == "Task" && api == "ax.io/v1alpha1",
		kind == "ImageRepository" && (api == "image.toolkit.fluxcd.io/v1" || api == "image.toolkit.fluxcd.io/v1beta2"),
		kind == "Image" && api == "caching.internal.knative.dev/v1alpha1",
		kind == "SparkApplication" && (api == "sparkoperator.k8s.io/v1beta1" || api == "sparkoperator.k8s.io/v1beta2"),
		kind == "ConfigurationRevision" && api == "pkg.crossplane.io/v1",
		kind == "RunwayKubernetesService" && api == "runway/v1",
		kind == "FairwayManifest" && api == "fairway/v1",
		kind == "FlinkDeployment" && api == "flink.apache.org/v1beta1",
		kind == "Tenant" && api == "minio.min.io/v2":
		images.add(root["spec"], prefix+"spec")
		if kind == "Prometheus" {
			images.addList(workloadMap(root, "spec")["containers"], prefix+"spec.containers")
		}
		if api == "ax.io/v1alpha1" {
			images.add(workloadMap(root, "spec.profile"), prefix+"spec.profile")
		}
		return
	case api == "serving.kserve.io/v1alpha1" && (kind == "ClusterServingRuntime" || kind == "ServingRuntime"):
		spec, _ := asStringMap(root["spec"])
		images.addList(spec["containers"], prefix+"spec.containers")
		return
	case kind == "CephCluster" && api == "ceph.rook.io/v1":
		spec, _ := asStringMap(root["spec"])
		images.add(spec["cephVersion"], prefix+"spec.cephVersion")
		return
	case kind == "ServingRecipe" && api == "nemoclaw.nvidia.com/managed-inference/v1":
		spec, _ := asStringMap(root["spec"])
		images.add(spec["runtime"], prefix+"spec.runtime")
		return
	case kind == "Cluster" && api == "kind.x-k8s.io/v1alpha4":
		images.addList(root["nodes"], prefix+"nodes")
		return
	case kind == "ClusterServiceVersion" && api == "operators.coreos.com/v1alpha1":
		spec, _ := asStringMap(root["spec"])
		images.addList(spec["relatedImages"], prefix+"spec.relatedImages")
		install, _ := asStringMap(spec["install"])
		if install["strategy"] == "deployment" {
			strategy, _ := asStringMap(install["spec"])
			deployments, _ := strategy["deployments"].([]any)
			for i, deployment := range deployments {
				base := fmt.Sprintf("%sspec.install.spec.deployments[%d].", prefix, i)
				images.addPodSpec(deployment, base, "spec.template.spec")
			}
		}
		return
	case api == "tekton.dev/v1" || api == "tekton.dev/v1beta1" || api == "tekton.dev/v1alpha1":
		spec, _ := asStringMap(root["spec"])
		switch kind {
		case "Task":
			images.addTektonTask(spec, prefix+"spec")
		case "TaskRun":
			images.addTektonTask(spec["taskSpec"], prefix+"spec.taskSpec")
		case "Pipeline":
			images.addTektonPipeline(spec, prefix+"spec")
		case "PipelineRun":
			images.addTektonPipeline(spec["pipelineSpec"], prefix+"spec.pipelineSpec")
		case "StepAction":
			if api != "tekton.dev/v1" {
				images.addScoped(spec, prefix+"spec", ScopeBuild)
			}
		}
		return
	case api == "core.oam.dev/v1beta1" && (kind == "ComponentDefinition" || kind == "TraitDefinition" || kind == "WorkflowStepDefinition"):
		images.addVelaDefinition(root, prefix)
		return
	case (kind == "Application" || kind == "ApplicationRevision") && api == "core.oam.dev/v1beta1":
		if kind == "ApplicationRevision" {
			root = workloadMap(root, "spec.application")
			prefix += "spec.application."
		}
		spec, _ := asStringMap(root["spec"])
		components, _ := spec["components"].([]any)
		for i, raw := range components {
			component, _ := asStringMap(raw)
			switch component["type"] {
			case "k8s-objects":
				props, _ := asStringMap(component["properties"])
				for j, raw := range workloadItems(props["objects"]) {
					object, _ := asStringMap(raw)
					// Avoid recursing through nested KubeVela applications.
					if object["apiVersion"] != "core.oam.dev/v1beta1" {
						images.addWorkload(object, fmt.Sprintf("%sspec.components[%d].properties.objects[%d].", prefix, i, j))
					}
				}
			case "webservice", "worker", "task", "daemon", "statefulset":
				images.add(component["properties"], fmt.Sprintf("%sspec.components[%d].properties", prefix, i))
			default:
				name, _ := component["type"].(string)
				props, _ := asStringMap(component["properties"])
				if kind == "Application" && props["image"] != nil && images.vela.hasImage(images.file, name) {
					images.add(props, fmt.Sprintf("%sspec.components[%d].properties", prefix, i))
				}
			}
			traits, _ := component["traits"].([]any)
			for j, rawTrait := range traits {
				trait, _ := asStringMap(rawTrait)
				switch trait["type"] {
				case "nocalhost":
					props, _ := asStringMap(trait["properties"])
					if velaDevPreset(props["image"]) {
						// These language presets select an image in the trait definition.
						continue
					}
					images.addScoped(props, fmt.Sprintf("%sspec.components[%d].traits[%d].properties", prefix, i, j), ScopeDevelopment)
				case "sidecar", "init-container":
					images.add(trait["properties"], fmt.Sprintf("%sspec.components[%d].traits[%d].properties", prefix, i, j))
				}
			}
		}
		return
	case kind == "DynamoGraphDeployment" && (api == "nvidia.com/v1alpha1" || api == "nvidia.com/v1beta1"):
		images.addDynamoGraph(root, api, prefix)
		return
	case kind == "DynamoComponentDeployment" && api == "nvidia.com/v1beta1",
		kind == "Sandbox" && api == "agents.x-k8s.io/v1beta1",
		kind == "SandboxTemplate" && api == "extensions.agents.x-k8s.io/v1beta1":
		path = "spec.podTemplate.spec"
	case kind == "PodCliqueSet" && api == "grove.io/v1alpha1":
		spec, _ := asStringMap(root["spec"])
		template, _ := asStringMap(spec["template"])
		cliques, _ := template["cliques"].([]any)
		for i, raw := range cliques {
			images.addPodSpec(raw, fmt.Sprintf("%sspec.template.cliques[%d].", prefix, i), "spec.podSpec")
		}
		return
	case kind == "Test" && api == "chainsaw.kyverno.io/v1alpha1":
		images.addChainsawResources(root, prefix)
		return
	case kind == "Rollout" && api == "argoproj.io/v1alpha1":
		path = "spec.template.spec"
	case api == "argoproj.io/v1alpha1":
		images.addArgoWorkflow(root, kind, prefix)
		return
	case kind == "PodTemplate" && api == "v1":
		path = "template.spec"
	case kind == "DeploymentConfig" && (api == "apps.openshift.io/v1" || api == "v1"):
		path = "spec.template.spec"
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
			return
		}
	default:
		return
	}
	images.addPodSpec(root, prefix, path)
}

func (images *workloadImages) addReleaseImages(root map[string]any, prefix string) {
	entries, _ := asStringMap(root["images"])
	for _, component := range slices.Sorted(maps.Keys(entries)) {
		entry, _ := asStringMap(entries[component])
		name, _ := entry["image"].(string)
		tag, _ := entry["tag"].(string)
		digest, _ := entry["digest"].(string)
		group := prefix + "images." + component + ".image"
		text := name + ":" + tag + "@" + digest
		dep, ok := dockerImageDependency(text)
		if _, err := reference.Parse(text); err != nil || !ok || dep.Name != name || dep.Version != tag || dep.Attributes["digest"] != digest {
			images.incomplete = append(images.incomplete, group+" requires a literal image name, tag and digest")
			continue
		}
		dep.SourceGroup = group
		dep.Relationship = RelationshipDirect
		dep.Scope = ScopeRuntime
		images.dependencies = append(images.dependencies, dep)
	}
}

func (images *workloadImages) addKopsCluster(root map[string]any, prefix string) {
	spec, _ := asStringMap(root["spec"])
	clusters, _ := spec["etcdClusters"].([]any)
	for i, raw := range clusters {
		cluster, _ := asStringMap(raw)
		path := fmt.Sprintf("%sspec.etcdClusters[%d]", prefix, i)
		images.add(cluster, path)
		images.add(cluster["manager"], path+".manager")
	}
	hooks, _ := spec["hooks"].([]any)
	for i, raw := range hooks {
		hook, _ := asStringMap(raw)
		images.add(hook["execContainer"], fmt.Sprintf("%sspec.hooks[%d].execContainer", prefix, i))
	}
	networking, _ := asStringMap(spec["networking"])
	images.add(networking["kindnet"], prefix+"spec.networking.kindnet")
}

func (images *workloadImages) addTektonPipeline(raw any, path string) {
	spec, _ := asStringMap(raw)
	for _, field := range []string{"tasks", "finally"} {
		tasks, _ := spec[field].([]any)
		for i, t := range tasks {
			task, _ := asStringMap(t)
			prefix := fmt.Sprintf("%s.%s[%d].", path, field, i)
			if nested, ok := task["pipelineSpec"]; ok {
				images.addTektonPipeline(nested, prefix+"pipelineSpec")
			}
			images.addTektonTask(task["taskSpec"], prefix+"taskSpec")
		}
	}
}

func (images *workloadImages) addTektonTask(raw any, path string) {
	spec, _ := asStringMap(raw)
	for _, field := range []string{"steps", "sidecars"} {
		containers, _ := spec[field].([]any)
		for i, c := range containers {
			images.addScoped(c, fmt.Sprintf("%s.%s[%d]", path, field, i), ScopeBuild)
		}
	}
}

func (images *workloadImages) addDynamoGraph(root map[string]any, api, prefix string) {
	spec, _ := asStringMap(root["spec"])
	if api == "nvidia.com/v1alpha1" {
		services, _ := asStringMap(spec["services"])
		for _, name := range sortedStringKeys(services) {
			service, _ := asStringMap(services[name])
			extra, _ := asStringMap(service["extraPodSpec"])
			images.addList(extra["initContainers"], prefix+"spec.services."+name+".extraPodSpec.initContainers")
			images.add(extra["mainContainer"], prefix+"spec.services."+name+".extraPodSpec.mainContainer")
		}
		return
	}
	components, _ := spec["components"].([]any)
	for i, raw := range components {
		component, _ := asStringMap(raw)
		base := fmt.Sprintf("%sspec.components[%d].", prefix, i)
		images.addPodSpec(component, base, "podTemplate.spec")
		roles, _ := component["roles"].([]any)
		for j, role := range roles {
			images.addPodSpec(role, fmt.Sprintf("%sroles[%d].", base, j), "podTemplate.spec")
		}
	}
}

func (images *workloadImages) addRayCluster(root map[string]any, kind, prefix string) {
	var path string
	switch kind {
	case "RayCluster":
		path = "spec"
	case "RayJob":
		path = "spec.rayClusterSpec"
	case "RayService":
		path = "spec.rayClusterConfig"
	default:
		return
	}
	cluster := workloadMap(root, path)
	images.addPodSpec(cluster, prefix+path+".", "headGroupSpec.template.spec")
	workers, _ := cluster["workerGroupSpecs"].([]any)
	for i, worker := range workers {
		images.addPodSpec(worker, fmt.Sprintf("%s%s.workerGroupSpecs[%d].", prefix, path, i), "template.spec")
	}
}

func (images *workloadImages) addNumaflow(raw any, path string, pipeline bool) {
	addVertex := func(vertex any, base string) {
		for _, field := range []string{"source.udsource.container", "source.transformer.container", "sink.udsink.container", "udf.container"} {
			images.add(workloadMap(vertex, field), base+"."+field)
		}
	}
	if !pipeline {
		addVertex(raw, path)
		return
	}
	spec, _ := asStringMap(raw)
	vertices, _ := spec["vertices"].([]any)
	for i, vertex := range vertices {
		addVertex(vertex, fmt.Sprintf("%s.vertices[%d]", path, i))
	}
}

func workloadItems(raw any) []any {
	items, _ := raw.([]any)
	return items
}

func workloadMap(raw any, path string) map[string]any {
	spec, _ := asStringMap(raw)
	for _, field := range strings.Split(path, ".") {
		spec, _ = asStringMap(spec[field])
	}
	return spec
}

func (images *workloadImages) addPodTemplates(root map[string]any, prefix, field, path string) {
	for i, item := range workloadItems(workloadMap(root, "spec")[field]) {
		images.addPodSpec(item, fmt.Sprintf("%sspec.%s[%d].", prefix, field, i), path)
	}
}

func (images *workloadImages) addPodSpec(raw any, prefix, path string) {
	images.addScopedPodSpec(raw, prefix, path, ScopeRuntime)
}

func (images *workloadImages) addScopedPodSpec(raw any, prefix, path string, scope DependencyScope) {
	spec := workloadMap(raw, path)
	for _, field := range []string{"containers", "initContainers", "ephemeralContainers"} {
		for i, raw := range workloadItems(spec[field]) {
			group := fmt.Sprintf("%s%s.%s[%d]", prefix, path, field, i)
			container, _ := asStringMap(raw)
			image, _ := container["image"].(string)
			if image == "auto" && container["name"] == "istio-proxy" {
				images.incomplete = append(images.incomplete, group+".image is supplied by Istio injection")
				images.templatedImage = true
				continue
			}
			if name, ok := strings.CutPrefix(image, "ko://"); ok && !strings.Contains(name, "...") && module.CheckImportPath(name) == nil {
				images.dependencies = append(images.dependencies, DependencyReference{
					PackageType: "golang", Raw: image, Name: name, Scope: ScopeBuild,
					SourceGroup: group + ".image", Relationship: RelationshipDirect,
				})
				continue
			}
			images.addScoped(container, group, scope)
		}
	}
}

// Chainsaw assertions describe expected state. Only collect resources that
// the test creates or applies.
func (images *workloadImages) addChainsawResources(root map[string]any, prefix string) {
	for i, step := range workloadItems(workloadMap(root, "spec")["steps"]) {
		fields, _ := asStringMap(step)
		for j, action := range workloadItems(fields["try"]) {
			for _, verb := range []string{"apply", "create"} {
				obj := workloadMap(action, verb+".resource")
				var path string
				switch {
				case obj["apiVersion"] == "v1" && obj["kind"] == "Pod":
					path = "spec"
				case obj["apiVersion"] == "apps/v1" && obj["kind"] == "Deployment":
					path = "spec.template.spec"
				default:
					continue
				}
				base := fmt.Sprintf("%sspec.steps[%d].try[%d].%s.resource.", prefix, i, j, verb)
				images.addScopedPodSpec(obj, base, path, ScopeTest)
			}
		}
	}
}

var argoLabelImage = regexp.MustCompile(`^\{\{workflow\.labels\.([A-Za-z_][A-Za-z0-9_]*)\}\}$`)

func (images *workloadImages) addArgoWorkflow(root map[string]any, kind, prefix string) {
	spec, _ := asStringMap(root["spec"])
	path := prefix + "spec"
	switch kind {
	case "Workflow", "WorkflowTemplate", "ClusterWorkflowTemplate":
	case "CronWorkflow":
		spec, _ = asStringMap(spec["workflowSpec"])
		path += ".workflowSpec"
	default:
		return
	}
	addContainers := func(raw any, group string) {
		t, _ := asStringMap(raw)
		for _, field := range []string{"container", "script"} {
			if kind == "Workflow" {
				container, _ := asStringMap(t[field])
				image, _ := container["image"].(string)
				if match := argoLabelImage.FindStringSubmatch(image); match != nil {
					if value, ok := workloadMap(root, "metadata.labels")[match[1]].(string); ok {
						images.addReference(value, group+field+".image", ScopeRuntime)
						continue
					}
				}
			}
			images.add(t[field], group+field)
		}
	}
	addContainers(spec["templateDefaults"], path+".templateDefaults.")
	for i, plugin := range workloadItems(spec["executorPlugins"]) {
		images.add(workloadMap(plugin, "spec.sidecar.container"), fmt.Sprintf("%s.executorPlugins[%d].spec.sidecar.container", path, i))
	}
	templates, _ := spec["templates"].([]any)
	for i, raw := range templates {
		template, _ := asStringMap(raw)
		base := fmt.Sprintf("%s.templates[%d].", path, i)
		addContainers(template, base)
		for j, group := range workloadItems(template["steps"]) {
			for k, step := range workloadItems(group) {
				addContainers(workloadMap(step, "inline"), fmt.Sprintf("%ssteps[%d][%d].inline.", base, j, k))
			}
		}
		for j, task := range workloadItems(workloadMap(template, "dag")["tasks"]) {
			addContainers(workloadMap(task, "inline"), fmt.Sprintf("%sdag.tasks[%d].inline.", base, j))
		}
		for _, field := range []string{"initContainers", "sidecars"} {
			images.addList(template[field], base+field)
		}
		set, _ := asStringMap(template["containerSet"])
		images.addList(set["containers"], base+"containerSet.containers")
	}
}

type workloadImages struct {
	vela           *velaDefinitions
	file           string
	templatedImage bool
	dependencies   []DependencyReference
	incomplete     []string
}

func (images *workloadImages) addImageFields(root any, prefix string, paths ...string) {
	for _, path := range paths {
		images.add(workloadMap(root, path), prefix+path)
	}
}

func (images *workloadImages) addList(raw any, path string) {
	containers, _ := raw.([]any)
	for i, container := range containers {
		images.add(container, fmt.Sprintf("%s[%d]", path, i))
	}
}

func (images *workloadImages) add(raw any, path string) {
	images.addScoped(raw, path, ScopeRuntime)
}

func (images *workloadImages) addScoped(raw any, path string, scope DependencyScope) {
	container, _ := asStringMap(raw)
	image, exists := container["image"]
	if !exists {
		return
	}
	group := "image"
	if path != "" {
		group = path + ".image"
	}
	images.addReference(image, group, scope)
}

// Match one variable in the tag only. Never evaluate template actions.
const qualifiedTagField = `(?:\.|\$)[a-zA-Z_]\w*(?:\.[a-zA-Z_]\w*)+`

var workloadTagVariable = regexp.MustCompile(
	`^(?:\w[\w.-]*)?` +
		`(?:\$[a-zA-Z_]\w*|\$?\{[a-zA-Z_]\w*\}|\{\{[ \t]*(?:\.?[a-zA-Z_]\w*|` + qualifiedTagField + `)[ \t]*\}\}|\[[A-Z][A-Z0-9_-]*\]|<[a-zA-Z_][a-zA-Z0-9_ -]*>)` +
		`[\w.-]*$`,
)

// Only used after normal parsing fails. A malformed digest cannot establish a
// version, even if a tag precedes it.
var incompleteSHA256 = regexp.MustCompile(`^(?:[a-fA-F0-9]{1,64}|REPLACE(?:D)?(?:_[A-Z0-9]+)*)$`)

func incompleteWorkloadImage(text string) (DependencyReference, bool) {
	if strings.Contains(text, templateImageMarker) {
		return DependencyReference{}, false
	}
	prefix, digest, hasDigest := strings.Cut(text, "@sha256:")
	if hasDigest {
		if strings.Contains(prefix, "@") || !incompleteSHA256.MatchString(digest) {
			return DependencyReference{}, false
		}
	} else {
		colon := strings.LastIndexByte(text, ':')
		if colon <= 0 || !workloadTagVariable.MatchString(text[colon+1:]) {
			return DependencyReference{}, false
		}
		prefix = text[:colon]
	}
	return workloadRepository(prefix, text, hasDigest)
}

func workloadRepository(prefix, text string, allowTag bool) (DependencyReference, bool) {
	parsed, err := reference.Parse(prefix)
	named, ok := parsed.(reference.Named)
	if err != nil || !ok || (!allowTag && named.Name() != prefix) {
		return DependencyReference{}, false
	}
	return DependencyReference{PackageType: "docker", Name: named.Name(), Raw: text, OriginKind: OriginRegistry}, true
}

func (images *workloadImages) addReference(image any, group string, scope DependencyScope) {
	text, _ := image.(string)
	dep, ok := dockerImageDependency(text)
	if _, err := reference.Parse(text); err != nil || !ok {
		dep, ok = incompleteWorkloadImage(text)
		if !ok {
			if strings.Contains(text, templateImageMarker) {
				images.templatedImage = true
			}
			images.incomplete = append(images.incomplete, group+" is not a literal container image")
			return
		}
		images.incomplete = append(images.incomplete, group+" has an unresolved image tag or digest")
	}
	dep.SourceGroup = group
	dep.Relationship = RelationshipDirect
	dep.Scope = scope
	images.dependencies = append(images.dependencies, dep)
}
