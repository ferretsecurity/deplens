package analyze

import (
	"fmt"
	"regexp"
	"strings"
)

// Treat shell commands and percent literals as single Ruby expressions. Their
// contents can include glob patterns, comments and even apparent gem calls.
func gemspecSource(path, text string) (string, error) {
	var out strings.Builder
	for i := 0; i < len(text); {
		start := i
		switch {
		case text[i] == '#':
			for i < len(text) && text[i] != '\n' {
				i++
			}
			continue
		case text[i] == '=' && (i == 0 || text[i-1] == '\n') && gemspecBlockStart.MatchString(text[i:]):
			end, err := gemspecBlockEnd(path, text[i:], "=end", false)
			if err != nil {
				return "", err
			}
			i += end
			out.WriteByte('\n')
			continue
		case strings.HasPrefix(text[i:], "<<") && gemspecHeredoc.MatchString(text[i:]):
			match := gemspecHeredoc.FindStringSubmatch(text[i:])
			marker := strings.Trim(match[2], "'\"")
			end, err := gemspecBlockEnd(path, text[i:], marker, match[1] != "")
			if err != nil {
				return "", err
			}
			i += end
			out.WriteString("dynamic\n")
			continue
		case text[i] == '%' && i+2 < len(text) && strings.ContainsRune("wWiIqQxrs", rune(text[i+1])) && strings.ContainsRune("([{<|/!", rune(text[i+2])):
			i += 2
		case text[i] == '/' && gemspecMatchOperator(text[:i]):
		case text[i] == '\'' || text[i] == '"' || text[i] == '`':
		default:
			out.WriteByte(text[i])
			i++
			continue
		}
		open := text[i]
		close := open
		if index := strings.IndexByte("([{<", open); index >= 0 {
			close = ")]}>"[index]
		}
		i++
		depth := 1
		for i < len(text) && depth > 0 {
			c := text[i]
			i++
			switch c {
			case '\\':
				if i < len(text) {
					i++
				}
			case close:
				depth--
			case open:
				depth++
			}
		}
		if depth != 0 {
			return "", fmt.Errorf("parse gemspec %q: unterminated literal", path)
		}
		switch text[start] {
		case '\'', '"':
			out.WriteString(text[start:i])
		case '%':
			value := text[start+3 : i-1]
			if text[start+1] == 'q' && gemspecLiteralName.MatchString(value) {
				end := i
				if strings.HasPrefix(text[end:], ".freeze") {
					end += len(".freeze")
				}
				tail := strings.TrimLeft(text[end:], " \t")
				if tail == "" || strings.ContainsRune(",)\r\n#", rune(tail[0])) {
					out.WriteByte('\'')
					out.WriteString(value)
					out.WriteByte('\'')
					i = end
					continue
				}
			}
			out.WriteString("dynamic")
		default:
			out.WriteString("dynamic")
		}
	}
	return out.String(), nil
}

var gemspecLiteralName = regexp.MustCompile(`^[a-zA-Z0-9_.-]+$`)

var gemspecBlockStart = regexp.MustCompile(`^=begin(?:\s|$)`)
var gemspecHeredoc = regexp.MustCompile(`^<<([-~]?)([a-zA-Z_]\w*|'\w+'|"\w+")[ \t]*\r?\n`)

func gemspecMatchOperator(prefix string) bool {
	prefix = strings.TrimRight(prefix, " \t")
	return strings.HasSuffix(prefix, "=~") || strings.HasSuffix(prefix, "!~")
}

func gemspecBlockEnd(path, text, marker string, indent bool) (int, error) {
	for offset := 0; offset < len(text); {
		line, _, more := strings.Cut(text[offset:], "\n")
		offset += len(line)
		if more {
			offset++
		}
		if indent {
			line = strings.TrimLeft(line, " \t")
		}
		if strings.TrimSuffix(line, "\r") == marker {
			return offset, nil
		}
	}
	return 0, fmt.Errorf("parse gemspec %q: missing %s", path, marker)
}
