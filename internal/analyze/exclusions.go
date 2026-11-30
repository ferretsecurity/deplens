package analyze

import (
	"fmt"
	"slices"
)

// Exclude filters a fully validated, composed ruleset, preserving detector order.
// Only explicit exclusions affect policy prerequisites; custom-base absence does not.
func (r Ruleset) Exclude(detectorIDs, checkIDs []string, presets ...string) (Ruleset, error) {
	presetIDs, err := presetExclusions(presets, r)
	if err != nil {
		return Ruleset{}, err
	}
	detectorIDs = append(slices.Clone(detectorIDs), presetIDs...)
	removed := make(map[DetectorID]bool)
	for _, id := range detectorIDs {
		if !slices.ContainsFunc(r.detectors, func(d detector) bool { return string(d.ID) == id }) {
			return Ruleset{}, fmt.Errorf("unknown detector ID %q", id)
		}
		removed[DetectorID(id)] = true
	}
	checks := make(map[CheckID]bool)
	for _, id := range checkIDs {
		if !slices.ContainsFunc(r.checks, func(c check) bool { return string(c.ID) == id }) {
			return Ruleset{}, fmt.Errorf("unknown check ID %q", id)
		}
		checks[CheckID(id)] = true
	}
	result := Ruleset{disabledDetectors: slices.Clone(r.disabledDetectors)}
	for _, d := range r.detectors {
		if removed[d.ID] {
			result.disabledDetectors = append(result.disabledDetectors, d.ID)
		} else {
			result.detectors = append(result.detectors, d)
			result.detectorIDs = append(result.detectorIDs, d.ID)
		}
	}
	for _, c := range r.checks {
		if !checks[c.ID] {
			result.checks = append(result.checks, c)
		}
	}
	return result, nil
}
