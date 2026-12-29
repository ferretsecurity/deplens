package analyze

import (
	"fmt"
	"go/version"
	"regexp"
	"strings"

	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"
)

type goModMatcherConfig struct{}

type goModMatcher struct{}

func newGoModMatcher(raw goModMatcherConfig) (sourceAnalyzer, error) {
	return goModMatcher{}, nil
}

func (m goModMatcher) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	parsed, err := modfile.Parse(path, content, nil)
	var incomplete []string
	if err != nil {
		if body := goTemplateBody(path, content); body != nil {
			incomplete = append(incomplete, fmt.Sprintf("partial go.mod extraction: %v", err))
			parsed, err = body, nil
		}
	}
	if err != nil {
		if header := goModHeader(path, content); header != nil {
			if deps := goBuildRequirements(header); len(deps) > 0 {
				return semanticAnalyzerResult(deps, []string{fmt.Sprintf("partial go.mod extraction: %v", err)}), nil
			}
		}
		return sourceAnalyzerResult{}, fmt.Errorf("parse go.mod file %q: %w", path, err)
	}

	replacements := indexGoReplacements(parsed.Replace)
	dependencies := make([]DependencyReference, 0, len(parsed.Require))
	for _, req := range parsed.Require {
		dep := DependencyReference{
			Raw:     req.Mod.Path,
			Name:    req.Mod.Path,
			Version: req.Mod.Version,
		}
		if target, ok := replacements.target(req.Mod); ok {
			if target.Version == "" {
				dep.Attributes = map[string]string{"replacement_path": target.Path}
			} else {
				dep.Attributes = map[string]string{"replacement_name": target.Path, "replacement_version": target.Version}
			}
		}
		if req.Indirect {
			dep.SourceGroup = "indirect"
		}
		dependencies = append(dependencies, dep)
	}

	dependencies = append(dependencies, goBuildRequirements(parsed)...)
	return semanticAnalyzerResult(dependencies, incomplete), nil
}

// Ignore only a templated module path. The whole remaining file must parse
// without supplying a placeholder value or evaluating template expressions.
var goTemplatePath = regexp.MustCompile(`^module[ \t]+[\w./-]*(?:\{\{[\w. |\t-]+\}\}|\$\{[\w.]+\})[\w./-]*$`)

func goTemplateBody(path string, content []byte) *modfile.File {
	for line := range strings.Lines(string(content)) {
		content = content[len(line):]
		line, _, _ = strings.Cut(line, "//")
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if !goTemplatePath.MatchString(line) {
			return nil
		}
		body, err := modfile.Parse(path, content, nil)
		if err == nil && body.Module == nil && len(body.Require) != 0 {
			return body
		}
		break
	}
	return nil
}

// For other parse errors, only trust literal directives in the header.
func goModHeader(path string, content []byte) *modfile.File {
	var goLine, toolchainLine string
	moduleSeen, body := false, false
	for line := range strings.Lines(string(content)) {
		line, _, _ = strings.Cut(line, "//")
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		if !moduleSeen {
			if len(fields) != 2 || fields[0] != "module" || strings.ContainsAny(fields[1], "()`\"") {
				return nil
			}
			moduleSeen = true
			continue
		}
		var target *string
		switch fields[0] {
		case "module":
			return nil
		case "go":
			target = &goLine
		case "toolchain":
			target = &toolchainLine
		default:
			body = true
			continue
		}
		// Reject duplicate directives even if they occur after the header.
		if *target != "" {
			return nil
		}
		if !body {
			if len(fields) != 2 {
				return nil
			}
			*target = line
		}
	}
	if goLine == "" && toolchainLine == "" {
		return nil
	}
	parsed, err := modfile.Parse(path, []byte(goLine+"\n"+toolchainLine), nil)
	if err != nil {
		return nil
	}
	return parsed
}

func goBuildRequirements(parsed *modfile.File) []DependencyReference {
	var dependencies []DependencyReference
	if parsed.Go != nil {
		dependencies = append(dependencies, DependencyReference{
			PackageType: "generic", Name: "go", Raw: "go " + parsed.Go.Version,
			SourceGroup: "go", VersionConstraint: ">= " + parsed.Go.Version,
			Scope: ScopeBuild, Relationship: RelationshipDirect,
		})
	}
	if tool := parsed.Toolchain; tool != nil && version.IsValid(tool.Name) {
		dependencies = append(dependencies, DependencyReference{
			PackageType: "generic", Name: "go", Raw: "toolchain " + tool.Name,
			SourceGroup: "toolchain", Version: strings.TrimPrefix(tool.Name, "go"),
			Scope: ScopeBuild, Relationship: RelationshipDirect,
		})
	}
	return dependencies
}

type goReplacements map[module.Version]module.Version

func indexGoReplacements(directives []*modfile.Replace) goReplacements {
	replacements := make(goReplacements, len(directives))
	for _, directive := range directives {
		replacements[directive.Old] = directive.New
	}
	return replacements
}

func (r goReplacements) target(required module.Version) (module.Version, bool) {
	if target, ok := r[required]; ok {
		return target, true
	}
	target, ok := r[module.Version{Path: required.Path}]
	return target, ok
}
