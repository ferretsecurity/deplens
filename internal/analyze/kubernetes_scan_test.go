package analyze

import (
	"os"
	"path/filepath"
	"testing"
)

func TestKubernetesWorkloadsScan(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "kubernetes"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "workloads.yaml")
	if s.Detector != "kubernetes-images" || len(s.Dependencies) != 3 || s.Analysis.Extraction != ExtractionComplete {
		t.Fatalf("%+v", s)
	}
	if got := s.Dependencies[1]; got.Name != "registry.example.com:5000/team/worker" || got.Version != "2.1" || got.PackageType != "docker" {
		t.Fatalf("%+v", got)
	}
}

func TestArgoCronWorkflowScan(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "kubernetes"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "argo.yaml")
	if s.Detector != "kubernetes-images" || len(s.Dependencies) != 1 || s.Analysis.Extraction != ExtractionComplete {
		t.Fatalf("%+v", s)
	}
	d := s.Dependencies[0]
	if d.Name != "alpine" || d.Version != "3.20" || d.SourceGroup != "spec.workflowSpec.templates[0].containerSet.containers[0].image" || d.Scope != ScopeRuntime || d.Relationship != RelationshipDirect {
		t.Fatalf("%+v", d)
	}
}

func TestKubernetesJSONScan(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "kubernetes"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "jobs.json")
	if s.Detector != "kubernetes-images" || len(s.Dependencies) != 1 || s.Analysis.Extraction != ExtractionComplete {
		t.Fatalf("%+v", s)
	}
	d := s.Dependencies[0]
	if d.Name != "example.org/report" || d.Version != "v2" || d.SourceGroup != "items[0].spec.template.spec.containers[0].image" {
		t.Fatalf("%+v", d)
	}
}

func TestDynamoGraphScan(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "kubernetes"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "dynamo.yaml")
	if s.Detector != "kubernetes-images" || len(s.Dependencies) != 1 || s.Analysis.Extraction != ExtractionComplete {
		t.Fatalf("%+v", s)
	}
	d := s.Dependencies[0]
	if d.Name != "registry.example.org/worker" || d.Version != "v2" || d.SourceGroup != "spec.components[0].podTemplate.spec.containers[0].image" {
		t.Fatalf("%+v", d)
	}
}

func TestOpenShiftTemplateScan(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "kubernetes"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "openshift.yaml")
	if s.Detector != "kubernetes-images" || len(s.Dependencies) != 1 || s.Analysis.Extraction != ExtractionComplete {
		t.Fatalf("%+v", s)
	}
	d := s.Dependencies[0]
	if d.Name != "registry.example.org/worker" || d.Version != "v3" || d.SourceGroup != "objects[0].spec.template.spec.containers[0].image" {
		t.Fatalf("%+v", d)
	}
}

func TestKubeVelaScan(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "kubernetes"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "vela.yaml")
	if s.Detector != "kubernetes-images" || len(s.Dependencies) != 1 || s.Analysis.Extraction != ExtractionComplete {
		t.Fatalf("%+v", s)
	}
	d := s.Dependencies[0]
	if d.Name != "nginx" || d.Version != "1.27" || d.SourceGroup != "spec.components[0].properties.image" {
		t.Fatalf("%+v", d)
	}
}

func TestTektonPipelineRunScan(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "kubernetes"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "tekton.yaml")
	if s.Detector != "kubernetes-images" || len(s.Dependencies) != 2 || s.Analysis.Extraction != ExtractionComplete {
		t.Fatalf("%+v", s)
	}
	want := map[string]string{
		"golang:1.24": "spec.pipelineSpec.tasks[0].taskSpec.steps[0].image",
		"alpine:3.20": "spec.pipelineSpec.finally[0].taskSpec.steps[0].image",
	}
	for _, d := range s.Dependencies {
		key := d.Name + ":" + d.Version
		if d.SourceGroup != want[key] || d.Scope != ScopeBuild || d.Relationship != RelationshipDirect {
			t.Fatalf("%+v", d)
		}
		delete(want, key)
	}
}

