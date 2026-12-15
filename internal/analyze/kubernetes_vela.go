package analyze

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"text/scanner"

	"go.yaml.in/yaml/v4"
)

// Component types are local names. Only use an unambiguous definition next
// to the application, under definitions/, or beside an apps/ directory.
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
			if filepath.Base(dir) == "apps" {
				v.read(filepath.Join(filepath.Dir(dir), "definitions"), defs)
			}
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
			defs[name] = !duplicate && velaWorkloadImage(doc)
		}
	}
}

// Read a small subset of CUE as data. Keep newlines as field separators,
// quoted strings as single tokens and skip comments. Never evaluate CUE.
func velaWorkloadImage(doc map[string]any) bool {
	workload := workloadMap(doc, "spec.workload.definition")
	api, _ := workload["apiVersion"].(string)
	kind, _ := workload["kind"].(string)
	switch {
	case api == "apps/v1" && kind == "Deployment",
		api == "apps.kruise.io/v1alpha1" && kind == "CloneSet",
		api == "argoproj.io/v1alpha1" && kind == "Rollout":
	default:
		return false
	}
	cue, _ := workloadMap(doc, "spec.schematic.cue")["template"].(string)
	if !strings.Contains(cue, "parameter.image") || strings.Contains(cue, `"""`) || strings.Contains(cue, "/*") || strings.Contains(cue, "'''") {
		return false
	}
	var lexer scanner.Scanner
	lexer.Init(strings.NewReader(cue))
	lexer.Mode = scanner.ScanIdents | scanner.ScanStrings | scanner.ScanComments | scanner.SkipComments
	lexer.Whitespace &^= 1 << '\n'
	lexer.Error = func(*scanner.Scanner, string) {}
	var tokens, stack []string
	for lexer.Scan() != scanner.EOF {
		t := lexer.TokenText()
		switch t {
		case "{", "(", "[":
			stack = append(stack, t)
		case "}", ")", "]":
			if len(stack) == 0 || !slices.Contains([]string{"{}", "()", "[]"}, stack[len(stack)-1]+t) {
				return false
			}
			stack = stack[:len(stack)-1]
		}
		tokens = append(tokens, t)
	}
	if lexer.ErrorCount != 0 || len(stack) != 0 {
		return false
	}
	output := velaEntry(tokens, "output", kind == "Deployment")
	if len(output) == 0 || output[0] != "{" {
		return false
	}
	a, k := velaField(output, "apiVersion"), velaField(output, "kind")
	if a != nil || k != nil || kind != "Deployment" {
		if !slices.Equal(a, []string{`"` + api + `"`}) || !slices.Equal(k, []string{`"` + kind + `"`}) {
			return false
		}
	}
	template := velaField(velaField(output, "spec"), "template")
	pod := velaField(template, "spec")
	containers := velaField(pod, "containers")
	if len(containers) < 3 || containers[0] != "[" || containers[len(containers)-1] != "]" {
		return false
	}
	first := velaEntry(containers[1:len(containers)-1], "", false)
	return len(first) > 0 && first[0] == "{" && slices.Equal(velaField(first, "image"), []string{"parameter", ".", "image"})
}

// A Deployment can have a separate type constraint before its body.
func velaDeploymentType(value []string) bool {
	if slices.Equal(value, []string{"apps", ".", "#", "Deployment"}) {
		return true
	}
	fields := make([]string, 0, 8)
	for _, tok := range value {
		if tok != "\n" && tok != "," {
			fields = append(fields, tok)
		}
	}
	return slices.Equal(fields, []string{"{", "apiVersion", ":", `"apps/v1"`, "kind", ":", `"Deployment"`, "}"})
}

// A field value can be a struct or shorthand such as spec: containers: [...].
func velaField(tokens []string, key string) []string {
	if len(tokens) >= 2 && tokens[0] == "{" && tokens[len(tokens)-1] == "}" {
		tokens = tokens[1 : len(tokens)-1]
	}
	return velaEntry(tokens, key, false)
}

// Find one direct field or, for an empty key, the first list element.
func velaEntry(tokens []string, key string, allowDeploymentType bool) []string {
	var found []string
	start, depth := 0, 0
	for i := 0; i <= len(tokens); i++ {
		if i < len(tokens) {
			switch tokens[i] {
			case "{", "[", "(":
				depth++
				continue
			case "}", "]", ")":
				depth--
				continue
			case ",", "\n":
				if depth != 0 {
					continue
				}
			default:
				continue
			}
		}
		entry := tokens[start:i]
		start = i + 1
		if len(entry) == 0 {
			continue
		}
		if key == "" {
			return entry
		}
		if len(entry) >= 2 && (entry[0] == key || entry[0] == `"`+key+`"`) && entry[1] == ":" {
			if found != nil && !(allowDeploymentType && velaDeploymentType(found)) {
				return []string{}
			}
			found = entry[2:]
		}
	}
	return found
}
