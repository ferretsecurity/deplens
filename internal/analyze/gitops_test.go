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

func TestGitOpsGitChartPaths(t *testing.T) {
	for _, tc := range []struct{ kind, chart, name string }{
		{"GitRepository", "./charts/podinfo", "podinfo"},
		{"GitRepository", "charts/podinfo", "podinfo"},
		{"GitRepository", ".", "podinfo"},
		{"GitRepository", "https://example.org/chart.tgz", ""},
		{"GitRepository", "${CHART}", ""},
		{"GitRepository", "", ""},
		{"HelmRepository", "./charts/podinfo", ""},
		{"Secret", "./charts/podinfo", ""},
	} {
		t.Run(tc.kind+"/"+tc.chart, func(t *testing.T) {
			got, err := (gitOpsParser{}).Analyze("release.yaml", []byte("apiVersion: helm.toolkit.fluxcd.io/v2\nkind: HelmRelease\nspec:\n  chart:\n    spec:\n      chart: '"+tc.chart+"'\n      version: '1.*'\n      sourceRef: {kind: "+tc.kind+", name: podinfo, namespace: infra}\n"))
			if err != nil {
				t.Fatal(err)
			}
			if tc.name == "" {
				if got.Recognized {
					t.Fatal(got)
				}
				return
			}
			if !got.Recognized || len(got.Dependencies) != 1 {
				t.Fatal(got)
			}
			d := got.Dependencies[0]
			if d.Name != tc.name || d.Raw != tc.name || d.OriginKind != OriginWorkspace || d.SourceGroup != "spec.chart.spec.sourceRef.name" || d.Attributes["source_path"] != tc.chart || d.Attributes["resource_kind"] != "GitRepository" || d.Attributes["namespace"] != "infra" || d.VersionConstraint != "" {
				t.Fatal(d)
			}
		})
	}
}
