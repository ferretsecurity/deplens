package analyze

import (
	"fmt"
	"strings"
	"unicode"
)

type elixirMixMatcherConfig struct{}

type elixirMixParser struct{}

func newElixirMixParser(elixirMixMatcherConfig) (sourceAnalyzer, error) {
	return elixirMixParser{}, nil
}

func (elixirMixParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	tokens, err := lexElixirMix(content)
	if err != nil {
		return sourceAnalyzerResult{}, fmt.Errorf("parse Mix manifest %q: %w", path, err)
	}
	if !isMixProject(tokens) {
		return sourceAnalyzerResult{}, nil
	}

	dependencies := make([]DependencyReference, 0)
	for _, list := range mixDependencyLists(tokens) {
		dependencies = append(dependencies, mixDependenciesInList(list)...)
	}
	sortDependencyReferences(dependencies)
	return semanticAnalyzerResult(dependencies, nil), nil
}

type elixirMixTokenKind uint8

const (
	elixirMixIdentifier elixirMixTokenKind = iota
	elixirMixAtom
	elixirMixStringToken
	elixirMixOpenList
	elixirMixCloseList
	elixirMixOpenTuple
	elixirMixCloseTuple
	elixirMixOpenParen
	elixirMixCloseParen
	elixirMixComma
	elixirMixColon
	elixirMixDot
	elixirMixNewline
)

type elixirMixToken struct {
	kind  elixirMixTokenKind
	value string
}

func lexElixirMix(content []byte) ([]elixirMixToken, error) {
	tokens := make([]elixirMixToken, 0)
	for index := 0; index < len(content); {
		char := content[index]
		switch {
		case char == '#':
			for index < len(content) && content[index] != '\n' {
				index++
			}
		case char == '\n':
			tokens = append(tokens, elixirMixToken{kind: elixirMixNewline})
			index++
		case char == ' ' || char == '\t' || char == '\r':
			index++
		case char == '"':
			value, next, err := elixirMixString(content, index)
			if err != nil {
				return nil, err
			}
			tokens = append(tokens, elixirMixToken{kind: elixirMixStringToken, value: value})
			index = next
		case char == ':' && index+1 < len(content) && isElixirMixIdentifierStart(rune(content[index+1])):
			start := index + 1
			index = start + 1
			for index < len(content) && isElixirMixIdentifierPart(rune(content[index])) {
				index++
			}
			tokens = append(tokens, elixirMixToken{kind: elixirMixAtom, value: string(content[start:index])})
		case isElixirMixIdentifierStart(rune(char)):
			start := index
			index++
			for index < len(content) && isElixirMixIdentifierPart(rune(content[index])) {
				index++
			}
			tokens = append(tokens, elixirMixToken{kind: elixirMixIdentifier, value: string(content[start:index])})
		default:
			kind, ok := elixirMixPunctuation(char)
			if ok {
				tokens = append(tokens, elixirMixToken{kind: kind})
			}
			index++
		}
	}
	return tokens, nil
}

func elixirMixString(content []byte, start int) (string, int, error) {
	var value strings.Builder
	for index := start + 1; index < len(content); index++ {
		switch content[index] {
		case '\\':
			if index+1 >= len(content) {
				return "", 0, fmt.Errorf("unterminated string")
			}
			index++
			value.WriteByte(content[index])
		case '"':
			return value.String(), index + 1, nil
		default:
			value.WriteByte(content[index])
		}
	}
	return "", 0, fmt.Errorf("unterminated string")
}

func isElixirMixIdentifierStart(char rune) bool {
	return char == '_' || unicode.IsLetter(char)
}

func isElixirMixIdentifierPart(char rune) bool {
	return isElixirMixIdentifierStart(char) || unicode.IsDigit(char) || char == '?' || char == '!'
}

func elixirMixPunctuation(char byte) (elixirMixTokenKind, bool) {
	switch char {
	case '[':
		return elixirMixOpenList, true
	case ']':
		return elixirMixCloseList, true
	case '{':
		return elixirMixOpenTuple, true
	case '}':
		return elixirMixCloseTuple, true
	case '(':
		return elixirMixOpenParen, true
	case ')':
		return elixirMixCloseParen, true
	case ',':
		return elixirMixComma, true
	case ':':
		return elixirMixColon, true
	case '.':
		return elixirMixDot, true
	default:
		return 0, false
	}
}

