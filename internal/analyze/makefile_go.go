package analyze

import (
	"fmt"
	"strings"

	"golang.org/x/mod/module"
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
		refs, err := shellInstallDependencies(script, fmt.Sprintf("recipe line %d", start+1), goInstallPackages)
		if err == nil {
			deps = append(deps, refs...)
		}
	}
	if len(deps) == 0 {
		return sourceAnalyzerResult{}, nil
	}
	return semanticAnalyzerResult(deps, nil), nil
}

func goInstallPackages(words []shellWord, group string) []DependencyReference {
	if len(words) < 3 || !words[0].literal || words[0].value != "go" || !words[1].literal || words[1].value != "install" {
		return nil
	}
	var deps []DependencyReference
	for i := 2; i < len(words); i++ {
		word := words[i]
		if !word.literal {
			break
		}
		if flag, _, attached := strings.Cut(word.value, "="); strings.HasPrefix(flag, "-") {
			switch flag {
			case "-v", "-x", "-race", "-trimpath", "--":
			case "-tags", "-ldflags", "-gcflags", "-mod", "-modfile", "-buildmode":
				if !attached {
					i++
				}
			default:
				return deps
			}
			continue
		}
		name, version, pinned := strings.Cut(word.value, "@")
		host, _, _ := strings.Cut(name, "/")
		if !strings.Contains(host, ".") || strings.Contains(name, "...") || module.CheckImportPath(name) != nil {
			continue
		}
		if pinned && (version == "" || module.CheckFilePath(version) != nil || strings.ContainsAny(version, "/$@ ")) {
			continue
		}
		deps = append(deps, DependencyReference{PackageType: "golang", Raw: word.value, Name: name, VersionConstraint: version,
			SourceGroup: group, Scope: ScopeBuild, Relationship: RelationshipDirect})
	}
	return deps
}