func TestArgoRolloutScan(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "kubernetes"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "rollout.yaml")
	if s.Detector != "kubernetes-images" || len(s.Dependencies) != 1 || s.Analysis.Extraction != ExtractionComplete {
		t.Fatalf("%+v", s)
	}
	d := s.Dependencies[0]
	if d.Name != "nginx" || d.Version != "1.27" || d.SourceGroup != "spec.template.spec.containers[0].image" || d.Scope != ScopeRuntime {
		t.Fatalf("%+v", d)
	}
}

func TestKindNodeImagesScan(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "kubernetes"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "kind.yaml")
	if s.Detector != "kubernetes-images" || len(s.Dependencies) != 1 || s.Analysis.Extraction != ExtractionComplete {
		t.Fatalf("%+v", s)
	}
	d := s.Dependencies[0]
	if d.Name != "kindest/node" || d.Version != "v1.31.0" || d.SourceGroup != "nodes[0].image" || d.Scope != ScopeRuntime {
		t.Fatalf("%+v", d)
	}
}

func TestRenderedWorkloadScan(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "kubernetes"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "rendered.yaml")
	if s.Detector != "kubernetes-images" || len(s.Dependencies) != 1 || s.Analysis.Extraction != ExtractionComplete {
		t.Fatalf("%+v", s)
	}
	d := s.Dependencies[0]
	if d.Name != "nginx" || d.Version != "1.27" || d.SourceGroup != "output.spec.template.spec.containers[0].image" || d.Scope != ScopeRuntime {
		t.Fatalf("%+v", d)
	}
}

func TestTalosMachineScan(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "kubernetes"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "talos.yaml")
	if s.Detector != "kubernetes-images" || len(s.Dependencies) != 2 || s.Analysis.Extraction != ExtractionComplete {
		t.Fatalf("%+v", s)
	}
	want := map[string]string{
		"ghcr.io/siderolabs/kubelet":     "machine.kubelet.image",
		"registry.k8s.io/kube-apiserver": "cluster.apiServer.image",
	}
	for _, d := range s.Dependencies {
		if d.SourceGroup != want[d.Name] || d.Version != "v1.36.0" || d.Scope != ScopeRuntime {
			t.Fatalf("%+v", d)
		}
		delete(want, d.Name)
	}
}

func TestScorecardScan(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "kubernetes"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "scorecard.yaml")
	if s.Detector != "kubernetes-images" || len(s.Dependencies) != 1 || s.Analysis.Extraction != ExtractionComplete {
		t.Fatalf("%+v", s)
	}
	d := s.Dependencies[0]
	if d.Name != "quay.io/operator-framework/scorecard-test" || d.Version != "v1.37.0" || d.SourceGroup != "stages[0].tests[0].image" || d.Scope != ScopeTest {
		t.Fatalf("%+v", d)
	}
}

func TestKubeVirtContainerDiskScan(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "kubernetes"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "container-disk.yaml")
	if s.Detector != "kubernetes-images" || len(s.Dependencies) != 1 || s.Analysis.Extraction != ExtractionComplete {
		t.Fatalf("%+v", s)
	}
	d := s.Dependencies[0]
	if d.Name != "registry.example.com:5000/disks/demo" || d.Version != "1.0" || d.SourceGroup != "spec.template.spec.volumes[0].containerDisk.image" || d.Scope != ScopeRuntime {
		t.Fatalf("%+v", d)
	}
}

