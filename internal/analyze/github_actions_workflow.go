package analyze

import (
	"bytes"
	_ "crypto/sha256"
	_ "crypto/sha512"
	"fmt"
	"io"
	"regexp"
	"strings"

	"github.com/distribution/reference"
	"go.yaml.in/yaml/v4"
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
	type workflowDocument struct {
		Defaults githubActionsDefaults
		Jobs     map[string]struct {
			Defaults  githubActionsDefaults
			Uses      string
			Steps     []any
			Container any
			Services  any
		}
	}
	var workflow workflowDocument
	var incomplete []string
	decoder := yaml.NewDecoder(bytes.NewReader(content))
	node, err := decodeActionsDocument(decoder, &workflow)
	if err != nil && node != nil {
		incomplete = dropDuplicateStepEnv(node)
		if len(incomplete) > 0 {
			workflow = workflowDocument{}
			err = node.Decode(&workflow)
		}
	}
	if err != nil && !p.forge {
		if deps := p.templateStepActions(path, content); len(deps) > 0 {
			return semanticAnalyzerResult(deps, []string{"workflow contains template syntax: only literal step actions were extracted"}), nil
		}
	}
	if err != nil && node == nil && !p.forge && !p.template {
		if clean := recoverWorkflowStructure(content); clean != nil {
			if deps := p.literalStepActions(clean); len(deps) > 0 {
				return semanticAnalyzerResult(deps, []string{fmt.Sprintf("invalid workflow YAML (%v): only literal actions recovered after skipping malformed blocks", err)}), nil
			}
		}
	}
	if err != nil {
		return sourceAnalyzerResult{}, fmt.Errorf("parse GitHub Actions workflow %q: %w", path, err)
	}
	if p.forge && len(workflow.Jobs) == 0 {
		return sourceAnalyzerResult{}, nil
	}
	if p.template {
		if githubYAMLField(node, "on") == nil {
			return p.templateModule(node)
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
	var local localSetup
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
		stepNodes := githubYAMLField(jobNode, "steps")
		if !p.forge && !p.template {
			local.collect(stepNodes, group+".steps", nil)
			local.collectWorkflowSteps(node, jobNode, uses, group)
		}
		steps, messages := p.stepDependencies(job.Steps, stepNodes, group+".steps", shell)
		dependencies = append(dependencies, steps...)
		incomplete = append(incomplete, messages...)
		images, messages := githubActionsWorkflowContainerDependencies(job.Container, job.Services, group)
		dependencies = append(dependencies, images...)
		incomplete = append(incomplete, messages...)
	}
	if !p.forge && !p.template {
		for {
			var doc yaml.Node
			err := decoder.Decode(&doc)
			if err == io.EOF {
				break
			}
			if err != nil {
				incomplete = append(incomplete, fmt.Sprintf("invalid trailing workflow YAML: %v", err))
				break
			}
			if len(doc.Content) == 0 || doc.Content[0].ShortTag() == "!!null" {
				continue
			}
			incomplete = append(incomplete, fmt.Sprintf("additional YAML document at line %d: only literal workflow step actions are supported", doc.Line))
			dependencies = append(dependencies, p.documentStepActions(doc.Content[0])...)
		}
	}
	sortDependencyReferences(dependencies)
	result := semanticAnalyzerResult(dependencies, incomplete)
	if len(local.calls) > 0 || len(local.forwards) > 0 {
		result.localSetup = &local
	}
	return result, nil
}

// Template modules contain named step lists. Keep their references on the
// defining file and never expand includes in consumer workflows.
func (p githubActionsWorkflowParser) templateModule(root *yaml.Node) (sourceAnalyzerResult, error) {
	marker := githubYAMLField(root, "_module")
	if marker == nil || marker.ShortTag() != "!!bool" || !strings.EqualFold(marker.Value, "true") {
		return sourceAnalyzerResult{}, nil
	}
	var dependencies []DependencyReference
	var incomplete []string
	for i := 0; i < len(root.Content); i += 2 {
		name := root.Content[i].Value
		list := githubYAMLTarget(root.Content[i+1])
		if list == nil || list.Kind != yaml.SequenceNode || name == "" {
			continue
		}
		var steps []any
		if err := list.Decode(&steps); err != nil {
			return sourceAnalyzerResult{}, err
		}
		deps, messages := p.stepDependencies(steps, list, name, "")
		dependencies = append(dependencies, deps...)
		incomplete = append(incomplete, messages...)
	}
	if len(dependencies) == 0 && len(incomplete) == 0 {
		return sourceAnalyzerResult{}, nil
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
		ref := strings.TrimPrefix(image, "docker://")
		dependency, ok := dockerImageDependency(ref)
		if _, err := reference.Parse(ref); err != nil || !ok {
			incomplete = append(incomplete, fmt.Sprintf("%s could not be parsed as a Docker image: %s", location, image))
			return
		}
		dependency.Raw = image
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

// Step environment variables do not participate in dependency extraction.
// Discard both conflicting entries and retry normal validation of all other keys.
func dropDuplicateStepEnv(root *yaml.Node) []string {
	jobs := githubYAMLField(root, "jobs")
	if jobs == nil || jobs.Kind != yaml.MappingNode {
		return nil
	}
	var warnings []string
	for i := 0; i < len(jobs.Content); i += 2 {
		steps := githubYAMLField(jobs.Content[i+1], "steps")
		if steps == nil || steps.Kind != yaml.SequenceNode {
			continue
		}
		for _, step := range steps.Content {
			if step.Kind != yaml.MappingNode || step.Anchor != "" {
				continue
			}
			var fields []*yaml.Node
			count := 0
			for j := 0; j < len(step.Content); j += 2 {
				if step.Content[j].Value == "env" {
					count++
					continue
				}
				fields = append(fields, step.Content[j], step.Content[j+1])
			}
			if count > 1 {
				step.Content = fields
				warnings = append(warnings, fmt.Sprintf("line %d: duplicate step env keys ignored", step.Line))
			}
		}
	}
	return warnings
}

// Keep the YAML structure and line boundaries. Never render template code
// or combine setup inputs from mutually exclusive branches.
var cookiecutterControl = regexp.MustCompile(`(?m)^[ \t]*{%-?\s*(?:(?:if|elif|for)[ \t]+[^%\r\n]+|else|endif|endfor)[ \t]*-?%}[ \t]*\r?$`)

var quteControl = regexp.MustCompile(`(?m)^[ \t]*\{(?:#if [^{}\r\n]+|#else|/if)\}[ \t]*\r?$`)
var quteField = regexp.MustCompile(`\{[a-zA-Z_][\w.]*\}`)
var bareSecret = regexp.MustCompile(`(?m):[ \t]+\{\{[ \t]*secrets\.[\w-]+[ \t]*\}\}[ \t]*\r?$`)

func (p githubActionsWorkflowParser) templateStepActions(path string, content []byte) []DependencyReference {
	// Mask substitutions so they cannot join fragments into a literal action.
	var clean []byte
	switch {
	case bytes.Contains(content, []byte("cookiecutter.")):
		clean = cookiecutterControl.ReplaceAll(content, nil)
		clean = bytes.ReplaceAll(clean, []byte("{% raw %}"), []byte("$"))
		clean = bytes.ReplaceAll(clean, []byte("{% endraw %}"), []byte("$"))
	case strings.HasSuffix(path, ".tpl.qute.yml") || strings.HasSuffix(path, ".tpl.qute.yaml"):
		clean = quteControl.ReplaceAll(content, nil)
		clean = quteField.ReplaceAllLiteral(clean, []byte("$"))
	case bytes.HasPrefix(bytes.TrimSpace(content), []byte("{{{{raw}}}}")):
		body := bytes.TrimPrefix(bytes.TrimSpace(content), []byte("{{{{raw}}}}"))
		body, ok := bytes.CutSuffix(body, []byte("{{{{/raw}}}}"))
		if !ok || bytes.Contains(body, []byte("{{{{")) {
			return nil
		}
		clean = body
	case bytes.Contains(content, []byte("secrets.")):
		clean = bareSecret.ReplaceAllLiteral(content, []byte(": $"))
	}
	if len(clean) == 0 || bytes.Equal(clean, content) {
		return nil
	}
	return p.literalStepActions(clean)
}

// On a syntax error, retry the YAML parser without the bodies of block-style
// triggers, inputs and misindented shell steps. Keep line numbers intact.
func recoverWorkflowStructure(content []byte) []byte {
	var clean []byte
	skipIndent := -1
	namedStep := -1
	offset := 0
	for line := range bytes.SplitSeq(content, []byte("\n")) {
		start := offset
		offset += len(line) + 1
		body := bytes.TrimLeft(line, " ")
		indent := len(line) - len(body)
		if len(body) == 0 || body[0] == '#' {
			continue
		}
		// A sibling of "- name:" must align with "name:". A deeper shell
		// field cannot be a sibling, so discard that step body as a unit.
		if namedStep >= 0 && indent > namedStep+2 && (bytes.HasPrefix(body, []byte("working-directory:")) || bytes.HasPrefix(body, []byte("run:"))) {
			skipIndent = namedStep
		}
		namedStep = -1
		if indent > skipIndent && skipIndent >= 0 {
			if clean == nil {
				clean = bytes.Clone(content)
			}
			for i := start; i < start+len(line); i++ {
				clean[i] = ' '
			}
			continue
		}
		skipIndent = -1
		if bytes.HasPrefix(body, []byte("- name: ")) {
			namedStep = indent
		}
		key := string(bytes.TrimSpace(body))
		if (indent == 0 && key == "on:") || (indent > 0 && key == "with:") {
			skipIndent = indent
		}
	}
	return clean
}

func (p githubActionsWorkflowParser) literalStepActions(clean []byte) []DependencyReference {
	var document yaml.Node
	if err := yaml.Unmarshal(clean, &document); err != nil || len(document.Content) == 0 {
		return nil
	}
	return p.documentStepActions(document.Content[0])
}

func (p githubActionsWorkflowParser) documentStepActions(root *yaml.Node) []DependencyReference {
	var doc struct {
		Jobs map[string]struct {
			Steps []struct{ Uses string }
		}
	}
	if err := root.Decode(&doc); err != nil {
		return nil
	}
	var deps []DependencyReference
	for id, job := range doc.Jobs {
		steps := githubYAMLField(root, "jobs", id, "steps")
		if steps == nil || steps.Kind != yaml.SequenceNode || len(steps.Content) != len(job.Steps) {
			continue
		}
		for i, step := range job.Steps {
			if strings.ContainsAny(step.Uses, "$\n{}") {
				continue
			}
			if dep, ok := p.actionDependency(step.Uses, "jobs."+id+".steps"); ok {
				addGitHubVersionComment(&dep, githubYAMLField(steps.Content[i], "uses"))
				deps = append(deps, dep)
			}
		}
	}
	sortDependencyReferences(deps)
	return deps
}
