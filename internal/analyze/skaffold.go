package analyze

import (
	"bytes"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/distribution/reference"
	"go.yaml.in/yaml/v4"
)

type skaffoldConfig struct{}
type skaffoldParser struct{}

func newSkaffoldParser(skaffoldConfig) (sourceAnalyzer, error) { return skaffoldParser{}, nil }

var skaffoldAPI = regexp.MustCompile(`^skaffold/v[234](beta[1-9][0-9]*)?$`)

type skaffoldDocument struct {
	APIVersion string             `yaml:"apiVersion"`
	Kind       string             `yaml:"kind"`
	Pipeline   skaffoldPipeline   `yaml:",inline"`
	Profiles   []skaffoldPipeline `yaml:"profiles"`
	Requires   []struct {
		Path    string   `yaml:"path"`
		Configs []string `yaml:"configs"`
	} `yaml:"requires"`
}

type skaffoldImage struct {
	Image any `yaml:"image"`
}

type skaffoldPipeline struct {
	Build struct {
		Artifacts []struct {
			Image    string          `yaml:"image"`
			Requires []skaffoldImage `yaml:"requires"`
		} `yaml:"artifacts"`
	} `yaml:"build"`
	Test   []skaffoldImage `yaml:"test"`
	Deploy struct {
		Helm struct {
			Releases []struct {
				SetValues         skaffoldImage `yaml:"setValues"`
				ArtifactOverrides skaffoldImage `yaml:"artifactOverrides"`
			} `yaml:"releases"`
		} `yaml:"helm"`
	} `yaml:"deploy"`
	CustomActions []struct {
		Containers []skaffoldImage `yaml:"containers"`
	} `yaml:"customActions"`
	Verify []struct {
		Container skaffoldImage `yaml:"container"`
	} `yaml:"verify"`
}

func (p skaffoldParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	return p.AnalyzeInRoot(scanRoot{}, path, content)
}

func (skaffoldParser) AnalyzeInRoot(root scanRoot, path string, content []byte) (sourceAnalyzerResult, error) {
	if !bytes.Contains(content, []byte("skaffold/v")) || !bytes.Contains(content, []byte("image")) {
		return sourceAnalyzerResult{}, nil
	}
	var deps []DependencyReference
	var messages []string
	decoder := yaml.NewDecoder(bytes.NewReader(content))
	for {
		var doc skaffoldDocument
		err := decoder.Decode(&doc)
		if err == io.EOF {
			break
		}
		if err != nil {
			if len(deps)+len(messages) > 0 {
				messages = append(messages, fmt.Sprintf("parse %q: %v", path, err))
			}
			break
		}
		if doc.Kind != "Config" || !skaffoldAPI.MatchString(doc.APIVersion) {
			continue
		}
		outputs := doc.moduleOutputs(root, path)
		v4 := strings.HasPrefix(doc.APIVersion, "skaffold/v4")
		base := doc.Pipeline.inputs("", outputs, v4, &deps, &messages)
		for i, profile := range doc.Profiles {
			profile.inputs(fmt.Sprintf("profiles[%d].", i), maps.Clone(base), v4, &deps, &messages)
		}
	}
	if len(deps)+len(messages) == 0 {
		return sourceAnalyzerResult{}, nil
	}
	sortDependencyReferences(deps)
	return semanticAnalyzerResult(deps, messages), nil
}

// Read only explicitly required local modules. Their profiles and transitive
// requirements are not active declarations in the importing configuration.
func (doc skaffoldDocument) moduleOutputs(root scanRoot, path string) map[string]bool {
	outputs := map[string]bool{}
	if root.path == "" || len(doc.Requires) == 0 {
		return outputs
	}
	dir, err := filepath.Rel(root.path, filepath.Dir(path))
	if err != nil || !filepath.IsLocal(dir) {
		return outputs
	}
	fs, err := os.OpenRoot(root.path)
	if err != nil {
		return outputs
	}
	defer fs.Close()
	seen := map[string]bool{}
	for _, req := range doc.Requires {
		if req.Path == "" || len(req.Configs) > 0 || filepath.IsAbs(req.Path) || strings.Contains(req.Path, "://") {
			continue
		}
		file := filepath.Join(dir, req.Path)
		if !filepath.IsLocal(file) {
			continue
		}
		if info, err := fs.Stat(file); err == nil && info.IsDir() {
			file = filepath.Join(file, "skaffold.yaml")
		}
		ext := strings.ToLower(filepath.Ext(file))
		if (ext != ".yaml" && ext != ".yml") || seen[file] {
			continue
		}
		seen[file] = true
		raw, err := root.read(fs, file)
		if err != nil {
			continue
		}
		decoder := yaml.NewDecoder(bytes.NewReader(raw))
		for {
			var module skaffoldDocument
			if decoder.Decode(&module) != nil {
				break
			}
			if module.Kind == "Config" && skaffoldAPI.MatchString(module.APIVersion) {
				module.Pipeline.addOutputs(outputs)
			}
		}
	}
	return outputs
}

func (p skaffoldPipeline) addOutputs(outputs map[string]bool) {
	for _, artifact := range p.Build.Artifacts {
		if artifact.Image != "" {
			outputs[artifact.Image] = true
		}
	}
}

func (p skaffoldPipeline) inputs(prefix string, outputs map[string]bool, v4 bool, deps *[]DependencyReference, messages *[]string) map[string]bool {
	p.addOutputs(outputs)
	add := func(input skaffoldImage, group string, scope DependencyScope, localOnly bool) {
		if input.Image == nil {
			return
		}
		raw, _ := input.Image.(string)
		dep, ok := dockerImageDependency(raw)
		if _, err := reference.Parse(raw); !ok || err != nil {
			*messages = append(*messages, prefix+group+" is not a literal container image")
			return
		}
		if outputs[raw] {
			dep.OriginKind = OriginWorkspace
		} else if localOnly {
			*messages = append(*messages, prefix+group+" has no matching build artifact")
			return
		}
		dep.SourceGroup = prefix + group
		dep.Scope = scope
		dep.Relationship = RelationshipDirect
		*deps = append(*deps, dep)
	}
	for i, artifact := range p.Build.Artifacts {
		for j, input := range artifact.Requires {
			add(input, fmt.Sprintf("build.artifacts[%d].requires[%d].image", i, j), ScopeBuild, true)
		}
	}
	for i, check := range p.Test {
		add(check, fmt.Sprintf("test[%d].image", i), ScopeTest, true)
	}
	for i, release := range p.Deploy.Helm.Releases {
		group := fmt.Sprintf("deploy.helm.releases[%d].", i)
		// Helm image values can also be arbitrary chart settings.
		if image, ok := release.SetValues.Image.(string); ok && outputs[image] {
			add(release.SetValues, group+"setValues.image", ScopeRuntime, true)
		}
		if image, ok := release.ArtifactOverrides.Image.(string); ok && outputs[image] {
			add(release.ArtifactOverrides, group+"artifactOverrides.image", ScopeRuntime, true)
		}
	}
	if !v4 {
		return outputs
	}
	for i, action := range p.CustomActions {
		for j, input := range action.Containers {
			add(input, fmt.Sprintf("customActions[%d].containers[%d].image", i, j), ScopeBuild, false)
		}
	}
	for i, check := range p.Verify {
		add(check.Container, fmt.Sprintf("verify[%d].container.image", i), ScopeTest, false)
	}
	return outputs
}