func TestRayServiceScan(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "kubernetes"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "ray-service.yaml")
	if s.Detector != "kubernetes-images" || len(s.Dependencies) != 2 || s.Analysis.Extraction != ExtractionComplete {
		t.Fatalf("%+v", s)
	}
	want := map[string]string{
		"rayproject/ray": "spec.rayClusterConfig.headGroupSpec.template.spec.containers[0].image",
		"example/worker": "spec.rayClusterConfig.workerGroupSpecs[0].template.spec.containers[0].image",
	}
	for _, d := range s.Dependencies {
		if d.SourceGroup != want[d.Name] || d.Scope != ScopeRuntime || d.Version == "" {
			t.Fatalf("%+v", d)
		}
		delete(want, d.Name)
	}
}

func TestKubernetesTemplateScan(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "kubernetes"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "templates/test.yaml")
	if s.Detector != "kubernetes-images" || len(s.Dependencies) != 1 || s.Analysis.Extraction != ExtractionPartial {
		t.Fatalf("%+v", s)
	}
	d := s.Dependencies[0]
	if d.Name != "busybox" || d.Version != "1.37" || d.SourceGroup != "spec.containers[0].image" || d.Scope != ScopeTest {
		t.Fatalf("%+v", d)
	}
}

func TestKubernetesProviderScan(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "kubernetes"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "provider.yaml")
	if s.Detector != "kubernetes-images" || len(s.Dependencies) != 1 || s.Analysis.Extraction != ExtractionComplete {
		t.Fatalf("%+v", s)
	}
	d := s.Dependencies[0]
	if d.Name != "xpkg.example.org/team/provider" || d.Version != "1.2" || d.SourceGroup != "spec.package" || d.Scope != ScopeRuntime {
		t.Fatalf("%+v", d)
	}
}

func TestKubernetesTraitScan(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "kubernetes"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "traits.yaml")
	want := map[string]string{
		"example/metrics": "spec.components[0].traits[0].properties.image",
		"example/setup":   "spec.components[0].traits[1].properties.image",
	}
	if s.Detector != "kubernetes-images" || len(s.Dependencies) != len(want) {
		t.Fatalf("%+v", s)
	}
	for _, d := range s.Dependencies {
		if d.SourceGroup != want[d.Name] || d.Scope != ScopeRuntime || d.Version == "" {
			t.Fatalf("%+v", d)
		}
		delete(want, d.Name)
	}
}

func TestKubernetesEmbeddedScan(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "kubernetes"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "embedded.yaml")
	if s.Detector != "kubernetes-images" || len(s.Dependencies) != 2 {
		t.Fatalf("%+v", s)
	}
	want := map[string]DependencyScope{
		"metadata.annotations.config.kubernetes.io/function.container.image": ScopeBuild,
		"spec.templates[0].resource.manifest.spec.containers[0].image":       ScopeRuntime,
	}
	for _, d := range s.Dependencies {
		if d.Scope != want[d.SourceGroup] || d.Version == "" {
			t.Fatalf("%+v", d)
		}
		delete(want, d.SourceGroup)
	}
}

func TestKubernetesDynamicTemplateScan(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "kubernetes"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "templates/dynamic.yaml")
	if s.Detector != "kubernetes-images" || s.Analysis.Extraction != ExtractionUnsupported || len(s.Dependencies) != 0 || len(s.Diagnostics) == 0 {
		t.Fatalf("%+v", s)
	}
}

func TestKubernetesBracketPlaceholderScan(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "kubernetes"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "placeholder.yaml")
	if s.Analysis.Presence != PresencePresent || s.Analysis.Extraction != ExtractionUnsupported || len(s.Dependencies) != 0 {
		t.Fatalf("%+v", s)
	}
}

func TestKubernetesOCIPluginScan(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "kubernetes"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "oci-plugin.yaml")
	if s.Detector != "kubernetes-images" || len(s.Dependencies) != 1 {
		t.Fatalf("%+v", s)
	}
	d := s.Dependencies[0]
	if d.Name != "registry.example/plugins/filter" || d.Version != "2" || d.SourceGroup != "spec.url" || d.Scope != ScopeRuntime {
		t.Fatalf("%+v", d)
	}
}

