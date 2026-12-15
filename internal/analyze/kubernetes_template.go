package analyze

import (
	"bytes"
	"io"
	"path/filepath"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v4"
)

const templateImageMarker = "TEMPLATE$"

var templateAction = regexp.MustCompile(`\{\{[^{}\r\n]*\}\}`)

// During recovery keep only a qualified field in a tag on a standalone
// image line. The YAML decoder still has to place it at a known workload site.
var qualifiedImageLine = regexp.MustCompile(
	`^(?:-\s+)?image:[ \t]+["']?[a-z0-9][a-z0-9._:/-]*:\{\{[ \t]*` +
		qualifiedTagField + `[ \t]*\}\}["']?$`)

var workloadHeader = regexp.MustCompile(`^(?:\s*#[^\n]*\n|\s*\n|---[ \t]*\n)*(?:apiVersion|kind):`)
var bracketVariable = regexp.MustCompile(`\[[A-Z][A-Z0-9_]+\]`)

// Both API versions use the same CronJob pod path. Only collapse a complete
// if/else header immediately followed by that kind, never arbitrary duplicates.
var cronJobVersionChoice = regexp.MustCompile(
	`(?m)^\{\{-?[ \t]+if [^{}\r\n]+\}\}\r?\napiVersion: batch/v1\r?\n` +
		`\{\{-?\s*else\s*-?\}\}\r?\napiVersion: batch/v1beta1\r?\n` +
		`\{\{-?\s*end\s*-?\}\}\r?\nkind: CronJob\r?$`)

// These apps/v1 kinds share the same pod path. A default is a possible
// workload even when its kind can be overridden at render time.
const podTemplateKind = "(Deployment|StatefulSet|DaemonSet|ReplicaSet)"

var defaultWorkloadKind = regexp.MustCompile(
	`(?m)^apiVersion: apps/v1\r?\nkind: \{\{[ \t]*\.Values\.kind[ \t]*\|[ \t]*default "` + podTemplateKind + `"[ \t]*\}\}\r?$`)
var workloadKindChoice = regexp.MustCompile(
	`(?m)^apiVersion: apps/v1\r?\n\{\{-?[ \t]+if [^{}\r\n]+\}\}\r?\nkind: ` + podTemplateKind + `\r?\n` +
		`\{\{-?[ \t]*else[ \t]*-?\}\}\r?\nkind: ` + podTemplateKind + `\r?\n\{\{-?[ \t]*end[ \t]*-?\}\}\r?$`)

var multilineCondition = regexp.MustCompile(`(?m)^\{\{-? if (?:and|or)\r?\n(?:[ \t]+\([^{}\r\n]+\)\r?\n)+\}\}\r?$`)
var adjacentActions = regexp.MustCompile(`^(?:\{\{[^{}\r\n]*\}\}){2,}$`)

var helmCommentStart = regexp.MustCompile(`^\{\{-?[ \t]*/\*`)

