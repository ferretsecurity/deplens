package analyze

import (
	"bytes"
	"regexp"
	"strings"
)

const sbtPropertyRead = `sys\.props\(\s*"[\w.-]+"\s*\)`

var (
	sbtPropertyPlugin   = regexp.MustCompile(`^addSbtPlugin\(\s*"([\w.-]+)"\s*%\s*"([\w.-]+)"\s*%\s*` + sbtPropertyRead + `\s*\)\s*;?$`)
	sbtShadowedProperty = regexp.MustCompile(`\b(?:val|var|def|object|class|type)\s+(?:sys|addSbtPlugin|scalaVersion|AutoPlugin)\b|\bimport\s+[^\n;]*\b(?:sys|addSbtPlugin)\b`)
	sbtAutoObject       = regexp.MustCompile(`^object\s+\w+\s+extends\s+AutoPlugin\s*\{$`)
	sbtJVMRequirement   = regexp.MustCompile(`^override\s+def\s+requires\s*=\s*plugins\.JvmPlugin$`)
	sbtProjectSettings  = regexp.MustCompile(`^override\s+val\s+projectSettings\s*=\s*Seq\($`)
	sbtPropertyScala    = regexp.MustCompile(`^scalaVersion\s*:=\s*` + sbtPropertyRead + `\s*,?$`)
)

// Match whole statements against comment-free text. Only the masked code
// contributes to nesting, so quoted examples cannot introduce declarations.
func sbtPropertyLines(text, code string, visit func(int, string)) bool {
	if sbtShadowedProperty.MatchString(code) {
		return false
	}
	offset := 0
	var stack []rune
	conditional := false
	for line := range strings.SplitSeq(code, "\n") {
		source := strings.TrimSpace(text[offset : offset+len(line)])
		offset += len(line) + 1
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if !conditional {
			visit(len(stack), source)
		}
		conditional = strings.HasPrefix(line, "if (") || strings.HasPrefix(line, "if(") || line == "else" || strings.HasSuffix(line, "=>") || strings.HasSuffix(line, "=")
		for _, c := range line {
			switch c {
			case '(':
				stack = append(stack, ')')
			case '{':
				stack = append(stack, '}')
			case '[':
				stack = append(stack, ']')
			case ')', '}', ']':
				if len(stack) == 0 || stack[len(stack)-1] != c {
					return false
				}
				stack = stack[:len(stack)-1]
			}
		}
	}
	return len(stack) == 0
}

func sbtPropertyPlugins(text, code string) []DependencyReference {
	var deps []DependencyReference
	seen := map[string]struct{}{}
	ok := sbtPropertyLines(text, code, func(depth int, line string) {
		if depth != 0 {
			return
		}
		if m := sbtPropertyPlugin.FindStringSubmatch(line); m != nil {
			d := DependencyReference{Raw: line, Name: m[1] + ":" + m[2], SourceGroup: "addSbtPlugin", Scope: ScopeBuild, OriginKind: OriginRegistry, Relationship: RelationshipDirect}
			deps = appendUniqueDependency(deps, seen, line, d)
		}
	})
	if !ok {
		return nil
	}
	return deps
}

type sbtAutoPluginConfig struct{}
type sbtAutoPluginParser struct{}

func newSBTAutoPluginParser(sbtAutoPluginConfig) (sourceAnalyzer, error) {
	return sbtAutoPluginParser{}, nil
}

// The Scala version is supplied at runtime. Recognize the build definition
// without guessing a Scala distribution or an implicit library version.
func (sbtAutoPluginParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	if !bytes.Contains(content, []byte("AutoPlugin")) || !bytes.Contains(content, []byte("sys.props")) {
		return sourceAnalyzerResult{}, nil
	}
	text, code, err := jvmBuildLexicalContent(path, string(content), "sbt plugin")
	if err != nil {
		return sourceAnalyzerResult{}, nil
	}
	var imported, plugin, jvm, settings, found bool
	ok := sbtPropertyLines(text, code, func(depth int, line string) {
		switch depth {
		case 0:
			if line == "import sbt._" || line == "import sbt.*" {
				imported = true
			}
			plugin = imported && sbtAutoObject.MatchString(line)
			jvm, settings = false, false
		case 1:
			if plugin && sbtJVMRequirement.MatchString(line) {
				jvm = true
			}
			settings = jvm && sbtProjectSettings.MatchString(line)
		case 2:
			if settings && sbtPropertyScala.MatchString(line) {
				found = true
			}
		}
	})
	if !ok || !found {
		return sourceAnalyzerResult{}, nil
	}
	return sourceAnalyzerResult{Recognized: true, Analysis: identifiedAnalysis()}, nil
}