func isMixProject(tokens []elixirMixToken) bool {
	for index := 0; index+3 < len(tokens); index++ {
		if tokens[index].kind == elixirMixIdentifier && tokens[index].value == "use" &&
			tokens[index+1].kind == elixirMixIdentifier && tokens[index+1].value == "Mix" &&
			tokens[index+2].kind == elixirMixDot &&
			tokens[index+3].kind == elixirMixIdentifier && tokens[index+3].value == "Project" {
			return true
		}
	}
	return false
}

func mixDependencyLists(tokens []elixirMixToken) [][]elixirMixToken {
	lists := make([][]elixirMixToken, 0)
	for index := 0; index+2 < len(tokens); index++ {
		if tokens[index].kind == elixirMixIdentifier && tokens[index].value == "def" &&
			tokens[index+1].kind == elixirMixIdentifier && tokens[index+1].value == "project" {
			lists = append(lists, mixInlineProjectDependencyLists(tokens[index+2:])...)
		}
		if !isMixDepsDefinition(tokens, index) {
			continue
		}
		for next := index + 2; next < len(tokens); next++ {
			if tokens[next].kind == elixirMixIdentifier && tokens[next].value == "end" {
				break
			}
			if tokens[next].kind != elixirMixOpenList {
				continue
			}
			if end, ok := elixirMixDelimitedEnd(tokens, next, elixirMixOpenList, elixirMixCloseList); ok {
				lists = append(lists, tokens[next+1:end])
			}
			break
		}
	}
	return lists
}

func isMixDepsDefinition(tokens []elixirMixToken, index int) bool {
	if tokens[index].kind != elixirMixIdentifier || (tokens[index].value != "def" && tokens[index].value != "defp") {
		return false
	}
	return index+1 < len(tokens) && tokens[index+1].kind == elixirMixIdentifier && tokens[index+1].value == "deps"
}

// Read only a literal keyword list returned directly by project/0.
func mixInlineProjectDependencyLists(tokens []elixirMixToken) [][]elixirMixToken {
	clean := make([]elixirMixToken, 0, len(tokens))
	for _, token := range tokens {
		if token.kind != elixirMixNewline {
			clean = append(clean, token)
		}
	}
	if len(clean) >= 2 && clean[0].kind == elixirMixOpenParen && clean[1].kind == elixirMixCloseParen {
		clean = clean[2:]
	}
	if len(clean) > 0 && clean[0].kind == elixirMixComma {
		clean = clean[1:]
	}
	if len(clean) == 0 || clean[0].kind != elixirMixIdentifier || clean[0].value != "do" {
		return nil
	}
	clean = clean[1:]
	if len(clean) > 0 && clean[0].kind == elixirMixColon {
		clean = clean[1:]
	}
	if len(clean) == 0 || clean[0].kind != elixirMixOpenList {
		return nil
	}
	end, ok := elixirMixDelimitedEnd(clean, 0, elixirMixOpenList, elixirMixCloseList)
	if !ok {
		return nil
	}
	for _, entry := range mixTupleParts(clean[1:end]) {
		if len(entry) < 3 || entry[0].kind != elixirMixIdentifier || entry[0].value != "deps" || entry[1].kind != elixirMixColon || entry[2].kind != elixirMixOpenList {
			continue
		}
		if end, ok := elixirMixDelimitedEnd(entry, 2, elixirMixOpenList, elixirMixCloseList); ok && end == len(entry)-1 {
			return [][]elixirMixToken{entry[3:end]}
		}
	}
	return nil
}

func elixirMixDelimitedEnd(tokens []elixirMixToken, start int, open, close elixirMixTokenKind) (int, bool) {
	depth := 0
	for index := start; index < len(tokens); index++ {
		switch tokens[index].kind {
		case open:
			depth++
		case close:
			depth--
			if depth == 0 {
				return index, true
			}
		}
	}
	return 0, false
}

func mixDependenciesInList(tokens []elixirMixToken) []DependencyReference {
	dependencies := make([]DependencyReference, 0)
	for index := 0; index < len(tokens); index++ {
		if tokens[index].kind != elixirMixOpenTuple {
			continue
		}
		end, ok := elixirMixDelimitedEnd(tokens, index, elixirMixOpenTuple, elixirMixCloseTuple)
		if !ok {
			return dependencies
		}
		if dependency, ok := mixDependency(tokens[index+1 : end]); ok {
			dependencies = append(dependencies, dependency)
		}
		index = end
	}
	return dependencies
}

