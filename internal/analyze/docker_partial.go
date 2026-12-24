package analyze

import (
	"bytes"
	"regexp"
	"strings"

	"github.com/distribution/reference"
)

// Keep a literal repository when only the tag depends on a build argument.
// Do not interpret a registry port, digest or variable path as a tag.
var dockerTagExpression = regexp.MustCompile(`^(?:[a-zA-Z0-9_.-]|\$(?:\{[a-zA-Z_]\w*\}|[a-zA-Z_]\w*))+\z`)

func dockerLiteralRepository(raw string) string {
	i := strings.LastIndexByte(raw, ':')
	if i <= strings.LastIndexByte(raw, '/') || !dockerTagExpression.MatchString(raw[i+1:]) {
		return ""
	}
	return dockerValidRepository(raw[:i])
}

func dockerValidRepository(name string) string {
	parsed, err := reference.Parse(name)
	named, ok := parsed.(reference.Named)
	if err != nil || !ok || !reference.IsNameOnly(named) || strings.EqualFold(name, "scratch") {
		return ""
	}
	return name
}

var dockerScriptHeredoc = regexp.MustCompile(`(?im)^[ \t]*RUN[ \t]+.*<<`)
var dockerMustacheEnv = regexp.MustCompile(`(?im)^[ \t]*ENV[ \t]+\{\{\{\.\}\}\}[ \t]*\r?$`)
var dockerJinjaCondition = regexp.MustCompile(`^[ \t]*\{%-?\s*(?:if|elif|else|endif)\b[^{}]*?-?%\}\s*$`)
var dockerListSection = regexp.MustCompile(`[ \t]+\{\{#[\w.]+\}\}`)
var dockerJinjaCopy = regexp.MustCompile(`(?i)^COPY\s+--from=(([^\s{}]+):\{\{\s*[a-z_]\w*(?:\.\w+)*\s*\}\})\s+`)
var dockerJinjaStage = regexp.MustCompile(`(?i)^FROM\s+(?:--platform=\S+\s+)?[\w./-]+:\{\{\s+[a-z_]\w*(?:\.\w+)*\s*\}\}(?:\s+AS\s+([a-z0-9][a-z0-9_.-]*))?$`)

// A Mustache section can append packages or start a separate command.
// Parse only the complete shell words before it.
func dockerRunPrefix(script string) string {
	m := dockerListSection.FindStringIndex(script)
	if m == nil || strings.Contains(script[:m[0]], "{{") || strings.ContainsAny(script[:m[0]], "\\\x60\"'") {
		return ""
	}
	return strings.TrimSpace(strings.TrimSuffix(script[:m[0]], "&&"))
}

// Retry only broken ENV declarations. Leave physical line numbers intact and
// skip RUN heredocs where an apparent ENV could be part of a script.
func dockerTemplateEnvironment(content []byte) []byte {
	if dockerScriptHeredoc.Match(content) {
		return content
	}
	lines := bytes.Split(content, []byte("\n"))
	continued := false
	for i, line := range lines {
		if continued && dockerJinjaCondition.Match(line) {
			lines[i] = nil
			continue
		}
		if dockerMustacheEnv.Match(line) {
			lines[i] = nil
			continue
		}
		fields := bytes.Fields(line)
		continued = (continued || len(fields) > 0 && bytes.EqualFold(fields[0], []byte("ENV"))) && bytes.HasSuffix(bytes.TrimSpace(line), []byte("\\"))
	}
	return bytes.Join(lines, []byte("\n"))
}
