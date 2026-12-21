package analyze

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestKubernetesGitOpsScan(t *testing.T) {
	const pod = "apiVersion: v1\nkind: Pod\nmetadata:\n  name: app\nspec:\n  containers:\n    - name: app\n      image: nginx:1.27.0\n"
	const repository = "apiVersion: source.toolkit.fluxcd.io/v1\nkind: GitRepository\nmetadata:\n  name: podinfo\nspec:\n  interval: 1m\n  url: https://github.com/stefanprodan/podinfo\n  ref:\n    tag: 6.6.2\n"
	for _, tt := range []struct {
		name            string
		content         string
		disabled        []string
		gitOpsFirst     bool
		unmatchedGitOps bool
		otherFirst      bool
		want            []DetectorID
	}{
		{name: "pod-first", content: pod + "---\n" + repository, want: []DetectorID{"gitops-sources", "kubernetes-images"}},
		{name: "repository-first", content: repository + "---\n" + pod, want: []DetectorID{"gitops-sources", "kubernetes-images"}},
		{name: "reversed-rule-order", content: pod + "---\n" + repository, gitOpsFirst: true, want: []DetectorID{"gitops-sources", "kubernetes-images"}},
		{name: "pod-alone", content: pod, want: []DetectorID{"kubernetes-images"}},
		{name: "repository-alone", content: repository, want: []DetectorID{"gitops-sources"}},
		{name: "gitops-disabled", content: pod + "---\n" + repository, disabled: []string{"gitops-sources"}, want: []DetectorID{"kubernetes-images"}},
		{name: "kubernetes-disabled", content: pod + "---\n" + repository, disabled: []string{"kubernetes-images"}, want: []DetectorID{"gitops-sources"}},
		{name: "gitops-selector-does-not-match", content: pod + "---\n" + repository, unmatchedGitOps: true, want: []DetectorID{"kubernetes-images"}},
		{name: "other-rule-keeps-precedence", content: pod + "---\n" + repository, otherFirst: true, want: []DetectorID{"custom"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()
			if err := os.WriteFile(filepath.Join(root, "resources.yaml"), []byte(tt.content), 0600); err != nil {
				t.Fatal(err)
			}
			rules := mustLoadDefaultRules(t)
			if tt.gitOpsFirst {
				for i, d := range rules.detectors {
					if d.ID == "gitops-sources" {
						rules.detectors = append([]detector{d}, append(rules.detectors[:i], rules.detectors[i+1:]...)...)
						break
					}
				}
			}
			if tt.unmatchedGitOps {
				for i, d := range rules.detectors {
					if d.ID == "gitops-sources" {
						d.PathGlob = "other/**"
						rules.detectors[i] = d
					}
				}
			}
			if tt.otherFirst {
				d := rules.detectors[0]
				d.ID = "custom"
				d.Analyzer = nil
				d.FilenameRegexp = nil
				d.PathGlob = "**/*.yaml"
				rules.detectors = append([]detector{d}, rules.detectors...)
			}
			var err error
			rules, err = rules.Exclude(tt.disabled, nil)
			if err != nil {
				t.Fatal(err)
			}
			result, err := Scan(root, nil, rules)
			if err != nil {
				t.Fatal(err)
			}
			got := make([]DetectorID, 0, len(result.Sources))
			for _, source := range result.Sources {
				got = append(got, source.Detector)
				if source.Detector == "custom" {
					continue
				}
				if source.Analysis.Extraction != ExtractionComplete || len(source.Dependencies) != 1 {
					t.Fatalf("unexpected source: %+v", source)
				}
				dep := source.Dependencies[0]
				switch source.Detector {
				case "kubernetes-images":
					if dep.Name != "nginx" || dep.Version != "1.27.0" {
						t.Fatalf("unexpected image: %+v", dep)
					}
				case "gitops-sources":
					if dep.Name != "https://github.com/stefanprodan/podinfo" || dep.Attributes["git_tag"] != "6.6.2" {
						t.Fatalf("unexpected repository: %+v", dep)
					}
				}
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("detectors = %v, want %v", got, tt.want)
			}
			if len(result.Findings) != 1 {
				t.Fatalf("want one ownership finding for resources.yaml, got %+v", result.Findings)
			}
		})
	}
}
