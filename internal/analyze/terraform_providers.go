package analyze

import (
	"fmt"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/distribution/reference"
	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
)

type terraformProvidersConfig struct{}
type terraformProvidersParser struct{}

func newTerraformProvidersParser(terraformProvidersConfig) (sourceAnalyzer, error) {
	return terraformProvidersParser{}, nil
}

func (terraformProvidersParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	file, diags := hclsyntax.ParseConfig(content, path, hcl.InitialPos)
	if diags.HasErrors() {
		return sourceAnalyzerResult{}, fmt.Errorf("parse Terraform providers %q: %s", path, diags.Error())
	}
	var deps []DependencyReference
	var incomplete []string
	declared := make(map[string]string)
	providerVersions := make(map[string][]string)
	implied := make(map[string]bool)
	addImage := func(body *hclsyntax.Body, group, field string) {
		if attr := body.Attributes[field]; attr != nil {
			path := group + "." + field
			if dep, ok := terraformContainerImage(attr.Expr, path); ok {
				deps = append(deps, dep)
			} else {
				incomplete = append(incomplete, path+" is not a literal registry image")
			}
		}
	}
	for _, block := range file.Body.(*hclsyntax.Body).Blocks {
		if len(block.Labels) == 2 && (block.Type == "resource" || block.Type == "data") {
			kind := block.Labels[0]
			group := kind + "." + block.Labels[1]
			switch {
			case block.Type == "data":
				if kind == "docker_registry_image" {
					addImage(block.Body, "data."+group, "name")
				}
			case kind == "helm_release":
				dep, message := terraformHelmRelease(block.Body, group)
				if dep.Name != "" {
					deps = append(deps, dep)
				}
				if message != "" {
					incomplete = append(incomplete, message)
				}
			case kind == "docker_container":
				addImage(block.Body, group, "image")
			case kind == "docker_image":
				if !terraformImageBuild(block.Body) {
					addImage(block.Body, group, "name")
				}
			case kind == "docker_service":
				for _, task := range block.Body.Blocks {
					if task.Type != "task_spec" || len(task.Labels) != 0 {
						continue
					}
					for _, spec := range task.Body.Blocks {
						if spec.Type == "container_spec" && len(spec.Labels) == 0 {
							addImage(spec.Body, group+".task_spec.container_spec", "image")
						}
					}
				}
			default:
				if path := terraformPodSpecPath(kind); path != nil {
					terraformPodContainers(block.Body, group, path, addImage)
				}
			}
		}
		if block.Type == "module" && len(block.Labels) == 1 {
			dep, err := terraformModule(block)
			if err != nil {
				incomplete = append(incomplete, fmt.Sprintf("module.%s: %v", block.Labels[0], err))
			}
			if dep.Raw != "" {
				deps = append(deps, dep)
			}
			continue
		}
		if block.Type != "terraform" || len(block.Labels) != 0 {
			if local := terraformProviderLocalName(block); local != "" {
				implied[local] = true
				if block.Type == "provider" {
					if attr := block.Body.Attributes["version"]; attr != nil {
						if version, ok := terraformLiteralString(attr.Expr); ok && strings.TrimSpace(version) != "" {
							providerVersions[local] = append(providerVersions[local], version)
						} else {
							incomplete = append(incomplete, "provider."+local+".version must be a static non-empty string")
						}
					}
				}
			}
			continue
		}
		if attr := block.Body.Attributes["required_version"]; attr != nil {
			if version, ok := terraformLiteralString(attr.Expr); ok && strings.TrimSpace(version) != "" {
				name := "hashicorp/terraform"
				if strings.HasSuffix(path, ".tofu") {
					name = "opentofu/opentofu"
				}
				deps = append(deps, DependencyReference{PackageType: "generic", Raw: name + "@" + version, Name: name, VersionConstraint: version, SourceGroup: "required_version", Relationship: RelationshipDirect, Scope: ScopeBuild})
			} else {
				incomplete = append(incomplete, "required_version must be a static non-empty string")
			}
		}
		for _, required := range block.Body.Blocks {
			if required.Type != "required_providers" || len(required.Labels) != 0 {
				continue
			}
			for _, local := range slices.Sorted(maps.Keys(required.Body.Attributes)) {
				attr := required.Body.Attributes[local]
				declared[local] = ""
				dep, err := terraformRequirement(local, attr.Expr)
				if err != nil {
					incomplete = append(incomplete, fmt.Sprintf("required_providers.%s: %v", local, err))
					continue
				}
				deps = append(deps, dep)
				declared[local] = dep.Name
			}
		}
	}
	for local := range implied {
		versions := providerVersions[local]
		if len(versions) == 0 {
			if _, exists := declared[local]; !exists {
				deps = append(deps, impliedTerraformProvider(local))
			}
			continue
		}
		for _, version := range versions {
			dep := impliedTerraformProvider(local)
			dep.VersionConstraint = version
			if source := declared[local]; source != "" {
				dep.Name = source
			}
			deps = append(deps, dep)
		}
	}
	if len(deps) == 0 && len(incomplete) == 0 {
		return sourceAnalyzerResult{}, nil
	}
	sortDependencyReferences(deps)
	return semanticAnalyzerResult(deps, incomplete), nil
}

