package analyze

import "fmt"

type denoJSONCParserConfig struct{}

type denoJSONCParser struct{}

func newDenoJSONCParser(denoJSONCParserConfig) (sourceAnalyzer, error) {
	return denoJSONCParser{}, nil
}

func (denoJSONCParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	jsonContent, err := normalizeJSONC(content)
	if err != nil {
		return sourceAnalyzerResult{}, fmt.Errorf("parse Deno JSONC configuration %q: %w", path, err)
	}
	return denoJSONParser{}.Analyze(path, jsonContent)
}

// normalizeJSONC removes comments and trailing commas without interpreting
// comment-like text inside JSON strings.
func normalizeJSONC(content []byte) ([]byte, error) {
	return normalizeJSONConfig(content, false)
}

// JSON5 mode also accepts single-quoted strings and bare ASCII identifier keys.
func normalizeJSONConfig(content []byte, json5 bool) ([]byte, error) {
	withoutComments := make([]byte, 0, len(content))
	var quote byte
	escaped := false

	for index := 0; index < len(content); index++ {
		current := content[index]
		if quote != 0 {
			if current == '\\' && index+1 < len(content) {
				index++
				if !json5 || content[index] != '\'' {
					withoutComments = append(withoutComments, '\\')
				}
				withoutComments = append(withoutComments, content[index])
				continue
			}
			if current == quote {
				quote = 0
				current = '"'
			} else if current == '"' {
				withoutComments = append(withoutComments, '\\')
			}
			withoutComments = append(withoutComments, current)
			continue
		}
		if current == '"' || json5 && current == '\'' {
			quote = current
			withoutComments = append(withoutComments, '"')
			continue
		}
		switch current {
		case '/':
			if index+1 == len(content) {
				withoutComments = append(withoutComments, current)
				continue
			}

			switch content[index+1] {
			case '/':
				index += 2
				for index < len(content) && content[index] != '\n' && content[index] != '\r' {
					index++
				}
				if index < len(content) {
					withoutComments = append(withoutComments, content[index])
				}
			case '*':
				if json5 {
					withoutComments = append(withoutComments, ' ')
				}
				index += 2
				terminated := false
				for index < len(content) {
					if content[index] == '*' && index+1 < len(content) && content[index+1] == '/' {
						index++
						terminated = true
						break
					}
					if content[index] == '\n' || content[index] == '\r' {
						withoutComments = append(withoutComments, content[index])
					}
					index++
				}
				if !terminated {
					return nil, fmt.Errorf("unterminated block comment")
				}
			default:
				withoutComments = append(withoutComments, current)
			}
		default:
			withoutComments = append(withoutComments, current)
		}
	}

	if quote != 0 {
		return nil, fmt.Errorf("unterminated string")
	}

	result := make([]byte, 0, len(withoutComments))
	inString := false
	for index := 0; index < len(withoutComments); index++ {
		current := withoutComments[index]
		if inString {
			result = append(result, current)
			if escaped {
				escaped = false
			} else if current == '\\' {
				escaped = true
			} else if current == '"' {
				inString = false
			}
			continue
		}

		if current == '"' {
			inString = true
			result = append(result, current)
			continue
		}
		if json5 && isBareKeyStart(current) {
			end := index + 1
			for end < len(withoutComments) && (isBareKeyStart(withoutComments[end]) || withoutComments[end] >= '0' && withoutComments[end] <= '9') {
				end++
			}
			next := end
			for next < len(withoutComments) && isJSONWhitespace(withoutComments[next]) {
				next++
			}
			if next < len(withoutComments) && withoutComments[next] == ':' {
				result = append(result, '"')
				result = append(result, withoutComments[index:end]...)
				result = append(result, '"')
			} else {
				result = append(result, withoutComments[index:end]...)
			}
			index = end - 1
			continue
		}
		if current == ',' {
			next := index + 1
			for next < len(withoutComments) && isJSONWhitespace(withoutComments[next]) {
				next++
			}
			if next < len(withoutComments) && (withoutComments[next] == '}' || withoutComments[next] == ']') {
				continue
			}
		}
		result = append(result, current)
	}
	return result, nil
}

func isJSONWhitespace(value byte) bool {
	return value == ' ' || value == '\t' || value == '\n' || value == '\r'
}

func isBareKeyStart(c byte) bool {
	return c == '_' || c == '$' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}
