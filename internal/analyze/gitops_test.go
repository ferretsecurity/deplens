package analyze

import "testing"

func TestGitOpsResourceKinds(t *testing.T) {
	for _, tc := range []struct{ api, kind, spec, raw string }{
		{"helm.cattle.io/v1", "HelmChart", "chart: demo, repo: https://charts.example.org", "demo"},
		{"helm.cattle.io/v1", "HelmChart", "chart: https://example.org/demo.tgz", "https://example.org/demo.tgz"},
		{"source.toolkit.fluxcd.io/v1", "HelmChart", "chart: demo, sourceRef: {kind: HelmRepository, name: charts}", "demo"},
		{"source.toolkit.fluxcd.io/v1beta2", "HelmRepository", "url: oci://ghcr.io/example/charts", "oci://ghcr.io/example/charts"},
		{"helm.toolkit.fluxcd.io/v2", "HelmRelease", "chartRef: {kind: OCIRepository, name: charts}", "charts"},
		{"image.toolkit.fluxcd.io/v1beta2", "ImagePolicy", "imageRepositoryRef: {name: web}", "web"},
		{"image.toolkit.fluxcd.io/v1", "ImageUpdateAutomation", "sourceRef: {kind: GitRepository, name: infra}", "infra"},
		{"source.toolkit.fluxcd.io/v1", "GitRepository", "url: ssh://git@example.org/infra.git", "ssh://git@example.org/infra.git"},
		{"source.toolkit.fluxcd.io/v1", "GitRepository", "url: oci://example.org/web", ""},
		{"source.toolkit.fluxcd.io/v1", "GitRepository", "url: 'https://user:pass@example.org/infra'", ""},
		{"source.toolkit.fluxcd.io/v1", "HelmRepository", "url: 'https://example.org/${CHART}'", ""},
		{"source.toolkit.fluxcd.io/v1", "Other", "url: https://example.org", ""},
		{"other.io/v1", "GitRepository", "url: https://example.org", ""},
		{"kustomize.toolkit.fluxcd.io/v1", "Kustomization", "sourceRef: {kind: Secret, name: ignore}", ""},
		{"helm.toolkit.fluxcd.io/v2", "HelmRelease", "chart: {spec: {chart: web}}", ""},
	} {
		got, err := (gitOpsParser{}).Analyze("source.yaml", []byte("apiVersion: "+tc.api+"\nkind: "+tc.kind+"\nspec: {"+tc.spec+"}\nstatus: {url: https://ignored.example}"))
		if err != nil {
			t.Fatal(err)
		}
		if tc.raw == "" && !got.Recognized {
			continue
		}
		if len(got.Dependencies) != 1 || got.Dependencies[0].Raw != tc.raw {
			t.Fatalf("%s %s: %+v", tc.kind, tc.spec, got)
		}
	}
}
