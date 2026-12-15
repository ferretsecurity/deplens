package analyze

import (
	"bytes"
	"fmt"
	"go/token"
	"iter"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"text/scanner"
	"unicode"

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
func velaTokens(doc map[string]any) []string {
	cue, _ := workloadMap(doc, "spec.schematic.cue")["template"].(string)
	if doc["kind"] == "WorkflowStepDefinition" || doc["kind"] == "TraitDefinition" {
		cue = velaMaskScripts(cue)
		cue = strings.ReplaceAll(cue, `\(`, `\\(`)
	}
	if !strings.Contains(cue, "image") || strings.Contains(cue, `"""`) || strings.Contains(cue, "/*") || strings.Contains(cue, "'''") {
		return nil
	}
	var lexer scanner.Scanner
	lexer.Init(strings.NewReader(cue))
	lexer.IsIdentRune = func(ch rune, i int) bool {
		return ch == '_' || ch == '$' || unicode.IsLetter(ch) || i > 0 && unicode.IsDigit(ch)
	}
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
				return nil
			}
			stack = stack[:len(stack)-1]
		}
		tokens = append(tokens, t)
	}
	if lexer.ErrorCount != 0 || len(stack) != 0 {
		return nil
	}
	return tokens
}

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
	tokens := velaTokens(doc)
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

// Split only at the current nesting level.
func velaEntries(tokens []string) iter.Seq2[int, []string] {
	return func(yield func(int, []string) bool) {
		index := 0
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
			if !yield(index, entry) {
				return
			}
			index++
		}
	}
}

// Find one direct field or, for an empty key, the first list element.
func velaEntry(tokens []string, key string, allowDeploymentType bool) []string {
	var found []string
	for _, entry := range velaEntries(tokens) {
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

// A definition can supply its own container images independently of any
// Application. Only literal workload outputs can identify those packages.
func (images *workloadImages) addVelaDefinition(doc map[string]any, prefix string) {
	tokens := velaTokens(doc)
	prefix += "spec.schematic.cue.template."
	if doc["kind"] == "ComponentDefinition" {
		images.addVelaOutput(velaField(tokens, "output"), prefix+"output", workloadMap(doc, "spec.workload.definition"))
		return
	}
	if doc["kind"] == "WorkflowStepDefinition" {
		images.addVelaWorkflow(tokens, prefix)
		return
	}
	images.addVelaDevImages(tokens, prefix)
	outputs := velaField(tokens, "outputs")
	if len(outputs) < 2 || outputs[0] != "{" || outputs[len(outputs)-1] != "}" {
		return
	}
	named := velaNamedFields(outputs[1 : len(outputs)-1])
	for _, name := range slices.Sorted(maps.Keys(named)) {
		images.addVelaOutput(named[name], prefix+"outputs."+name, nil)
	}
}

func velaNamedFields(tokens []string) map[string][]string {
	named := make(map[string][]string)
	for _, entry := range velaEntries(tokens) {
		if len(entry) < 3 || entry[1] != ":" || !token.IsIdentifier(entry[0]) {
			continue
		}
		if _, exists := named[entry[0]]; exists {
			named[entry[0]] = nil
			continue
		}
		named[entry[0]] = entry[2:]
	}
	return named
}

func (images *workloadImages) addVelaOutput(output []string, prefix string, workload map[string]any) {
	api, kind := velaField(output, "apiVersion"), velaField(output, "kind")
	if len(api) != 1 || len(kind) != 1 {
		return
	}
	if workload != nil && (api[0] != fmt.Sprintf("%q", workload["apiVersion"]) || kind[0] != fmt.Sprintf("%q", workload["kind"])) {
		return
	}
	pod := velaField(output, "spec")
	switch {
	case api[0] == `"v1"` && kind[0] == `"Pod"`:
		prefix += ".spec"
	case api[0] == `"apps/v1"` && kind[0] == `"Deployment"`,
		api[0] == `"argoproj.io/v1alpha1"` && kind[0] == `"Rollout"`,
		api[0] == `"apps.kruise.io/v1alpha1"` && kind[0] == `"CloneSet"`:
		pod = velaField(velaField(pod, "template"), "spec")
		prefix += ".spec.template.spec"
	default:
		return
	}
	for _, field := range []string{"containers", "initContainers", "ephemeralContainers"} {
		list := velaField(pod, field)
		if len(list) < 2 || list[0] != "[" || list[len(list)-1] != "]" {
			continue
		}
		for i, container := range velaEntries(list[1 : len(list)-1]) {
			if container[0] != "{" {
				continue
			}
			value := velaField(container, "image")
			if len(value) == 0 {
				continue
			}
			literal, err := strconv.Unquote(value[0])
			if err != nil || !strings.HasPrefix(value[0], `"`) {
				continue
			}
			group := fmt.Sprintf("%s.%s[%d].image", prefix, field, i)
			if len(value) == 1 {
				images.addReference(literal, group, ScopeRuntime)
			} else if len(value) == 5 && strings.HasSuffix(literal, ":") && slices.Equal(value[1:4], []string{"+", "parameter", "."}) && token.IsIdentifier(value[4]) {
				if dep, ok := workloadRepository(strings.TrimSuffix(literal, ":"), strings.Join(value, ""), false); ok {
					dep.SourceGroup, dep.Scope, dep.Relationship = group, ScopeRuntime, RelationshipDirect
					images.dependencies = append(images.dependencies, dep)
					images.incomplete = append(images.incomplete, group+" has a configurable image tag")
				}
			}
		}
	}
}
