package analyze

import (
	"fmt"
	"strings"

	"golang.org/x/mod/module"
)

type goSumParserConfig struct{}

type goSumParser struct{}

func newGoSumParser(goSumParserConfig) (sourceAnalyzer, error) {
	return goSumParser{}, nil
}

func (goSumParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	dependencies := make([]DependencyReference, 0)
	incomplete := make([]string, 0)
	seen := make(map[module.Version]bool)
	for index, line := range strings.Split(string(content), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		if len(fields) != 3 {
			incomplete = append(incomplete, fmt.Sprintf("%s line %d: expected module, version, and checksum", path, index+1))
			continue
		}
		mod := module.Version{Path: fields[0], Version: strings.TrimSuffix(fields[1], "/go.mod")}
		if err := module.Check(mod.Path, mod.Version); err != nil {
			incomplete = append(incomplete, fmt.Sprintf("%s line %d: %s", path, index+1, err))
			continue
		}
		if seen[mod] {
			continue
		}
		seen[mod] = true
		dependencies = append(dependencies, DependencyReference{
			Raw:     mod.Path + " " + mod.Version,
			Name:    mod.Path,
			Version: mod.Version,
		})
	}
	sortDependencyReferences(dependencies)
	return semanticAnalyzerResult(dependencies, incomplete), nil
}
