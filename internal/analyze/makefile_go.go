package analyze

import (
	"fmt"
	"strings"
)

type makefileGoConfig struct{}
type makefileGoParser struct{}

func newMakefileGoParser(makefileGoConfig) (sourceAnalyzer, error) {
	return makefileGoParser{}, nil
}

func (makefileGoParser) Analyze(_ string, content []byte) (sourceAnalyzerResult, error) {
	var deps []DependencyReference
	lines := strings.Split(strings.ReplaceAll(string(content), "\r\n", "\n"), "\n")
	defineDepth := 0
	for i := 0; i < len(lines); i++ {
		start := i
		line := lines[i]
		recipe := strings.HasPrefix(line, "\t")
		var command strings.Builder
		for strings.HasSuffix(line, "\\") && i+1 < len(lines) {
			command.WriteString(line)
			command.WriteByte('\n')
			i++
			line = strings.TrimPrefix(lines[i], "\t")
		}
		if !recipe {
			fields := strings.Fields(lines[start])
			for len(fields) > 0 && (fields[0] == "override" || fields[0] == "export" || fields[0] == "private") {
				fields = fields[1:]
			}
			if len(fields) > 1 && fields[0] == "define" {
				defineDepth++
			} else if len(fields) > 0 && fields[0] == "endef" && defineDepth > 0 {
				defineDepth--
			}
			continue
		}
		if defineDepth > 0 {
			continue
		}
		command.WriteString(line)
		script := strings.TrimLeft(command.String(), "\t @+-")
		if !strings.Contains(script, "install") {
			continue
		}
		packages, err := commandGo.shellPackages(script, fmt.Sprintf("recipe line %d", start+1))
		if err == nil {
			deps = append(deps, packages.installs...)
		}
	}
	if len(deps) == 0 {
		return sourceAnalyzerResult{}, nil
	}
	return semanticAnalyzerResult(deps, nil), nil
}
