package analyze

import (
	"bytes"
	"io"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"
)

type gitOpsConfig struct{}
type gitOpsParser struct{}

func newGitOpsParser(gitOpsConfig) (sourceAnalyzer, error) { return gitOpsParser{}, nil }

var gitOpsVariable = regexp.MustCompile(`\$\{[a-zA-Z_][a-zA-Z0-9_]*\}|%\{[a-zA-Z_][a-zA-Z0-9_]*\}%`)

var gitOpsName = regexp.MustCompile(`^[a-z0-9]([a-z0-9.-]*[a-z0-9])?$`)

func (gitOpsParser) Analyze(_ string, content []byte) (sourceAnalyzerResult, error) {
	if !bytes.Contains(content, []byte(".toolkit.fluxcd.io/")) && !bytes.Contains(content, []byte("helm.cattle.io/")) {
		return sourceAnalyzerResult{}, nil
	}
	dec := yaml.NewDecoder(bytes.NewReader(content))
	var dependencies []DependencyReference
	var messages []string
	for {
		var d map[string]any
		err := dec.Decode(&d)
		if err == io.EOF {
			break
		}
		if err != nil {
			if len(dependencies)+len(messages) > 0 {
				messages = append(messages, "Could not parse a GitOps document.")
			}
			break
		}
		if field := unresolvedGitOpsURL(d); field != "" {
			messages = append(messages, field+" contains an unresolved URL placeholder")
			continue
		}
		dep := gitOpsDependency(d)
		if dep.Raw != "" {
			dep.Relationship = RelationshipDirect
			dep.Scope = ScopeRuntime
			dependencies = append(dependencies, dep)
		}
	}
	if len(dependencies)+len(messages) == 0 {
		return sourceAnalyzerResult{}, nil
	}
	sortDependencyReferences(dependencies)
	return semanticAnalyzerResult(dependencies, messages), nil
}

func unresolvedGitOpsURL(d map[string]any) string {
	spec, _ := asStringMap(d["spec"])
	switch {
	case d["kind"] == "GitRepository" && (d["apiVersion"] == "source.toolkit.fluxcd.io/v1" || d["apiVersion"] == "source.toolkit.fluxcd.io/v1beta2"):
		raw, _ := spec["url"].(string)
		if gitOpsVariable.MatchString(raw) && gitOpsURL(gitOpsVariable.ReplaceAllString(raw, "placeholder"), "http", "https", "ssh") {
			return "spec.url"
		}
	case d["kind"] == "HelmChart" && d["apiVersion"] == "helm.cattle.io/v1":
		raw, _ := spec["chart"].(string)
		if gitOpsVariable.MatchString(raw) && gitOpsURL(gitOpsVariable.ReplaceAllString(raw, "placeholder"), "http", "https", "oci") {
			return "spec.chart"
		}
	}
	return ""
}