func TestKubernetesKoScan(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "kubernetes"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "ko.yaml")
	if len(s.Dependencies) != 1 {
		t.Fatal(s)
	}
	d := s.Dependencies[0]
	if d.Name != "example.org/team/project/cmd/service" || d.Raw != "ko://"+d.Name || d.PackageType != "golang" || d.Scope != ScopeBuild || d.Version != "" || d.SourceGroup != "spec.containers[0].image" {
		t.Fatal(d)
	}
}

func TestKubeVelaObjectsScan(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "kubernetes"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "vela-objects.yaml")
	want := map[string]string{
		"perl:5.34.0":       "spec.components[0].properties.objects[0].spec.template.spec.containers[0].image",
		"busybox":           "spec.components[1].properties.image",
		"example.org/dev:3": "spec.components[1].traits[0].properties.image",
	}
	if len(s.Dependencies) != len(want) || s.Analysis.Extraction != ExtractionComplete {
		t.Fatal(s)
	}
	for _, d := range s.Dependencies {
		scope := ScopeRuntime
		if d.Name == "example.org/dev" {
			scope = ScopeDevelopment
		}
		if d.SourceGroup != want[d.Raw] || d.Scope != scope || d.PackageType != "docker" {
			t.Fatal(d)
		}
		delete(want, d.Raw)
	}
	if len(want) != 0 {
		t.Fatal(want)
	}
}

func TestOpenShiftCatalogScan(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "kubernetes"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "openshift-catalog.yaml")
	want := map[string]string{
		"example.org/operator:1.2": "objects[0].data.clusterServiceVersions[0].spec.install.spec.deployments[0].spec.template.spec.containers[0].image",
		"busybox:1":                "objects[1].spec.jobTemplate.spec.template.spec.containers[0].image",
	}
	if len(s.Dependencies) != len(want) || s.Analysis.Extraction != ExtractionComplete {
		t.Fatal(s)
	}
	for _, d := range s.Dependencies {
		if d.SourceGroup != want[d.Raw] || d.Scope != ScopeRuntime || d.PackageType != "docker" || d.Name+":"+d.Version != d.Raw {
			t.Fatal(d)
		}
		delete(want, d.Raw)
	}
	if len(want) != 0 {
		t.Fatal(want)
	}
}

func TestKubernetesVariableTagScan(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "kubernetes"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "variable-tag.yaml")
	if len(s.Dependencies) != 1 || s.Analysis.Extraction != ExtractionPartial {
		t.Fatal(s)
	}
	d := s.Dependencies[0]
	if d.Name != "registry.example.org/team/engine" || d.Raw != d.Name+":v{{ version }}" || d.Version != "" || d.VersionConstraint != "" || d.Attributes["digest"] != "" || d.SourceGroup != "spec.sidecars[0].image" || d.Scope != ScopeBuild || d.OriginKind != OriginRegistry || d.Relationship != RelationshipDirect {
		t.Fatal(d)
	}
}

func TestKubernetesIncompleteImageScan(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "kubernetes"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "partial-image.yaml")
	if len(s.Dependencies) != 2 || s.Analysis.Extraction != ExtractionPartial {
		t.Fatal(s)
	}
	want := map[string]string{"example.org/demo": "spec.template.spec.containers[0].image", "example.org/helper": "spec.template.spec.containers[1].image"}
	for _, d := range s.Dependencies {
		if d.Version != "" || d.Attributes["digest"] != "" || d.SourceGroup != want[d.Name] || d.Scope != ScopeRuntime {
			t.Fatal(d)
		}
		delete(want, d.Name)
	}
	if len(want) != 0 {
		t.Fatal(want)
	}
}

func TestKubernetesOperatorTemplatesScan(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "kubernetes"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "operators.yaml")
	want := map[string]string{
		"spec.template.containers[0].image":                             "example.org/model:2",
		"spec.roles[0].template.spec.template.spec.containers[0].image": "example.org/worker:1",
	}
	for _, d := range s.Dependencies {
		if d.Raw != want[d.SourceGroup] || d.Scope != ScopeRuntime || d.Version == "" {
			t.Fatal(d)
		}
		delete(want, d.SourceGroup)
	}
	if len(want) != 0 {
		t.Fatal(want)
	}
}

