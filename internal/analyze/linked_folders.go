package analyze

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// linkedFolders finds files that only a path-glob rule knows, through a linked
// folder: a symlink to a folder inside the scan root. The walk does not enter
// links, so it records them and matches the rules against link paths later.
// Keys and paths are slash paths relative to the scan root. Backslashes stay as
// they are, so one in a file name cannot pass for a folder separator.
type linkedFolders struct {
	links     map[string][]string        // real folder to the links that lead to it
	unmatched map[string][]unmatchedFile // real folder to its files with no source
}

type unmatchedFile struct {
	name    string
	regular bool
}

func newLinkedFolders() linkedFolders {
	return linkedFolders{links: make(map[string][]string), unmatched: make(map[string][]unmatchedFile)}
}

func (l linkedFolders) addLink(scan scanRoot, linkPath string) {
	relative, err := filepath.Rel(scan.path, linkPath)
	if err != nil {
		return
	}
	if _, skipped := scan.skipped[filepath.Base(relative)]; skipped {
		return
	}
	resolved, err := filepath.EvalSymlinks(linkPath)
	if err != nil {
		return
	}
	target, err := filepath.Rel(scan.realPath, resolved)
	if err != nil || !filepath.IsLocal(target) {
		return
	}
	target = filepath.ToSlash(target)
	if target != "." {
		for _, folder := range strings.Split(target, "/") {
			if _, skipped := scan.skipped[folder]; skipped {
				return
			}
		}
	}
	link := filepath.ToSlash(relative)
	// A reported path shows a backslash as "/", so this link path would name a
	// folder that does not exist.
	if strings.Contains(link, `\`) {
		return
	}
	l.links[target] = append(l.links[target], link)
}

func (l linkedFolders) addUnmatched(slashPath string, entry fs.DirEntry) {
	folder := path.Dir(slashPath)
	l.unmatched[folder] = append(l.unmatched[folder], unmatchedFile{name: entry.Name(), regular: entry.Type().IsRegular()})
}

// A usefulLink is a link that can still find a source below its target folder.
type usefulLink struct {
	path  string
	rules []int // indexes of the detectors that need this link
}

// usefulLinks drops the links to target that cannot change a result. What a
// path glob can match below a folder depends only on the folder's states. A
// link whose states the real target also has only matches files that already
// matched at their real path. Of links with equal states, the alphabetically
// first always wins. Both still hold in every subfolder of target.
func usefulLinks(detectors []detector, target string, links []string) []usefulLink {
	// The separator makes the order that of the full link paths: "a-b/x"
	// sorts before "a/x".
	slices.SortFunc(links, func(a, b string) int { return strings.Compare(a+"/", b+"/") })
	rules := make([][]int, len(links))
	for rule, d := range detectors {
		pattern := strings.Split(d.PathGlob, "/")
		real := folderStates(pattern, target)
		seen := make(map[string]bool)
		for index, link := range links {
			states := folderStates(pattern, link)
			if real.covers(states) || seen[string(states)] {
				continue
			}
			seen[string(states)] = true
			rules[index] = append(rules[index], rule)
		}
	}
	var useful []usefulLink
	for index, link := range links {
		if len(rules[index]) > 0 {
			useful = append(useful, usefulLink{path: link, rules: rules[index]})
		}
	}
	return useful
}

// globStates has a 1 at i when pattern[:i] can match a folder.
type globStates []byte

func folderStates(pattern []string, folder string) globStates {
	states := make(globStates, len(pattern)+1)
	states[0] = 1
	states.skipRecursive(pattern)
	if folder == "." {
		return states
	}
	for segment := range strings.SplitSeq(normalizeRelativePath(folder), "/") {
		next := make(globStates, len(states))
		for i, part := range pattern {
			if states[i] == 0 {
				continue
			}
			if part == "**" {
				next[i] = 1
			} else if ok, err := path.Match(part, segment); err == nil && ok {
				next[i+1] = 1
			}
		}
		next.skipRecursive(pattern)
		states = next
	}
	return states
}

// skipRecursive lets each "**" match no segment.
func (states globStates) skipRecursive(pattern []string) {
	for i, part := range pattern {
		if states[i] == 1 && part == "**" {
			states[i+1] = 1
		}
	}
}

func (states globStates) covers(other globStates) bool {
	for i := range states {
		if other[i] > states[i] {
			return false
		}
	}
	return true
}

// folderAliases returns the paths that lead to folder through exactly one link.
// Using only one link means a loop of links cannot make endless paths.
func folderAliases(links map[string][]usefulLink, folder string) []usefulLink {
	var aliases []usefulLink
	for parent := folder; ; parent = path.Dir(parent) {
		below := folder
		if parent != "." {
			below = folder[len(parent):]
		}
		for _, link := range links[parent] {
			aliases = append(aliases, usefulLink{path: path.Join(link.path, below), rules: link.rules})
		}
		if parent == "." {
			return aliases
		}
	}
}

func (l linkedFolders) sources(scan scanRoot, ruleset Ruleset) ([]DependencySourceResult, error) {
	if len(l.links) == 0 {
		return nil, nil
	}
	// A file name rule has already had its chance at the real path.
	ruleset.detectors = slices.DeleteFunc(slices.Clone(ruleset.detectors), func(d detector) bool { return d.PathGlob == "" })
	useful := make(map[string][]usefulLink, len(l.links))
	for target, links := range l.links {
		useful[target] = usefulLinks(ruleset.detectors, target, links)
	}
	var sources []DependencySourceResult
	for folder, files := range l.unmatched {
		aliases := folderAliases(useful, folder)
		if len(aliases) == 0 {
			continue
		}
		for _, file := range files {
			source, ok, err := ruleset.sourceThroughLinks(scan, path.Join(folder, file.name), aliases)
			if err != nil {
				return nil, err
			}
			if !ok {
				continue
			}
			if !file.regular || source.Path != path.Join(folder, file.name) {
				source.dropPathEvidence()
			}
			sources = append(sources, source)
		}
	}
	return sources, nil
}

// sourceThroughLinks returns the source from the first link path, in
// alphabetical order, that a rule recognizes.
func (r Ruleset) sourceThroughLinks(scan scanRoot, realPath string, aliases []usefulLink) (DependencySourceResult, bool, error) {
	name := path.Base(realPath)
	candidates := make([]usefulLink, len(aliases))
	for index, alias := range aliases {
		candidates[index] = usefulLink{path: normalizeRelativePath(path.Join(alias.path, name)), rules: alias.rules}
	}
	slices.SortFunc(candidates, func(a, b usefulLink) int { return strings.Compare(a.path, b.path) })
	filePath := scan.path + string(os.PathSeparator) + filepath.FromSlash(realPath)
	for _, candidate := range candidates {
		selected := Ruleset{detectors: make([]detector, len(candidate.rules))}
		for i, rule := range candidate.rules {
			selected.detectors[i] = r.detectors[rule]
		}
		source, ok, _, err := selected.analyzeDependencySource(scan, filePath, name, candidate.path)
		if err != nil {
			return DependencySourceResult{}, false, err
		}
		if ok {
			source.Path, source.LinkPath = normalizeRelativePath(realPath), candidate.path
			return source, true, nil
		}
	}
	return DependencySourceResult{}, false, nil
}