// Recover literal image declarations when template actions prevent YAML decoding.
// The marker is invalid in both Docker names and tags, including quoted ones.
func templateWorkloadImages(path string, content []byte) workloadImages {
	chart := strings.Contains("/"+filepath.ToSlash(path), "/templates/")
	actions := bytes.Contains(content, []byte("{{"))
	if (!actions && !bracketVariable.Match(content)) || (!chart && !workloadHeader.Match(bytes.TrimPrefix(content, []byte("\uFEFF")))) {
		return workloadImages{}
	}
	if bytes.Contains(content, []byte(templateImageMarker)) {
		return workloadImages{}
	}
	if actions && bytes.Contains(content, []byte("batch/v1beta1")) {
		content = cronJobVersionChoice.ReplaceAllLiteral(content, []byte("apiVersion: batch/v1\nkind: CronJob"))
	}
	if actions && bytes.Contains(content, []byte("apiVersion: apps/v1")) {
		content = defaultWorkloadKind.ReplaceAll(content, []byte("apiVersion: apps/v1\nkind: $1"))
		content = workloadKindChoice.ReplaceAll(content, []byte("apiVersion: apps/v1\nkind: $1"))
		content = multilineCondition.ReplaceAllLiteral(content, nil)
	}
	var masked bytes.Buffer
	inComment := false
	for line := range bytes.Lines(content) {
		trimmed := bytes.TrimSpace(line)
		if inComment || helmCommentStart.Match(trimmed) {
			_, rest, closed := bytes.Cut(trimmed, []byte("*/"))
			inComment = !closed
			if closed {
				end := string(bytes.TrimSpace(rest))
				if end != "}}" && end != "-}}" {
					return workloadImages{}
				}
			}
			masked.WriteByte('\n')
			continue
		}
		if adjacentActions.Match(trimmed) {
			masked.WriteByte('\n')
			continue
		}
		if loc := templateAction.FindIndex(trimmed); loc != nil && loc[0] == 0 {
			tail := trimmed[loc[1]:]
			if len(tail) == 0 || ((tail[0] == ' ' || tail[0] == '\t') && bytes.HasPrefix(bytes.TrimSpace(tail), []byte("#"))) {
				masked.WriteByte('\n')
				continue
			}
		}
		if actions && qualifiedImageLine.Match(trimmed) {
			masked.Write(line)
			continue
		}
		if actions {
			line = templateAction.ReplaceAllLiteral(line, []byte(templateImageMarker))
		} else {
			line = bracketVariable.ReplaceAllLiteral(line, []byte(templateImageMarker))
		}
		if bytes.Contains(line, []byte("{{")) {
			return workloadImages{}
		}
		// Nested YAML flow mappings can end in }} after masking Helm actions.
		// Leave balanced braces to the YAML decoder, but reject stray closers.
		if bytes.Contains(line, []byte("}}")) && bytes.Count(line, []byte("{")) != bytes.Count(line, []byte("}")) {
			return workloadImages{}
		}
		masked.Write(line)
	}

	if inComment {
		return workloadImages{}
	}
	var images workloadImages
	decoder := yaml.NewDecoder(&masked)
	for {
		var document yaml.Node
		err := decoder.Decode(&document)
		if err == io.EOF {
			break
		}
		if err != nil {
			return workloadImages{}
		}
		var decoded any
		if err := document.Decode(&decoded); err != nil {
			decoded = nil
			if !actions || !removeTemplateDuplicates(&document) || document.Decode(&decoded) != nil {
				return workloadImages{}
			}
		}
		root, _ := asStringMap(decoded)
		switch root["kind"] {
		case "Pod", "Deployment", "StatefulSet", "DaemonSet", "ReplicaSet", "Job", "CronJob", "OBCluster", "RunwayKubernetesService":
			start := len(images.dependencies)
			images.addWorkload(root, "")
			switch workloadMap(root, "metadata.annotations")["helm.sh/hook"] {
			case "test", "test-success", "test-failure":
				for i := start; i < len(images.dependencies); i++ {
					images.dependencies[i].Scope = ScopeTest
				}
			}
		}
	}
	if len(images.dependencies) == 0 && !images.templatedImage {
		return workloadImages{}
	}
	images.incomplete = append(images.incomplete, "Only literal container images were read. Template actions were not evaluated.")
	return images
}

// Flattening conditional branches can repeat unrelated fields such as labels.
// Never choose between competing workload paths, images or hook scopes.
func removeTemplateDuplicates(node *yaml.Node) bool {
	if node.Kind != yaml.MappingNode {
		for _, child := range node.Content {
			if !removeTemplateDuplicates(child) {
				return false
			}
		}
		return true
	}
	seen := make(map[string]*yaml.Node)
	fields := node.Content[:0]
	for i := 0; i < len(node.Content); i += 2 {
		key, value := node.Content[i], node.Content[i+1]
		if key.Kind != yaml.ScalarNode || !removeTemplateDuplicates(value) {
			return false
		}
		if previous := seen[key.Value]; previous != nil {
			// Two entirely dynamic image alternatives give the same evidence of
			// presence. Never pick between literal repository names or tags.
			if key.Value == "image" && strings.HasPrefix(previous.Value, templateImageMarker) && strings.HasPrefix(value.Value, templateImageMarker) {
				continue
			}
			switch key.Value {
			case "apiVersion", "kind", "metadata", "annotations", "helm.sh/hook",
				"spec", "template", "jobTemplate", "containers", "initContainers", "ephemeralContainers", "image":
				return false
			}
			continue
		}
		seen[key.Value] = value
		fields = append(fields, key, value)
	}
	node.Content = fields
	return true
}
