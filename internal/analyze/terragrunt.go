package analyze

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/hashicorp/hcl/v2"
	"github.com/hashicorp/hcl/v2/hclsyntax"
)

type terragruntConfig struct{}
type terragruntParser struct{}

func newTerragruntParser(terragruntConfig) (sourceAnalyzer, error) {
	return terragruntParser{}, nil
}

func (terragruntParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	file, diags := hclsyntax.ParseConfig(content, path, hcl.InitialPos)
	if diags.HasErrors() {
		return sourceAnalyzerResult{}, fmt.Errorf("parse Terragrunt %q: %s", path, diags.Error())
	}
	var source, version *hclsyntax.Attribute
	for _, block := range file.Body.(*hclsyntax.Body).Blocks {
		if block.Type != "terraform" || len(block.Labels) != 0 {
			continue
		}
		if attr := block.Body.Attributes["source"]; attr != nil {
			if source != nil {
				return semanticAnalyzerResult(nil, []string{"multiple terraform.source declarations"}), nil
			}
			source = attr
			version = block.Body.Attributes["version"]
		}
	}
	if source == nil {
		return sourceAnalyzerResult{}, nil
	}
	raw, ok := terraformLiteralString(source.Expr)
	if ok {
		if dep, ok := terragruntModule(raw); ok {
			incomplete := []string{}
			if version != nil {
				constraint, literal := terraformLiteralString(version.Expr)
				switch {
				case dep.OriginKind != OriginRegistry:
					incomplete = append(incomplete, "terraform.version requires a tfr:// source")
				case dep.VersionConstraint != "":
					dep.VersionConstraint = ""
					incomplete = append(incomplete, "terraform.version conflicts with the source version query")
				case !literal || strings.TrimSpace(constraint) == "":
					incomplete = append(incomplete, "terraform.version is not a supported static constraint")
				default:
					dep.VersionConstraint = constraint
				}
			}
			return semanticAnalyzerResult([]DependencyReference{dep}, incomplete), nil
		}
	}
	return semanticAnalyzerResult(nil, []string{"terraform.source is not a supported static module address"}), nil
}

var terragruntAddress = regexp.MustCompile(`^[a-zA-Z0-9_-]+/[a-zA-Z0-9_-]+/[a-zA-Z0-9_-]+$`)

func terragruntModule(raw string) (DependencyReference, bool) {
	dep := DependencyReference{PackageType: "generic", Raw: raw, SourceGroup: "terraform.source", Relationship: RelationshipDirect, Scope: ScopeRuntime}
	if strings.HasPrefix(raw, "./") || strings.HasPrefix(raw, "../") {
		dep.OriginKind = OriginPath
		dep.Attributes = map[string]string{"source_path": raw}
		return dep, true
	}
	if !strings.HasPrefix(raw, "tfr://") {
		return DependencyReference{}, false
	}
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.Fragment != "" || !strings.HasPrefix(u.Path, "/") || u.RawPath != "" {
		return DependencyReference{}, false
	}
	name, subdir, hasSubdir := strings.Cut(u.Path[1:], "//")
	if !terragruntAddress.MatchString(name) || hasSubdir && subdir == "" {
		return DependencyReference{}, false
	}
	if u.Host != "" && !strings.EqualFold(u.Host, "registry.terraform.io") {
		name = u.Host + "/" + name
		if !terraformRegistryModule.MatchString(name) {
			return DependencyReference{}, false
		}
	}
	params, err := url.ParseQuery(u.RawQuery)
	if err != nil || len(params) > 0 && (len(params) != 1 || len(params["version"]) != 1 || strings.TrimSpace(params.Get("version")) == "") {
		return DependencyReference{}, false
	}
	dep.OriginKind = OriginRegistry
	dep.Name = name
	dep.VersionConstraint = params.Get("version")
	if hasSubdir {
		dep.Attributes = map[string]string{"source_path": subdir}
	}
	return dep, true
}
