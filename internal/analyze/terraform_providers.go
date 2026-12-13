package analyze

import (
	"fmt"
	"strings"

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
	for _, block := range file.Body.(*hclsyntax.Body).Blocks {
		if block.Type != "terraform" || len(block.Labels) != 0 {
			continue
		}
		for _, required := range block.Body.Blocks {
			if required.Type != "required_providers" || len(required.Labels) != 0 {
				continue
			}
			for local, attr := range required.Body.Attributes {
				dep, err := terraformRequirement(local, attr.Expr)
				if err != nil {
					incomplete = append(incomplete, fmt.Sprintf("required_providers.%s: %v", local, err))
					continue
				}
				deps = append(deps, dep)
			}
		}
	}
	if len(deps) == 0 && len(incomplete) == 0 {
		return sourceAnalyzerResult{}, nil
	}
	sortDependencyReferences(deps)
	return semanticAnalyzerResult(deps, incomplete), nil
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