func mixDependency(tokens []elixirMixToken) (DependencyReference, bool) {
	parts := mixTupleParts(tokens)
	if len(parts) == 0 || len(parts[0]) != 1 || parts[0][0].kind != elixirMixAtom {
		return DependencyReference{}, false
	}

	name := parts[0][0].value
	if name == "" {
		return DependencyReference{}, false
	}
	options := mixDependencyOptions(parts)
	dependency := DependencyReference{
		Raw:          name,
		Name:         name,
		SourceGroup:  "deps",
		OriginKind:   OriginRegistry,
		Relationship: RelationshipDirect,
		Scope:        mixDependencyScope(options["only"]),
	}
	if len(parts) > 1 && len(parts[1]) == 1 && parts[1][0].kind == elixirMixStringToken {
		dependency.VersionConstraint = parts[1][0].value
		dependency.Raw += "@" + dependency.VersionConstraint
	}
	alias := options["hex"]
	if len(alias) == 1 && (alias[0].kind == elixirMixAtom || alias[0].kind == elixirMixStringToken) && alias[0].value != "" {
		dependency.Name = alias[0].value
	}
	umbrella := options["in_umbrella"]
	if len(umbrella) == 1 && umbrella[0].kind == elixirMixIdentifier && umbrella[0].value == "true" {
		dependency.OriginKind = OriginPath
		dependency.Attributes = map[string]string{"path": "../" + name}
	}
	for _, key := range []string{"git", "github", "path"} {
		value := options[key]
		if len(value) != 1 || value[0].kind != elixirMixStringToken || value[0].value == "" {
			continue
		}
		if key == "path" {
			dependency.OriginKind = OriginPath
			dependency.Attributes = map[string]string{"path": value[0].value}
		} else {
			dependency.OriginKind = OriginGit
			source := value[0].value
			if key == "github" {
				source = "https://github.com/" + source + ".git"
			}
			dependency.Attributes = map[string]string{"source_url": source}
			for _, refKind := range []string{"branch", "tag", "ref"} {
				ref := options[refKind]
				if len(ref) == 1 && ref[0].kind == elixirMixStringToken && ref[0].value != "" {
					dependency.Attributes["source_ref"] = ref[0].value
					dependency.Attributes["source_ref_kind"] = refKind
					break
				}
			}
		}
		break
	}
	return dependency, true
}

func mixDependencyOptions(parts [][]elixirMixToken) map[string][]elixirMixToken {
	options := make(map[string][]elixirMixToken)
	for _, part := range parts[1:] {
		clean := make([]elixirMixToken, 0, len(part))
		for _, token := range part {
			if token.kind != elixirMixNewline {
				clean = append(clean, token)
			}
		}
		if len(clean) >= 2 && clean[0].kind == elixirMixOpenList && clean[len(clean)-1].kind == elixirMixCloseList {
			clean = clean[1 : len(clean)-1]
		}
		for _, option := range mixTupleParts(clean) {
			if len(option) >= 3 && option[0].kind == elixirMixIdentifier && option[1].kind == elixirMixColon {
				options[option[0].value] = option[2:]
			}
		}
	}
	return options
}

func mixTupleParts(tokens []elixirMixToken) [][]elixirMixToken {
	parts := make([][]elixirMixToken, 0)
	start, depth := 0, 0
	for index, token := range tokens {
		switch token.kind {
		case elixirMixOpenList, elixirMixOpenTuple, elixirMixOpenParen:
			depth++
		case elixirMixCloseList, elixirMixCloseTuple, elixirMixCloseParen:
			depth--
		case elixirMixComma:
			if depth == 0 {
				parts = append(parts, tokens[start:index])
				start = index + 1
			}
		}
	}
	parts = append(parts, tokens[start:])
	return parts
}

func mixDependencyScope(only []elixirMixToken) DependencyScope {
	development := false
	for _, token := range only {
		if token.kind != elixirMixAtom {
			continue
		}
		switch token.value {
		case "test":
			return ScopeTest
		case "dev", "bench":
			development = true
		}
	}
	if development {
		return ScopeDevelopment
	}
	return ScopeRuntime
}
