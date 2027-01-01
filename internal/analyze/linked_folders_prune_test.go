package analyze

import (
	"math/rand/v2"
	"path"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// firstMatch returns the alphabetically first link path to the file that the
// pattern matches, or "".
func firstMatch(pattern string, links []string, below, name string) string {
	var matches []string
	for _, link := range links {
		linkPath := normalizeRelativePath(path.Join(link, below, name))
		if pathGlobMatches(pattern, linkPath) {
			matches = append(matches, linkPath)
		}
	}
	if len(matches) == 0 {
		return ""
	}
	return slices.Min(matches)
}

func TestUsefulLinksGiveTheSameFirstMatchAsAllLinks(t *testing.T) {
	segments := []string{"a", "a-b", "b", "x"}
	var links []string
	for _, first := range segments {
		links = append(links, first)
		for _, second := range segments {
			links = append(links, first+"/"+second)
		}
	}
	targets := []string{".", "a", "x", "x/a", "b/x/a"}
	random := rand.New(rand.NewPCG(1, 2))
	for _, pattern := range []string{"**/x/*", "**/x/*/**/*", "**/x/**", "x/*.txt", "*/f.txt", "**/a/*/metadata.json", "a/**/b"} {
		matched := 0
		for range 100 {
			some := make([]string, 1+random.IntN(8))
			for index := range some {
				some[index] = links[random.IntN(len(links))]
			}
			// The walk does not enter links, so it never finds a link below another.
			all := slices.Clone(some)
			some = slices.DeleteFunc(some, func(link string) bool {
				return strings.Contains(link, "/") && slices.Contains(all, path.Dir(link))
			})
			for _, target := range targets {
				var kept []string
				for _, link := range usefulLinks([]detector{{PathGlob: pattern}}, target, slices.Clone(some)) {
					kept = append(kept, link.path)
				}
				for _, below := range []string{".", "a", "x", "b/x", "a/a"} {
					for _, name := range []string{"f.txt", "metadata.json", "b", "x"} {
						// A file that matches at its real path never gets here.
						if pathGlobMatches(pattern, path.Join(target, below, name)) {
							continue
						}
						want := firstMatch(pattern, some, below, name)
						if got := firstMatch(pattern, kept, below, name); got != want {
							t.Fatalf("%s: links %q to %q, file %s/%s: kept %q give %q, want %q", pattern, some, target, below, name, kept, got, want)
						}
						if want != "" {
							matched++
						}
					}
				}
			}
		}
		if matched == 0 {
			t.Errorf("%s: no case had a match", pattern)
		}
	}
}

func TestUsefulLinksStayFewForManyLinks(t *testing.T) {
	var links []string
	for index := range 1000 {
		n := strconv.Itoa(index)
		links = append(links, n+"/.github", ".github/"+n)
	}

	kept := usefulLinks(mustLoadDefaultRules(t).detectors, "files", links)

	if len(kept) == 0 || len(kept) > 20 {
		t.Errorf("expected a few useful links, got %d", len(kept))
	}
}
