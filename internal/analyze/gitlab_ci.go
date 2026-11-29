package analyze

import (
	"bytes"
	"fmt"
	"io"
	"strings"

	"github.com/distribution/reference"
	"go.yaml.in/yaml/v3"
)

type gitlabCIConfig struct{}
type gitlabCIParser struct{}

func newGitlabCIParser(gitlabCIConfig) (sourceAnalyzer, error) {
	return gitlabCIParser{}, nil
}

func (gitlabCIParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	var dependencies []DependencyReference
	var incomplete []string
	recognized := false
	addImage := func(value any, location string) {
		if fields, ok := asStringMap(value); ok {
			value = fields["name"]
			location += ".name"
		}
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
		dep, ok := dockerImageDependency(image)
		if _, err := reference.Parse(image); err != nil || !ok {
			incomplete = append(incomplete, fmt.Sprintf("%s could not be parsed as a Docker image: %s", location, image))
			return
		}
		dep.SourceGroup = location
		dep.Relationship = RelationshipDirect
		dep.Scope = ScopeRuntime
		dependencies = append(dependencies, dep)
	}
	addFields := func(fields map[string]any, prefix string) {
		for _, field := range []string{"before_script", "script", "after_script"} {
			if field == "script" && (prefix == "" || prefix == "default.") {
				continue
			}
			npm, warnings := ciNPMPackages(fields[field], prefix+field)
			if len(npm) > 0 || len(warnings) > 0 {
				recognized = true
			}
			dependencies = append(dependencies, npm...)
			incomplete = append(incomplete, warnings...)
			deps := gitlabScriptPackages(fields[field], prefix+field)
			if len(deps) > 0 {
				recognized = true
				dependencies = append(dependencies, deps...)
			}
		}
		if image, exists := fields["image"]; exists {
			recognized = true
			if image != nil {
				addImage(image, prefix+"image")
			}
		}
		if rawServices, exists := fields["services"]; exists && rawServices != nil {
			recognized = true
			services, ok := rawServices.([]any)
			if !ok {
				incomplete = append(incomplete, prefix+"services is not a list")
				return
			}
			for i, service := range services {
				addImage(service, fmt.Sprintf("%sservices[%d]", prefix, i))
			}
		}
	}
	decoder := yaml.NewDecoder(bytes.NewReader(content))
	for {
		var document yaml.Node
		if err := decoder.Decode(&document); err != nil {
			if err == io.EOF {
				break
			}
			return sourceAnalyzerResult{}, fmt.Errorf("parse GitLab CI file %q: %w", path, err)
		}
		rootNode := document.Content[0]
		if rootNode.Kind == yaml.MappingNode {
			// A pipeline may reuse a hidden job name for distinct YAML anchors.
			// Keep its last declaration. Aliases still point to their original nodes.
			last := make(map[string]int)
			for i := 0; i < len(rootNode.Content); i += 2 {
				if key := rootNode.Content[i]; key.ShortTag() == "!!str" {
					last[key.Value] = i
				}
			}
			fields := rootNode.Content[:0]
			for i := 0; i < len(rootNode.Content); i += 2 {
				if key := rootNode.Content[i]; key.ShortTag() != "!!str" || last[key.Value] == i {
					fields = append(fields, rootNode.Content[i:i+2]...)
				}
			}
			rootNode.Content = fields
		}
		var root map[string]any
		if err := rootNode.Decode(&root); err != nil {
			return sourceAnalyzerResult{}, fmt.Errorf("parse GitLab CI file %q: %w", path, err)
		}
		addFields(root, "")
		for _, key := range sortedStringKeys(root) {
			switch key {
			case "image", "services", "variables", "include", "stages", "workflow", "spec", "before_script", "after_script", "cache", "types":
				continue
			}
			if fields, ok := asStringMap(root[key]); ok {
				addFields(fields, key+".")
			}
		}
	}
	if !recognized {
		return sourceAnalyzerResult{}, nil
	}
	sortDependencyReferences(dependencies)
	return semanticAnalyzerResult(dependencies, incomplete), nil
}

// GitLab accepts a command, a block scalar, or nested arrays of commands.
func gitlabScriptPackages(value any, group string) []DependencyReference {
	var packages []DependencyReference
	switch script := value.(type) {
	case string:
		if !strings.Contains(script, "pip") && !strings.Contains(script, "install") {
			return nil
		}
		deps, err := shellInstallDependencies(script, group, func(words []shellWord, group string) []DependencyReference {
			if refs := goInstallPackages(words, group); len(refs) > 0 {
				return refs
			}
			return installCommandDependencies(words, group)
		})
		if err != nil {
			return nil
		}
		for _, dep := range deps {
			if dep.PackageType == "pypi" || dep.PackageType == "golang" {
				packages = append(packages, dep)
			}
		}
	case []any:
		for i, command := range script {
			packages = append(packages, gitlabScriptPackages(command, fmt.Sprintf("%s[%d]", group, i))...)
		}
	}
	return packages
}