func gitOpsDependency(d map[string]any) DependencyReference {
	api, _ := d["apiVersion"].(string)
	kind, _ := d["kind"].(string)
	spec, _ := asStringMap(d["spec"])
	switch api {
	case "source.toolkit.fluxcd.io/v1", "source.toolkit.fluxcd.io/v1beta2":
		raw, _ := spec["url"].(string)
		switch kind {
		case "Bucket":
			name, _ := spec["bucketName"].(string)
			endpoint, _ := spec["endpoint"].(string)
			if gitOpsName.MatchString(name) && gitOpsName.MatchString(endpoint) {
				return DependencyReference{Raw: name, Name: name, SourceGroup: "spec.bucketName", OriginKind: OriginURL, Attributes: map[string]string{"endpoint": endpoint}}
			}
		case "GitRepository":
			if gitOpsURL(raw, "https", "http", "ssh") {
				dep := DependencyReference{Raw: raw, Name: raw, SourceGroup: "spec.url", OriginKind: OriginGit, Attributes: map[string]string{"source_url": raw}}
				ref, _ := asStringMap(spec["ref"])
				for _, field := range []string{"commit", "name", "semver", "tag", "branch"} {
					if value, ok := ref[field].(string); ok && value != "" && !strings.ContainsAny(value, "{}$") {
						dep.Attributes["git_"+field] = value
					}
				}
				return dep
			}
		case "HelmRepository":
			if gitOpsURL(raw, "https", "http", "oci") {
				return DependencyReference{Raw: raw, Name: raw, SourceGroup: "spec.url", OriginKind: OriginURL}
			}
		case "HelmChart":
			return gitOpsChart(spec, "spec.chart", false)
		}
	case "helm.cattle.io/v1":
		if kind == "HelmChart" {
			return gitOpsChart(spec, "spec.chart", true)
		}
	case "helm.toolkit.fluxcd.io/v2", "helm.toolkit.fluxcd.io/v2beta1":
		if kind == "HelmRelease" {
			if spec["chartRef"] != nil {
				return gitOpsResource(spec["chartRef"], "spec.chartRef.name", "HelmChart", "OCIRepository")
			}
			return gitOpsChart(workloadMap(spec, "chart.spec"), "spec.chart.spec.chart", false)
		}
	case "kustomize.toolkit.fluxcd.io/v1":
		if kind == "Kustomization" {
			return gitOpsResource(spec["sourceRef"], "spec.sourceRef.name", "GitRepository", "OCIRepository", "Bucket")
		}
	case "image.toolkit.fluxcd.io/v1", "image.toolkit.fluxcd.io/v1beta2":
		switch kind {
		case "ImageUpdateAutomation":
			return gitOpsResource(spec["sourceRef"], "spec.sourceRef.name", "GitRepository")
		case "ImagePolicy":
			return gitOpsResource(spec["imageRepositoryRef"], "spec.imageRepositoryRef.name", "ImageRepository")
		}
	}
	return DependencyReference{}
}

func gitOpsURL(raw string, schemes ...string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.RawQuery != "" || u.Fragment != "" || strings.ContainsAny(raw, "{}$ \t\r\n") {
		return false
	}
	if u.User != nil && (u.Scheme != "ssh" || u.User.String() != "git") {
		return false
	}
	return slices.Contains(schemes, u.Scheme)
}

func gitOpsResource(raw any, group string, kinds ...string) DependencyReference {
	ref, _ := asStringMap(raw)
	name, _ := ref["name"].(string)
	kind, _ := ref["kind"].(string)
	if group == "spec.imageRepositoryRef.name" && kind == "" {
		kind = "ImageRepository"
	}
	if !slices.Contains(kinds, kind) || !gitOpsName.MatchString(name) {
		return DependencyReference{}
	}
	attrs := map[string]string{"resource_kind": kind}
	if ns, ok := ref["namespace"].(string); ok && ns != "" {
		attrs["namespace"] = ns
	}
	return DependencyReference{Raw: name, Name: name, SourceGroup: group, OriginKind: OriginWorkspace, Attributes: attrs}
}

func gitOpsChart(spec map[string]any, group string, rancher bool) DependencyReference {
	chart, _ := spec["chart"].(string)
	version, _ := spec["version"].(string)
	dep := DependencyReference{Raw: chart, Name: chart, SourceGroup: group, OriginKind: OriginRegistry}
	if rancher && gitOpsURL(chart, "https", "http", "oci") {
		dep.OriginKind = OriginURL
	} else if !gitOpsName.MatchString(chart) {
		return DependencyReference{}
	} else if rancher {
		repo, _ := spec["repo"].(string)
		if !gitOpsURL(repo, "https", "http", "oci") {
			return DependencyReference{}
		}
		dep.Attributes = map[string]string{"source_url": repo}
	} else {
		ref := gitOpsResource(spec["sourceRef"], "sourceRef.name", "HelmRepository")
		if ref.Name == "" {
			return DependencyReference{}
		}
		dep.Attributes = ref.Attributes
		dep.Attributes["repository_name"] = ref.Name
	}
	if !strings.ContainsAny(version, "{}$") {
		dep.VersionConstraint = version
	}
	return dep
}
