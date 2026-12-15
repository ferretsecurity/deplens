package analyze

import (
	"fmt"
	"go/token"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// Skip complete multiline CUE strings before tokenizing workflow operations.
// A malformed or ambiguous delimiter makes the whole template ineligible.
func velaMaskScripts(cue string) string {
	if !strings.Contains(cue, `"""`) {
		return cue
	}
	var out strings.Builder
	inside := false
	for line := range strings.Lines(cue) {
		text := strings.TrimSpace(line)
		if inside {
			if text == `"""` {
				inside = false
			} else if strings.Contains(text, `"""`) {
				return ""
			}
			continue
		}
		if strings.Contains(text, `"""`) {
			key, rest, ok := strings.Cut(text, ":")
			if !ok || !token.IsIdentifier(key) || strings.TrimSpace(rest) != `"""` {
				return ""
			}
			inside = true
			out.WriteString(key + ": _\n")
			continue
		}
		out.WriteString(line)
	}
	if inside {
		return ""
	}
	return out.String()
}

func velaImports(tokens []string, path string) bool {
	for _, entry := range velaEntries(tokens) {
		if len(entry) < 2 || entry[0] != "import" {
			continue
		}
		if len(entry) == 2 && entry[1] == strconv.Quote(path) {
			return true
		}
		if entry[1] == "(" && entry[len(entry)-1] == ")" {
			for _, item := range velaEntries(entry[2 : len(entry)-1]) {
				if len(item) == 1 && item[0] == strconv.Quote(path) {
					return true
				}
			}
		}
	}
	return false
}

func (images *workloadImages) addVelaWorkflow(tokens []string, prefix string) {
	fields := velaNamedFields(tokens)
	task, apply := velaImports(tokens, "vela/op"), velaImports(tokens, "vela/kube")
	for _, name := range slices.Sorted(maps.Keys(fields)) {
		value := fields[name]
		if len(value) < 7 || value[5] != "{" || value[len(value)-1] != "}" {
			continue
		}
		op, body := value[:5], value[5:]
		group := prefix + name
		switch {
		case task && slices.Equal(op, []string{"op", ".", "#", "Task", "&"}):
			images.addVelaSteps(velaField(body, "steps"), group+".steps", fields["parameter"])
		case apply && slices.Equal(op, []string{"kube", ".", "#", "Apply", "&"}):
			workload := velaField(velaField(body, "$params"), "value")
			api, kind := velaField(workload, "apiVersion"), velaField(workload, "kind")
			pod := velaField(workload, "spec")
			group += ".$params.value.spec"
			switch {
			case slices.Equal(api, []string{`"batch/v1"`}) && slices.Equal(kind, []string{`"Job"`}):
				pod = velaField(velaField(pod, "template"), "spec")
				group += ".template.spec"
			case slices.Equal(api, []string{`"v1"`}) && slices.Equal(kind, []string{`"Pod"`}):
			default:
				continue
			}
			for _, field := range []string{"containers", "initContainers"} {
				images.addVelaSteps(velaField(pod, field), group+"."+field, fields["parameter"])
			}
		}
	}
}

func velaLiteral(value []string) string {
	if len(value) != 1 || !strings.HasPrefix(value[0], `"`) || strings.Contains(value[0], `\`) {
		return ""
	}
	literal, _ := strconv.Unquote(value[0])
	return literal
}

func (images *workloadImages) addVelaSteps(list []string, prefix string, params []string) {
	if len(list) < 2 || list[0] != "[" || list[len(list)-1] != "]" {
		return
	}
	for i, step := range velaEntries(list[1 : len(list)-1]) {
		if step[0] != "{" {
			continue
		}
		value := velaField(step, "image")
		parameter := ""
		if len(value) == 3 && value[0] == "parameter" && value[1] == "." && token.IsIdentifier(value[2]) {
			parameter = value[2]
			def := velaField(params, parameter)
			if len(def) != 4 || def[0] != "*" || def[2] != "|" || def[3] != "string" {
				continue
			}
			value = def[1:2]
		}
		literal := velaLiteral(value)
		if literal == "" {
			continue
		}
		start := len(images.dependencies)
		images.addReference(literal, fmt.Sprintf("%s[%d].image", prefix, i), ScopeBuild)
		if parameter != "" && len(images.dependencies) > start {
			dep := &images.dependencies[start]
			if dep.Attributes == nil {
				dep.Attributes = map[string]string{}
			}
			dep.Attributes["default_parameter"] = parameter
		}
	}
}

func velaDevPreset(value any) bool {
	switch value {
	case "go", "java", "node", "python", "ruby":
		return true
	}
	return false
}

func (images *workloadImages) addVelaDevImages(tokens []string, prefix string) {
	if !velaImports(tokens, "encoding/json") {
		return
	}
	annotations := velaField(velaField(velaField(tokens, "patch"), "metadata"), "annotations")
	encoded := velaField(annotations, "dev.nocalhost")
	if len(encoded) < 7 || !slices.Equal(encoded[:5], []string{"json", ".", "Marshal", "(", "{"}) || !slices.Equal(encoded[len(encoded)-2:], []string{"}", ")"}) {
		return
	}
	list := velaField(encoded[4:len(encoded)-1], "containers")
	if len(list) < 2 || list[0] != "[" || list[len(list)-1] != "]" {
		return
	}
	for i, item := range velaEntries(list[1 : len(list)-1]) {
		dev := velaField(item, "dev")
		if len(dev) < 2 || dev[0] != "{" || dev[len(dev)-1] != "}" {
			continue
		}
		for _, branch := range velaEntries(dev[1 : len(dev)-1]) {
			if len(branch) < 9 || !slices.Equal(branch[:6], []string{"if", "parameter", ".", "image", "=", "="}) || branch[7] != "{" {
				continue
			}
			preset := velaLiteral(branch[6:7])
			image := velaLiteral(velaField(branch[7:], "image"))
			if velaDevPreset(preset) && image != "" {
				images.addReference(image, fmt.Sprintf("%spatch.metadata.annotations.dev.nocalhost.containers[%d].dev.image[%s]", prefix, i, preset), ScopeDevelopment)
			}
		}
	}
}
