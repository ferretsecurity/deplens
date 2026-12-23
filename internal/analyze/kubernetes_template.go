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

// Both API versions use the same CronJob pod path. Only collapse a complete
// if/else header immediately followed by that kind, never arbitrary duplicates.
var cronJobVersionChoice = regexp.MustCompile(
	`(?m)^\{\{-?[ \t]+if [^{}\r\n]+\}\}\r?\napiVersion: batch/v1\r?\n` +
		`\{\{-?\s*else\s*-?\}\}\r?\napiVersion: batch/v1beta1\r?\n` +
		`\{\{-?\s*end\s*-?\}\}\r?\nkind: CronJob\r?$`)

var helmCommentStart = regexp.MustCompile(`^\{\{-?[ \t]*/\*`)

// Recover literal image declarations when template actions prevent YAML decoding.
// The marker is invalid in both Docker names and tags, including quoted ones.
func templateWorkloadImages(path string, content []byte) workloadImages {
	if !strings.Contains("/"+filepath.ToSlash(path), "/templates/") || !bytes.Contains(content, []byte("{{")) {
		return workloadImages{}
	}
	if bytes.Contains(content, []byte("batch/v1beta1")) {
		content = cronJobVersionChoice.ReplaceAllLiteral(content, []byte("apiVersion: batch/v1\nkind: CronJob"))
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
		if loc := templateAction.FindIndex(trimmed); loc != nil && loc[0] == 0 {
			tail := trimmed[loc[1]:]
			if len(tail) == 0 || ((tail[0] == ' ' || tail[0] == '\t') && bytes.HasPrefix(bytes.TrimSpace(tail), []byte("#"))) {
				masked.WriteByte('\n')
				continue
			}
		}
		if qualifiedImageLine.Match(trimmed) {
			masked.Write(line)
			continue
		}
		line = templateAction.ReplaceAllLiteral(line, []byte(templateImageMarker))
		if bytes.Contains(line, []byte("{{")) || bytes.Contains(line, []byte("}}")) && bytes.Count(line, []byte("{")) != bytes.Count(line, []byte("}")) {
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
		var document any
		err := decoder.Decode(&document)
		if err == io.EOF {
			break
		}
		if err != nil {
			return workloadImages{}
		}
		root, _ := asStringMap(document)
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
	if len(images.dependencies) == 0 && (!images.templatedImage || bytes.Contains(content, []byte(templateImageMarker))) {
		return workloadImages{}
	}
	images.incomplete = append(images.incomplete, "Only literal container images were read. Template actions were not evaluated.")
	return images
}
