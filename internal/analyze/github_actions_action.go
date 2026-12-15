package analyze

import (
	"bytes"
	"fmt"
	"io"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/distribution/reference"
	"go.yaml.in/yaml/v4"
)

type githubActionsActionParser struct{}

func newGithubActionsActionParser(githubActionsActionMatcherConfig) (sourceAnalyzer, error) {
	return githubActionsActionParser{}, nil
}

func (githubActionsActionParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	var document any
	node, err := decodeGitHubActionsYAML(content, &document)
	if err != nil {
		return sourceAnalyzerResult{}, fmt.Errorf("parse GitHub Action metadata %q: %w", path, err)
	}

	root, ok := asStringMap(document)
	if !ok {
		return sourceAnalyzerResult{}, nil
	}
	runs, ok := asStringMap(root["runs"])
	if !ok {
		return sourceAnalyzerResult{}, nil
	}
	using, ok := runs["using"].(string)
	if !ok || strings.TrimSpace(using) == "" {
		return sourceAnalyzerResult{}, nil
	}

	steps, _ := runs["steps"].([]any)
	dir := "/" + filepath.ToSlash(filepath.Clean(path))
	parser := githubActionsWorkflowParser{forge: strings.Contains(dir, "/.forgejo/") || strings.Contains(dir, "/.gitea/")}
	dependencies, incomplete := parser.stepDependencies(steps, githubYAMLField(node, "runs", "steps"), "runs.steps", "")
	if using == "docker" {
		raw, _ := runs["image"].(string)
		raw = strings.TrimSpace(raw)
		if image, ok := strings.CutPrefix(raw, "docker://"); ok {
			dep, parsed := (githubActionsWorkflowParser{}).actionDependency(raw, "runs.image")
			if _, err := reference.Parse(image); err != nil || !parsed {
				incomplete = append(incomplete, "runs.image could not be parsed as a Docker image: "+raw)
			} else {
				dependencies = append(dependencies, dep)
			}
		}
	}
	sortDependencyReferences(dependencies)
	result := semanticAnalyzerResult(dependencies, incomplete)
	if !parser.forge && using == "composite" {
		result.localSetup = &localSetup{}
		result.localSetup.collect(githubYAMLField(node, "runs", "steps"), "runs.steps", githubYAMLField(node, "inputs"))
	}
	return result, nil
}

func (p githubActionsWorkflowParser) stepDependencies(steps []any, nodes *yaml.Node, group, defaultShell string) ([]DependencyReference, []string) {
	dependencies := make([]DependencyReference, 0)
	var incomplete []string
	for index, rawStep := range steps {
		step, ok := asStringMap(rawStep)
		if !ok {
			continue
		}
		var stepNode *yaml.Node
		if nodes != nil && nodes.Kind == yaml.SequenceNode && index < len(nodes.Content) {
			stepNode = nodes.Content[index]
		}
		if parallel, ok := step["parallel"].([]any); ok && step["uses"] == nil && step["run"] == nil {
			nested, messages := p.stepDependencies(parallel, githubYAMLField(stepNode, "parallel"), fmt.Sprintf("%s[%d].parallel", group, index), defaultShell)
			dependencies = append(dependencies, nested...)
			incomplete = append(incomplete, messages...)
			continue
		}
		shell, _ := step["shell"].(string)
		if shell == "" {
			shell = defaultShell
		}
		script, _ := step["run"].(string)
		location := fmt.Sprintf("%s[%d].run", group, index)
		if shell == "" || shell == "bash" || shell == "sh" {
			packages := ciCommandPackages(script, location, commandNPM)
			dependencies = append(dependencies, packages.dependencies...)
			incomplete = append(incomplete, packages.warnings...)
		} else if npmCommandWarningHint.MatchString(script) {
			incomplete = append(incomplete, location+": npm command uses unsupported shell: "+shell)
		}
		uses, ok := step["uses"].(string)
		if !ok {
			continue
		}
		dependency, ok := p.actionDependency(uses, group)
		if ok {
			if p.forge && dependency.OriginKind == OriginGit {
				dependency.PackageType = "generic"
			}
			dependencies = append(dependencies, dependency)
			if stepNode != nil {
				addGitHubVersionComment(&dependencies[len(dependencies)-1], githubYAMLField(stepNode, "uses"))
				dependencies = appendGitHubSetupDependencies(dependencies, dependency, stepNode, group, index)
			}
		} else if strings.HasPrefix(strings.TrimSpace(uses), "docker://") {
			incomplete = append(incomplete, fmt.Sprintf("%s[%d].uses could not be parsed as a Docker image: %s", group, index, strings.TrimSpace(uses)))
		}
	}

	return dependencies, incomplete
}

func (p githubActionsWorkflowParser) actionDependency(raw, group string) (DependencyReference, bool) {
	raw = strings.TrimSpace(raw)
	if image, ok := strings.CutPrefix(raw, "docker://"); ok {
		if strings.Contains(image, "$") {
			return DependencyReference{}, false
		}
		dependency, ok := dockerImageDependency(image)
		if !ok {
			return DependencyReference{}, false
		}
		dependency.Raw = raw
		dependency.SourceGroup = group
		dependency.Relationship = RelationshipDirect
		dependency.Scope = ScopeRuntime
		return dependency, true
	}

	return p.repositoryDependency(raw, group)
}

var forgeEnvRef = regexp.MustCompile(`^\$\{\{[ \t]*env\.[a-zA-Z_][a-zA-Z_0-9]*[ \t]*\}\}$`)

