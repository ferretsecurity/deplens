package analyze

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/hashicorp/hcl/v2/hclsyntax"
)

var terraformRegistryModule = regexp.MustCompile(`^(?:[a-zA-Z0-9.-]+\.[a-zA-Z0-9-]+(?::[0-9]+)?/)?[a-zA-Z0-9_-]+/[a-zA-Z0-9_-]+/[a-zA-Z0-9_-]+$`)

func terraformModule(block *hclsyntax.Block) (DependencyReference, error) {
	attr := block.Body.Attributes["source"]
	if attr == nil {
		return DependencyReference{}, fmt.Errorf("missing source")
	}
	raw, ok := terraformLiteralString(attr.Expr)
	if !ok || strings.TrimSpace(raw) == "" {
		return DependencyReference{}, fmt.Errorf("source must be a static non-empty string")
	}
	dep := DependencyReference{PackageType: "generic", Raw: raw, SourceGroup: "module", Relationship: RelationshipDirect, Scope: ScopeRuntime, Attributes: map[string]string{"declared_name": block.Labels[0]}}
	if strings.HasPrefix(raw, "./") || strings.HasPrefix(raw, "../") || strings.HasPrefix(raw, "/") {
		dep.OriginKind = OriginPath
		dep.Attributes["source_path"] = raw
		return dep, nil
	}
	source, query, _ := strings.Cut(raw, "?")
	transport, sourceURL, explicit := strings.Cut(source, "::")
	if !explicit {
		sourceURL = source
		transport = ""
	}
	// The // delimiter follows the package address, never the URL scheme.
	prefix := ""
	if scheme, rest, found := strings.Cut(sourceURL, "://"); found {
		sourceURL = rest
		prefix = scheme + "://"
	}
	address, subdir, _ := strings.Cut(sourceURL, "//")
	if subdir != "" {
		dep.Attributes["source_path"] = subdir
	}
	switch {
	case transport == "git" || (prefix == "" && !explicit && (strings.HasPrefix(address, "github.com/") || strings.HasPrefix(address, "bitbucket.org/") || strings.HasPrefix(address, "git@"))):
		dep.OriginKind = OriginGit
		dep.Attributes["source_url"] = prefix + address
		hostPath := address
		if user, rest, ok := strings.Cut(address, "@"); ok && !strings.Contains(user, "/") {
			hostPath = rest
		}
		dep.Name = strings.TrimSuffix(hostPath, ".git")
		if prefix == "" && strings.HasPrefix(address, "git@") {
			dep.Name = strings.Replace(dep.Name, ":", "/", 1)
		}
		if values, err := url.ParseQuery(query); err == nil && values.Get("ref") != "" {
			dep.Attributes["source_ref"] = values.Get("ref")
		}
	case prefix != "" || explicit:
		dep.OriginKind = OriginURL
		dep.Attributes["source_url"] = raw
	case terraformRegistryModule.MatchString(address):
		dep.OriginKind = OriginRegistry
		dep.Name = address
		if version := block.Body.Attributes["version"]; version != nil {
			value, ok := terraformLiteralString(version.Expr)
			if !ok || strings.TrimSpace(value) == "" {
				return dep, fmt.Errorf("version must be a static non-empty string")
			}
			dep.VersionConstraint = value
		}
	default:
		return DependencyReference{}, fmt.Errorf("unsupported module source")
	}
	return dep, nil
}