func TestKubernetesVelaDefinitionScan(t *testing.T) {
	dir := filepath.Join("..", "..", "testdata", "kubernetes", "vela")
	rules := mustLoadDefaultRules(t)
	result, err := Scan(dir, nil, rules)
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "app.yaml")
	if len(s.Dependencies) != 1 {
		t.Fatal(s)
	}
	d := s.Dependencies[0]
	if d.Name != "example.org/worker" || d.Version != "v2" || d.Scope != ScopeRuntime || d.SourceGroup != "spec.components[0].properties.image" {
		t.Fatal(d)
	}
	for _, ignore := range [][]string{{"definitions"}, nil} {
		root := dir
		if ignore == nil {
			root = t.TempDir()
			for _, name := range []string{"app.yaml", "definitions/deployment.yaml", "duplicate.yaml"} {
				src := name
				if name == "duplicate.yaml" {
					src = "definitions/deployment.yaml"
				}
				data, err := os.ReadFile(filepath.Join(dir, src))
				if err != nil {
					t.Fatal(err)
				}
				target := filepath.Join(root, name)
				if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(target, data, 0600); err != nil {
					t.Fatal(err)
				}
			}
		}
		got, err := Scan(root, ignore, rules)
		if err != nil || len(got.Sources) != 0 {
			t.Fatal(got, err)
		}
	}
}

func TestKubernetesClusterImagesScan(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "kubernetes"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "cluster-images.yaml")
	want := map[string]struct {
		group string
		scope DependencyScope
	}{
		"example.org/node:v1":  {"image", ScopeRuntime},
		"example.org/base:2":   {"from.image", ScopeBuild},
		"example.org/kernel:4": {"spec.template.spec.domain.firmware.kernelBoot.container.image", ScopeRuntime},
	}
	for _, d := range s.Dependencies {
		expected, ok := want[d.Raw]
		if !ok || d.Scope != expected.scope || d.SourceGroup != expected.group || d.Version == "" {
			t.Fatal(d)
		}
		delete(want, d.Raw)
	}
	if len(want) != 0 {
		t.Fatal(want)
	}
}

func TestKubernetesArgoChainsawScan(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "kubernetes"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "argo-chainsaw.yaml")
	want := map[string]struct {
		group string
		scope DependencyScope
	}{
		"example.org/plugin:1":  {"data.sidecar.container.image", ScopeRuntime},
		"example.org/driver:v2": {"data.artifactDrivers[0].image", ScopeRuntime},
		"busybox":               {"spec.templates[0].container.image", ScopeRuntime},
		"example.org/test:3":    {"spec.steps[0].try[0].create.resource.spec.containers[0].image", ScopeTest},
	}
	for _, d := range s.Dependencies {
		expected, ok := want[d.Raw]
		if !ok || d.Scope != expected.scope || d.SourceGroup != expected.group {
			t.Fatal(d)
		}
		delete(want, d.Raw)
	}
	if len(want) != 0 {
		t.Fatal(want)
	}
}

func TestKubernetesDottedImageTagsScan(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "kubernetes"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ path, name, tag, group string }{
		{"templates/qualified-image.yaml", "example.org/monitor", "{{ .Values.monitor.tag }}", "spec.monitor.image"},
		{"runway.yaml", "example.org/gateway", "{{ .AppVersion }}", "spec.image"},
	} {
		s := sourceForPath(t, result, tc.path)
		if len(s.Dependencies) != 1 || s.Analysis.Extraction != ExtractionPartial {
			t.Fatal(s)
		}
		d := s.Dependencies[0]
		if d.Name != tc.name || d.Raw != tc.name+":"+tc.tag || d.SourceGroup != tc.group || d.Version != "" || d.VersionConstraint != "" || d.Attributes["digest"] != "" || d.Scope != ScopeRuntime {
			t.Fatal(d)
		}
	}
}