func (p githubActionsWorkflowParser) repositoryDependency(raw, group string) (DependencyReference, bool) {
	if strings.HasPrefix(raw, "./") {
		if strings.Contains(raw, "${{") {
			return DependencyReference{}, false
		}
		return DependencyReference{
			Raw:          raw,
			SourceGroup:  group,
			OriginKind:   OriginPath,
			Relationship: RelationshipDirect,
			Scope:        ScopeRuntime,
			Attributes:   map[string]string{"source_path": raw},
		}, true
	}

	name, ref, hasRef := strings.Cut(raw, "@")
	if !hasRef || name == "" || ref == "" {
		return DependencyReference{}, false
	}

	host := "https://github.com"
	if p.forge {
		// Shorthand actions resolve through the instance's configured host.
		host = ""
		if forgeEnvRef.MatchString(ref) {
			ref = ""
		}
		if strings.ContainsAny(name, "$ \t\n\r") || strings.ContainsAny(ref, "@$ \t\n\r") {
			return DependencyReference{}, false
		}
		if strings.Contains(name, ":") {
			u, err := url.Parse(name)
			if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.RawPath != "" {
				return DependencyReference{}, false
			}
			host = "https://" + u.Host
			name = strings.TrimPrefix(u.Path, "/")
		}
	}
	parts := strings.Split(name, "/")
	if len(parts) < 2 {
		return DependencyReference{}, false
	}
	for _, part := range parts {
		if strings.TrimSpace(part) == "" || (p.forge && (part == "." || part == "..")) {
			return DependencyReference{}, false
		}
	}

	attributes := map[string]string{}
	if ref != "" {
		attributes["source_ref"] = ref
	}
	if host != "" {
		attributes["source_url"] = host + "/" + strings.Join(parts[:2], "/")
	}
	if len(parts) > 2 {
		attributes["source_path"] = strings.Join(parts[2:], "/")
	}

	return DependencyReference{
		Raw:               raw,
		Name:              name,
		VersionConstraint: ref,
		SourceGroup:       group,
		OriginKind:        OriginGit,
		Relationship:      RelationshipDirect,
		Scope:             ScopeRuntime,
		Attributes:        attributes,
	}, true
}

var githubFullSHA = regexp.MustCompile(`^(?:[[:xdigit:]]{40}|[[:xdigit:]]{64})$`)
var githubVersionLabel = regexp.MustCompile(`^[vV]?[0-9]+(?:\.[0-9]+)*(?:-[0-9A-Za-z]+(?:[.-][0-9A-Za-z]+)*)?(?:\+[0-9A-Za-z]+(?:[.-][0-9A-Za-z]+)*)?$`)

func decodeGitHubActionsYAML(content []byte, target any) (*yaml.Node, error) {
	return decodeActionsDocument(yaml.NewDecoder(bytes.NewReader(content)), target)
}

func decodeActionsDocument(decoder *yaml.Decoder, target any) (*yaml.Node, error) {
	var document yaml.Node
	if err := decoder.Decode(&document); err == io.EOF {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	if len(document.Content) == 0 {
		return nil, nil
	}
	root := document.Content[0]
	return root, root.Decode(target)
}

func githubYAMLTarget(node *yaml.Node) *yaml.Node {
	if node != nil && node.Kind == yaml.AliasNode {
		return node.Alias
	}
	return node
}

func githubYAMLField(node *yaml.Node, path ...string) *yaml.Node {
	node = githubYAMLTarget(node)
	for _, key := range path {
		if node == nil || node.Kind != yaml.MappingNode {
			return nil
		}
		fields := node.Content
		node = nil
		for i := 0; i < len(fields); i += 2 {
			if fields[i].Value == key {
				node = githubYAMLTarget(fields[i+1])
				break
			}
		}
	}
	return node
}

// Require an explicit boundary so a suffix such as v2.x cannot become v2.
var githubAnnotatedVersion = regexp.MustCompile(
	`^(v[0-9]+(?:\.[0-9]+)*|[0-9]+\.[0-9]+\.[0-9]+)` +
		`(?:\s*[,;]\s+\S.*|\s+(?:` +
		`@ SDK [0-9]+(?:\.[0-9]+)+|Retry to [a-z]+ .+|` +
		`\([^()]+\)|#\s+\S.*|https://github\.com/\S+|pinned to commit hash|for .+ pinned the tag .+|` +
		`[0-9]{4}-[0-9]{2}-[0-9]{2}|zizmor: ignore\[[^\]]+\]|- @[\w-]+ fork|` +
		`latest(?: version)?(?:, .+| \([^()]+\))?|(?i:deprecated)(?:/EOL)?(?: - .+)?|TODO(?:\([^)]+\))? .+` +
		`))$`)

func addGitHubVersionComment(dep *DependencyReference, uses *yaml.Node) {
	if uses == nil || uses.Kind != yaml.ScalarNode || uses.LineComment == "" || strings.TrimSpace(uses.Value) != dep.Raw {
		return
	}
	if dep.OriginKind != OriginGit || !githubFullSHA.MatchString(dep.Attributes["source_ref"]) {
		return
	}
	label := strings.TrimSpace(strings.TrimPrefix(uses.LineComment, "#"))
	if match := githubAnnotatedVersion.FindStringSubmatch(label); match != nil {
		label = match[1]
	} else if strings.HasPrefix(label, "pin v") {
		label = strings.TrimPrefix(label, "pin ")
	}
	// A ratchet annotation repeats the full action path, including any subpath.
	path, _, _ := strings.Cut(dep.Raw, "@")
	for _, prefix := range []string{"ratchet:" + path + "@", "tag=", "renovate: tag=", "@", "pin @"} {
		if version, ok := strings.CutPrefix(label, prefix); ok {
			label = version
			break
		}
	}
	if githubVersionLabel.MatchString(label) {
		dep.Attributes["version_comment"] = label
	}
}
