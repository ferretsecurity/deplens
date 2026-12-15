package analyze

import (
	_ "crypto/sha256"
	_ "crypto/sha512"
	"fmt"
	"strings"

	"github.com/distribution/reference"
)

type githubActionsWorkflowMatcherConfig struct {
	Forge    bool `yaml:"forge"`
	Template bool `yaml:"template"`
}
type githubActionsWorkflowParser struct{ forge, template bool }

type githubActionsDefaults struct{ Run struct{ Shell string } }

func newGithubActionsWorkflowParser(config githubActionsWorkflowMatcherConfig) (sourceAnalyzer, error) {
	return githubActionsWorkflowParser{forge: config.Forge, template: config.Template}, nil
}

func (p githubActionsWorkflowParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	var workflow struct {
		Defaults githubActionsDefaults
		Jobs     map[string]struct {
			Defaults  githubActionsDefaults
			Uses      string
			Steps     []any
			Container any
			Services  any
		}
	}
	node, err := decodeGitHubActionsYAML(content, &workflow)
	if err != nil {
		return sourceAnalyzerResult{}, fmt.Errorf("parse GitHub Actions workflow %q: %w", path, err)
	}
	if p.forge && len(workflow.Jobs) == 0 {
		return sourceAnalyzerResult{}, nil
	}
	if p.template {
		if githubYAMLField(node, "on") == nil {
			return sourceAnalyzerResult{}, nil
		}
		hasJob := false
		for _, job := range workflow.Jobs {
			if len(job.Steps) > 0 || strings.TrimSpace(job.Uses) != "" {
				hasJob = true
				break
			}
		}
		if !hasJob {
			return sourceAnalyzerResult{}, nil
		}
	}
	var dependencies []DependencyReference
	var incomplete []string
	jobsNode := githubYAMLField(node, "jobs")
	for _, id := range sortedStringKeys(workflow.Jobs) {
		job := workflow.Jobs[id]
		jobNode := githubYAMLField(jobsNode, id)
		group := "jobs." + id
		uses := strings.TrimSpace(job.Uses)
		if dep, ok := p.repositoryDependency(uses, group+".uses"); ok && p.isReusableWorkflow(dep) {
			addGitHubVersionComment(&dep, githubYAMLField(jobNode, "uses"))
			dependencies = append(dependencies, dep)
		}
		shell := job.Defaults.Run.Shell
		if shell == "" {
			shell = workflow.Defaults.Run.Shell
		}
		steps, messages := p.stepDependencies(job.Steps, githubYAMLField(jobNode, "steps"), group+".steps", shell)
		dependencies = append(dependencies, steps...)
		incomplete = append(incomplete, messages...)
		images, messages := githubActionsWorkflowContainerDependencies(job.Container, job.Services, group)
		dependencies = append(dependencies, images...)
		incomplete = append(incomplete, messages...)
	}
	sortDependencyReferences(dependencies)
	return semanticAnalyzerResult(dependencies, incomplete), nil
}

func githubActionsWorkflowContainerDependencies(container, rawServices any, group string) ([]DependencyReference, []string) {
	var dependencies []DependencyReference
	var incomplete []string
	addImage := func(value any, location string) {
		image, ok := value.(string)
		if !ok || strings.TrimSpace(image) == "" {
			incomplete = append(incomplete, location+" is not a non-empty string")
			return
		}
		image = strings.TrimSpace(image)
		if strings.Contains(image, "$") {
			incomplete = append(incomplete, fmt.Sprintf("%s contains unresolved interpolation: %s", location, image))
			return
		}
		dependency, ok := dockerImageDependency(image)
		if _, err := reference.Parse(image); err != nil || !ok {
			incomplete = append(incomplete, fmt.Sprintf("%s could not be parsed as a Docker image: %s", location, image))
			return
		}
		dependency.SourceGroup = location
		dependency.Relationship = RelationshipDirect
		dependency.Scope = ScopeRuntime
		dependencies = append(dependencies, dependency)
	}
	if container != nil {
		if fields, ok := asStringMap(container); ok {
			addImage(fields["image"], group+".container.image")
		} else {
			addImage(container, group+".container")
		}
	}
	if rawServices != nil {
		services, ok := asStringMap(rawServices)
		if !ok {
			incomplete = append(incomplete, group+".services is not a mapping")
		} else {
			for _, name := range sortedStringKeys(services) {
				location := group + ".services." + name
				service, ok := asStringMap(services[name])
				if !ok {
					incomplete = append(incomplete, location+" is not a mapping")
					continue
				}
				addImage(service["image"], location+".image")
			}
		}
	}
	return dependencies, incomplete
}

func (p githubActionsWorkflowParser) isReusableWorkflow(dep DependencyReference) bool {
	path := dep.Attributes["source_path"]
	if dep.OriginKind == OriginPath {
		path = strings.TrimPrefix(path, "./")
	}
	filename, ok := strings.CutPrefix(path, ".github/workflows/")
	if p.forge && !ok {
		filename, ok = strings.CutPrefix(path, ".forgejo/workflows/")
		if !ok {
			filename, ok = strings.CutPrefix(path, ".gitea/workflows/")
		}
	}
	return ok && !strings.Contains(filename, "/") && (strings.HasSuffix(filename, ".yml") || strings.HasSuffix(filename, ".yaml"))
}
