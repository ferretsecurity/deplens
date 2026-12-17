package analyze

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"
)

type gleamLockParser struct{}
type miseLockParser struct{}

func newGleamLockParser(struct{}) (sourceAnalyzer, error) { return gleamLockParser{}, nil }
func newMiseLockParser(struct{}) (sourceAnalyzer, error)  { return miseLockParser{}, nil }

var (
	lockedTOMLVersion = regexp.MustCompile(`^[0-9]+(?:\.[0-9]+)+(?:-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?$`)
	gleamHexName      = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	gleamChecksum     = regexp.MustCompile(`^[0-9A-Fa-f]{64}$`)
)

func (gleamLockParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	var lock struct {
		Packages []struct {
			Name     string
			Version  string
			Source   string
			Checksum string `toml:"outer_checksum"`
		}
		Requirements map[string]any
	}
	if err := toml.Unmarshal(content, &lock); err != nil {
		return sourceAnalyzerResult{}, fmt.Errorf("parse Gleam lockfile %q: %w", path, err)
	}
	if lock.Packages == nil || lock.Requirements == nil {
		return sourceAnalyzerResult{}, nil
	}
	var deps []DependencyReference
	var notes []string
	for _, p := range lock.Packages {
		if p.Source != "hex" || !gleamHexName.MatchString(p.Name) || !lockedTOMLVersion.MatchString(p.Version) || !gleamChecksum.MatchString(p.Checksum) {
			notes = []string{"Some Gleam packages lack a supported Hex lock entry"}
			continue
		}
		deps = append(deps, DependencyReference{
			PackageType: "hex", Name: p.Name, Version: p.Version,
			Raw:         p.Name + "@" + p.Version,
			SourceGroup: "packages", OriginKind: OriginRegistry,
			Relationship: RelationshipInconclusive,
		})
	}
	sortDependencyReferences(deps)
	return semanticAnalyzerResult(deps, notes), nil
}

func (miseLockParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	var lock struct {
		Tools map[string][]struct {
			Backend string
			Version string
		}
	}
	if err := toml.Unmarshal(content, &lock); err != nil {
		return sourceAnalyzerResult{}, fmt.Errorf("parse mise lockfile %q: %w", path, err)
	}
	if lock.Tools == nil {
		return sourceAnalyzerResult{}, nil
	}
	var deps []DependencyReference
	var notes []string
	for _, alias := range slices.Sorted(maps.Keys(lock.Tools)) {
		for _, tool := range lock.Tools[alias] {
			backend, name, _ := strings.Cut(tool.Backend, ":")
			var pkg PackageType = "generic"
			switch backend {
			case "go":
				pkg = "golang"
			case "npm", "cargo":
				pkg = PackageType(backend)
			case "core", "github", "aqua":
			case "packslip":
				var ok bool
				name, ok = strings.CutPrefix(name, "github.com/")
				if !ok {
					name = ""
				}

			default:
				name = ""
			}
			if alias == "" || !miseToolName.MatchString(name) || !lockedTOMLVersion.MatchString(tool.Version) {
				notes = []string{"Some mise tools lack a supported backend or locked version"}
				continue
			}
			deps = append(deps, DependencyReference{
				PackageType: pkg, Name: name, Version: tool.Version,
				Raw:         tool.Backend + "@" + tool.Version,
				SourceGroup: "tools", Scope: ScopeBuild,
				Relationship: RelationshipDirect,
				Attributes:   map[string]string{"backend": backend},
			})
		}
	}
	sortDependencyReferences(deps)
	return semanticAnalyzerResult(deps, notes), nil
}
