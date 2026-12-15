package analyze

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v4"
)

// Component types are local names. Only use an unambiguous definition next
// to the application or in its definitions directory, independent of walk order.
type velaDefinitions struct {
	root    *os.Root
	ignored map[string]struct{}
	cache   map[string]map[string]bool
}

func (v *velaDefinitions) hasImage(file, name string) bool {
	if v == nil || name == "" {
		return false
	}
	dir, err := filepath.Rel(v.root.Name(), filepath.Dir(file))
	if err != nil || !filepath.IsLocal(dir) {
		return false
	}
	if _, ok := v.cache[dir]; !ok {
		defs := make(map[string]bool)
		v.read(dir, defs)
		if _, skip := v.ignored["definitions"]; !skip {
			v.read(filepath.Join(dir, "definitions"), defs)
		}
		v.cache[dir] = defs
	}
	return v.cache[dir][name]
}

func (v *velaDefinitions) read(dir string, defs map[string]bool) {
	info, err := v.root.Lstat(dir)
	if err != nil || !info.IsDir() {
		return
	}
	folder, err := v.root.Open(dir)
	if err != nil {
		return
	}
	defer folder.Close()
	entries, err := folder.ReadDir(-1)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if !entry.Type().IsRegular() {
			continue
		}
		switch strings.ToLower(filepath.Ext(entry.Name())) {
		case ".yaml", ".yml":
		default:
			continue
		}
		data, err := v.root.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil || !bytes.Contains(data, []byte("ComponentDefinition")) {
			continue
		}
		dec := yaml.NewDecoder(bytes.NewReader(data))
		for {
			var doc map[string]any
			if dec.Decode(&doc) != nil {
				break
			}
			if doc["apiVersion"] != "core.oam.dev/v1beta1" || doc["kind"] != "ComponentDefinition" {
				continue
			}
			name, _ := workloadMap(doc, "metadata")["name"].(string)
			_, duplicate := defs[name]
			defs[name] = !duplicate && velaDeploymentImage(doc)
		}
	}
}

// Match the direct Deployment output only. Do not evaluate CUE expressions.
var velaContainerImage = regexp.MustCompile(
	`(?m)^output:\s*\{\s*spec:\s*\{\s*` +
		`(?:selector:\s*matchLabels:\s*\{[^{}]*\}\s*)?` +
		`template:\s*\{\s*(?:metadata:\s*labels:\s*\{[^{}]*\}\s*)?` +
		`spec:\s*\{\s*containers:\s*\[\s*\{\s*(?:name:\s*context\.name\s+)?` +
		`image:\s*parameter\.image[ \t]*[,}\r\n]`)

func velaDeploymentImage(doc map[string]any) bool {
	workload := workloadMap(doc, "spec.workload.definition")
	cue, _ := workloadMap(doc, "spec.schematic.cue")["template"].(string)
	return workload["kind"] == "Deployment" && workload["apiVersion"] == "apps/v1" &&
		!strings.Contains(cue, `"""`) && !strings.Contains(cue, "/*") && velaContainerImage.MatchString(cue)
}
