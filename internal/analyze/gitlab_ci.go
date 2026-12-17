package analyze

import (
	"bytes"
	"fmt"
	"io"
	"regexp"
	"strings"

	"github.com/distribution/reference"
	"go.yaml.in/yaml/v4"
)

type gitlabCIConfig struct {
	RequireComponent bool `yaml:"require-component"`
}
type gitlabCIParser struct{ requireComponent bool }

func newGitlabCIParser(config gitlabCIConfig) (sourceAnalyzer, error) {
	return gitlabCIParser{requireComponent: config.RequireComponent}, nil
}

func (p gitlabCIParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	if p.requireComponent && !bytes.Contains(content, []byte("component")) {
		return sourceAnalyzerResult{}, nil
	}
	result, err := analyzeGitlabCI(path, content)
	if p.requireComponent {
		for _, dep := range result.Dependencies {
			if dep.SourceGroup == "include.component" {
				return result, err
			}
		}
		return sourceAnalyzerResult{}, nil
	}
	return result, err
}

func analyzeGitlabCI(path string, content []byte) (sourceAnalyzerResult, error) {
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
			packages := ciCommandPackages(fields[field], prefix+field, commandNPM|commandPip|commandGo)
			if len(packages.dependencies) > 0 || len(packages.warnings) > 0 {
				recognized = true
			}
			dependencies = append(dependencies, packages.dependencies...)
			incomplete = append(incomplete, packages.warnings...)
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
		decodeErr := rootNode.Decode(&root)
		include := root["include"]
		if decodeErr != nil {
			// A bad job mapping can leave a separate include list intact.
			var header struct {
				Include any `yaml:"include"`
			}
			if err := rootNode.Decode(&header); err != nil {
				return sourceAnalyzerResult{}, fmt.Errorf("parse GitLab CI file %q: %w", path, decodeErr)
			}
			include = header.Include
			root = nil
		}
		includes, notes := gitlabIncludes(include)
		if decodeErr != nil {
			if len(includes) == 0 {
				return sourceAnalyzerResult{}, fmt.Errorf("parse GitLab CI file %q: %w", path, decodeErr)
			}
			incomplete = append(incomplete, fmt.Sprintf("Only pipeline includes could be read from this document: %v", decodeErr))
		}
		if len(includes) > 0 || len(notes) > 0 {
			recognized = true
			dependencies = append(dependencies, includes...)
			incomplete = append(incomplete, notes...)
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

var gitlabComponent = regexp.MustCompile(`^(\$CI_SERVER_FQDN|\$\{CI_SERVER_FQDN\}|[A-Za-z0-9][A-Za-z0-9.-]*(?::[0-9]+)?)/([\w-][\w.-]*(?:/[\w-][\w.-]*)+)/([\w-][\w.-]*)@(~latest|[\w-][\w.+-]*(?:/[\w-][\w.+-]*)*)$`)

var gitlabProject = regexp.MustCompile(`^[a-zA-Z0-9_][\w.-]*(?:/[a-zA-Z0-9_][\w.-]*)+$`)
var gitlabProjectRef = regexp.MustCompile(`^[\w-][\w.+-]*(?:/[\w-][\w.+-]*)*$`)

func gitlabIncludeFiles(value any) bool {
	files, ok := value.([]any)
	if !ok {
		files = []any{value}
	}
	for _, item := range files {
		path, ok := item.(string)
		if !ok || strings.TrimSpace(path) == "" {
			return false
		}
	}
	return len(files) > 0
}

func gitlabIncludes(include any) ([]DependencyReference, []string) {
	if include == nil {
		return nil, nil
	}
	entries, ok := include.([]any)
	if !ok {
		entries = []any{include}
	}
	var deps []DependencyReference
	var notes []string
	for i, entry := range entries {
		fields, _ := asStringMap(entry)
		if project, exists := fields["project"]; exists {
			name, _ := project.(string)
			if !gitlabProject.MatchString(name) || !gitlabIncludeFiles(fields["file"]) {
				notes = append(notes, fmt.Sprintf("include[%d] requires a literal project and a file", i))
				continue
			}
			dep := DependencyReference{
				Raw: name, Name: name, PackageType: "generic", SourceGroup: "include.project",
				OriginKind: OriginGit, Scope: ScopeBuild, Relationship: RelationshipDirect,
			}
			if ref, exists := fields["ref"]; exists {
				literal, _ := ref.(string)
				if gitlabProjectRef.MatchString(literal) {
					dep.VersionConstraint = literal
					dep.Attributes = map[string]string{"source_ref": literal}
				} else {
					notes = append(notes, fmt.Sprintf("include[%d].ref is not a literal project ref", i))
				}
			}
			deps = append(deps, dep)
			continue
		}
		value, exists := fields["component"]
		if !exists {
			continue
		}
		raw, _ := value.(string)
		parts := gitlabComponent.FindStringSubmatch(raw)
		if parts == nil {
			notes = append(notes, fmt.Sprintf("include[%d].component is not a supported component reference", i))
			continue
		}
		host, project, component, ref := parts[1], parts[2], parts[3], parts[4]
		attrs := map[string]string{"component": component, "source_ref": ref}
		if !strings.HasPrefix(host, "$") {
			attrs["host"] = host
		}
		deps = append(deps, DependencyReference{Raw: raw, Name: project, PackageType: "generic", VersionConstraint: ref, SourceGroup: "include.component", Scope: ScopeBuild, Relationship: RelationshipDirect, OriginKind: OriginGit, Attributes: attrs})
	}
	return deps, notes
}
