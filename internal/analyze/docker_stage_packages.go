package analyze

import (
	"maps"
	"regexp"
	"strings"
)

// Track only facts that prove an expansion is one package operand, never a
// flag. Each architecture must establish its own pins before the final FROM.
type dockerPackageStages struct {
	stages   map[string]map[string]bool
	versions map[string]bool
	packages map[string]bool
	selected bool
}

var (
	dockerSingleEnv      = regexp.MustCompile(`(?i)^ENV[ \t]+([a-z_][a-z0-9_]*)[ =](\S+)$`)
	dockerNumericVersion = regexp.MustCompile(`^[0-9][A-Za-z0-9.:+~-]*$`)
	dockerPackagePin     = regexp.MustCompile(`^[a-z0-9][a-z0-9.+-]*=\$\{([A-Za-z_]\w*)\}$`)
	dockerAptPrefix      = regexp.MustCompile(`^\s*(?:apt(?:-get)?\s+update\s*&&\s*)?$`)
)

func (s *dockerPackageStages) from(image, alias string) {
	s.selected = false
	s.versions = nil
	s.packages = nil
	if s.stages == nil {
		return
	}
	// A duplicate alias makes parent selection ambiguous.
	if _, exists := s.stages[alias]; exists {
		s.stages = nil
		return
	}
	if prefix, ok := strings.CutSuffix(image, "-${TARGETARCH}"); ok && prefix != "" {
		s.selected = true
		prefix = strings.ToLower(prefix) + "-"
		for stage, pins := range s.stages {
			if !strings.HasPrefix(stage, prefix) {
				continue
			}
			if s.packages == nil {
				s.packages = maps.Clone(pins)
			} else {
				for k := range s.packages {
					if !pins[k] {
						delete(s.packages, k)
					}
				}
			}
		}
	}
	if alias != "" {
		if s.packages == nil {
			s.packages = make(map[string]bool)
		}
		s.stages[alias] = s.packages
		s.versions = make(map[string]bool)
	}
}

func (s *dockerPackageStages) inherited() map[string]bool {
	if !s.selected {
		return nil
	}
	return s.packages
}

func (s *dockerPackageStages) env(line string) {
	if s.packages == nil {
		return
	}
	m := dockerSingleEnv.FindStringSubmatch(line)
	if m == nil {
		// Multiple assignments may overwrite a previously proven binding.
		clear(s.versions)
		clear(s.packages)
		return
	}
	key, value := m[1], m[2]
	pin := dockerPackagePin.FindStringSubmatch(value)
	if !s.selected && pin != nil && s.versions[pin[1]] {
		s.packages[key] = true
	} else {
		delete(s.packages, key)
	}
	if s.versions != nil {
		s.versions[key] = dockerNumericVersion.MatchString(value)
	}
}