func TestKubernetesConditionalCronScan(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "kubernetes"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "templates/conditional-cron.yaml")
	if len(s.Dependencies) != 1 || s.Analysis.Extraction != ExtractionPartial {
		t.Fatal(s)
	}
	d := s.Dependencies[0]
	if d.Name != "example.org/job" || d.Version != "2" || d.SourceGroup != "spec.jobTemplate.spec.template.spec.containers[0].image" || d.Scope != ScopeRuntime {
		t.Fatal(d)
	}
}

func TestKubernetesConditionalWorkloadKindScan(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "kubernetes"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "templates/conditional-kind.yaml")
	if s.Analysis.Presence != PresencePresent || s.Analysis.Extraction != ExtractionUnsupported || len(s.Dependencies) != 0 {
		t.Fatal(s)
	}
}

func TestKubernetesVelaSiblingDefinitions(t *testing.T) {
	dir := filepath.Join("..", "..", "testdata", "kubernetes", "vela-project")
	rules := mustLoadDefaultRules(t)
	result, err := Scan(dir, nil, rules)
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "apps/api.yaml")
	if len(s.Dependencies) != 1 || s.Dependencies[0].Raw != "example.org/api:3" || s.Dependencies[0].SourceGroup != "spec.components[0].properties.image" {
		t.Fatal(s)
	}
	for _, tc := range []struct {
		root   string
		ignore []string
	}{{dir, []string{"definitions"}}, {filepath.Join(dir, "apps"), nil}} {
		result, err := Scan(tc.root, tc.ignore, rules)
		if err != nil || len(result.Sources) != 0 {
			t.Fatal(result, err)
		}
	}
}

func TestKubernetesVelaLiteralScan(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "kubernetes"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "vela-literal.yaml")
	if len(s.Dependencies) != 2 || s.Analysis.Extraction != ExtractionPartial {
		t.Fatal(s)
	}
	const base = "spec.schematic.cue.template.output.spec.template.spec."
	initImage := dependencyByName(t, s.Dependencies, "example.org/setup")
	if initImage.Version != "3" || initImage.SourceGroup != base+"initContainers[0].image" || initImage.Scope != ScopeRuntime {
		t.Fatal(initImage)
	}
	app := dependencyByName(t, s.Dependencies, "example.org/api")
	if app.Version != "" || app.Raw != `"example.org/api:"+parameter.version` || app.SourceGroup != base+"containers[0].image" {
		t.Fatal(app)
	}
}

func TestKubernetesVelaWorkflowScan(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "kubernetes"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "vela-workflow.yaml")
	if len(s.Dependencies) != 2 {
		t.Fatal(s)
	}
	const base = "spec.schematic.cue.template."
	tool := dependencyByName(t, s.Dependencies, "example.org/tool")
	if tool.SourceGroup != base+"prepare.steps[0].image" || tool.Scope != ScopeBuild || tool.Version != "1" {
		t.Fatal(tool)
	}
	runner := dependencyByName(t, s.Dependencies, "example.org/runner")
	if runner.SourceGroup != base+"run.$params.value.spec.template.spec.containers[0].image" || runner.Scope != ScopeBuild || runner.Version != "3" || runner.Attributes["default_parameter"] != "runner" {
		t.Fatal(runner)
	}
}

func TestKubernetesAirflowSparkScan(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "kubernetes"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "airflow-spark.yaml")
	if len(s.Dependencies) != 1 {
		t.Fatal(s)
	}
	d := s.Dependencies[0]
	if d.Name != "example.org/spark" || d.Version != "3.5" || d.Scope != ScopeRuntime || d.SourceGroup != "spark.spec.image" {
		t.Fatal(d)
	}
}