var terraformChartName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]*$`)

func terraformHelmRelease(body *hclsyntax.Body, group string) (DependencyReference, string) {
	chart, repo := body.Attributes["chart"], body.Attributes["repository"]
	if chart == nil || repo == nil || body.Attributes["name"] == nil {
		return DependencyReference{}, ""
	}
	name, ok := terraformLiteralString(chart.Expr)
	if !ok || !terraformChartName.MatchString(name) || strings.HasSuffix(name, ".tgz") {
		return DependencyReference{}, group + ".chart is not a static chart name"
	}
	repository, ok := terraformLiteralString(repo.Expr)
	u, err := url.Parse(repository)
	if !ok || err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" ||
		(u.Scheme != "https" && u.Scheme != "http" && u.Scheme != "oci") {
		return DependencyReference{}, group + ".repository is not a static chart registry"
	}
	dep := DependencyReference{
		PackageType: "generic", Name: name, Raw: name, SourceGroup: group + ".chart",
		OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeRuntime,
		Attributes: map[string]string{"source_url": repository},
	}
	if attr := body.Attributes["version"]; attr != nil {
		version, ok := terraformLiteralString(attr.Expr)
		if !ok || strings.TrimSpace(version) == "" {
			return dep, group + ".version is not a static version constraint"
		}
		dep.VersionConstraint = strings.TrimSpace(version)
		dep.Raw += "@" + dep.VersionConstraint
	}
	return dep, ""
}

// A build names its output image, not a registry dependency.
func terraformImageBuild(body *hclsyntax.Body) bool {
	if body.Attributes["build"] != nil {
		return true
	}
	return slices.ContainsFunc(body.Blocks, func(b *hclsyntax.Block) bool {
		return b.Type == "build" || (b.Type == "dynamic" && len(b.Labels) == 1 && b.Labels[0] == "build")
	})
}

func terraformPodSpecPath(kind string) []string {
	switch strings.TrimSuffix(kind, "_v1") {
	case "kubernetes_pod":
		return []string{"spec"}
	case "kubernetes_cron_job":
		return []string{"spec", "job_template", "spec", "template", "spec"}
	case "kubernetes_deployment", "kubernetes_stateful_set", "kubernetes_daemonset", "kubernetes_daemon_set", "kubernetes_job", "kubernetes_replication_controller":
		return []string{"spec", "template", "spec"}
	}
	return nil
}

// Follow only the pod spec of a supported resource. Other nested blocks can
// contain unrelated attributes named image.
func terraformPodContainers(body *hclsyntax.Body, group string, path []string, visit func(*hclsyntax.Body, string, string)) {
	var containers, initContainers int
	for _, block := range body.Blocks {
		if len(block.Labels) != 0 {
			continue
		}
		if len(path) > 0 {
			if block.Type == path[0] {
				terraformPodContainers(block.Body, group+"."+block.Type, path[1:], visit)
			}
			continue
		}
		switch block.Type {
		case "container":
			visit(block.Body, fmt.Sprintf("%s.container[%d]", group, containers), "image")
			containers++
		case "init_container":
			visit(block.Body, fmt.Sprintf("%s.init_container[%d]", group, initContainers), "image")
			initContainers++
		}
	}
}

// A Docker image ID identifies local content without a registry repository.
var terraformImageID = regexp.MustCompile(`^(?:sha256:)?[[:xdigit:]]{64}$`)

func terraformContainerImage(expr hclsyntax.Expression, group string) (DependencyReference, bool) {
	raw, ok := terraformLiteralString(expr)
	if !ok || terraformImageID.MatchString(raw) {
		return DependencyReference{}, false
	}
	dep, ok := dockerImageDependency(raw)
	if _, err := reference.Parse(raw); err != nil || !ok {
		return DependencyReference{}, false
	}
	dep.SourceGroup = group
	dep.Relationship = RelationshipDirect
	dep.Scope = ScopeRuntime
	return dep, true
}

func terraformRequirement(local string, expr hclsyntax.Expression) (DependencyReference, error) {
	source := "hashicorp/" + local
	version, legacy := terraformLiteralString(expr)
	if !legacy {
		// Decode fields separately because configuration_aliases contains traversals.
		fields, diags := hcl.ExprMap(expr)
		if diags.HasErrors() {
			return DependencyReference{}, fmt.Errorf("expected a provider object or version string")
		}
		for _, field := range fields {
			key := hcl.ExprAsKeyword(field.Key)
			if key == "" {
				key, _ = terraformLiteralString(field.Key)
			}
			if key != "source" && key != "version" {
				continue
			}
			value, ok := terraformLiteralString(field.Value)
			if !ok || strings.TrimSpace(value) == "" {
				return DependencyReference{}, fmt.Errorf("%s must be a static non-empty string", key)
			}
			if key == "source" {
				source = value
			} else {
				version = value
			}
		}
	}
	raw := source
	if version != "" {
		raw += "@" + version
	}
	return DependencyReference{
		PackageType: "generic", Raw: raw, Name: strings.ToLower(source), VersionConstraint: version,
		SourceGroup: "required_providers", OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeRuntime,
		Attributes: map[string]string{"declared_name": local},
	}, nil
}

func terraformProviderLocalName(block *hclsyntax.Block) string {
	switch block.Type {
	case "provider":
		if len(block.Labels) == 1 {
			return block.Labels[0]
		}
	case "resource", "data", "ephemeral":
		if len(block.Labels) != 2 {
			return ""
		}
		if attr := block.Body.Attributes["provider"]; attr != nil {
			traversal, diags := hcl.AbsTraversalForExpr(attr.Expr)
			if !diags.HasErrors() {
				return traversal.RootName()
			}
			if ref, ok := terraformLiteralString(attr.Expr); ok {
				local, _, _ := strings.Cut(ref, ".")
				return local
			}
			return ""
		}
		local, _, _ := strings.Cut(block.Labels[0], "_")
		return local
	}
	return ""
}

func impliedTerraformProvider(local string) DependencyReference {
	dep := DependencyReference{
		PackageType: "generic", Raw: local, Name: "hashicorp/" + local, SourceGroup: "implied_providers",
		OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeRuntime,
		Attributes: map[string]string{"declared_name": local},
	}
	if local == "terraform" {
		dep.Name = "terraform.io/builtin/terraform"
		dep.OriginKind = ""
	}
	return dep
}

// Provider local names are scoped to a module, which can span sibling files.
func resolveTerraformProviders(sources []DependencySourceResult) []DependencySourceResult {
	type key struct{ dir, local string }
	declared := make(map[key]string)
	for _, source := range sources {
		if source.Detector != "terraform-providers" {
			continue
		}
		for _, dep := range source.Dependencies {
			if dep.SourceGroup == "required_providers" {
				declared[key{repositoryParent(source.Path), dep.Attributes["declared_name"]}] = dep.Name
			}
		}
	}
	kept := sources[:0]
	for i := range sources {
		source := &sources[i]
		if source.Detector == "terraform-providers" && len(source.Dependencies) > 0 {
			dir := repositoryParent(source.Path)
			deps := source.Dependencies[:0]
			for _, dep := range source.Dependencies {
				if dep.SourceGroup == "implied_providers" {
					if name, ok := declared[key{dir, dep.Attributes["declared_name"]}]; ok {
						if dep.VersionConstraint == "" {
							continue
						}
						dep.Name = name
					}
				}
				deps = append(deps, dep)
			}
			source.Dependencies = deps
			sortDependencyReferences(deps)
			if len(source.Dependencies) == 0 {
				if len(source.Diagnostics) == 0 {
					continue
				}
				source.Analysis.Extraction = ExtractionUnsupported
			}
		}
		kept = append(kept, *source)
	}
	return kept
}
