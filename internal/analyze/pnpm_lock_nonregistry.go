package analyze

import (
	"strings"

	"go.yaml.in/yaml/v4"
	"golang.org/x/mod/semver"
)

type pnpmLockPackageMetadata struct {
	Name       string `yaml:"name"`
	Version    string `yaml:"version"`
	Resolution struct {
		Type      string `yaml:"type"`
		Tarball   string `yaml:"tarball"`
		Directory string `yaml:"directory"`
		Integrity string `yaml:"integrity"`
		GitHosted bool   `yaml:"gitHosted"`
		Repo      string `yaml:"repo"`
		Commit    string `yaml:"commit"`
		Path      string `yaml:"path"`
	} `yaml:"resolution"`
}

type pnpmLockStoreResolution struct {
	id      pnpmLockPackageID
	key     string
	origin  OriginKind
	locator string
}

func (r pnpmLockStoreResolution) apply(dep *DependencyReference, attributes map[string]string) {
	dep.Name = r.id.name
	dep.Version = r.id.version
	dep.OriginKind = r.origin
	if r.origin == OriginPath {
		attributes["protocol"] = "file"
		attributes["path"] = strings.TrimPrefix(r.locator, "file:")
	} else {
		attributes["source_url"] = r.locator
	}
}

func (file pnpmLockFile) nonRegistryPackage(key string) pnpmLockStoreResolution {
	record := file.Packages[key]
	if record.Kind != yaml.MappingNode {
		return pnpmLockStoreResolution{}
	}

	major, _, _ := strings.Cut(file.LockfileVersion, ".")
	legacy := major == "5" || major == "6"
	name, locator := "", key
	if !legacy {
		name, locator = pnpmLockNamedLocator(key)
		if !npmOverrideName.MatchString(name) {
			return pnpmLockStoreResolution{}
		}
	}

	switch {
	case pnpmLockURL(locator), strings.HasPrefix(locator, "file:"), isPackageJSONGitSpecifier(locator):
	case legacy && (strings.HasPrefix(locator, "@") || strings.HasPrefix(locator, "github.com/")):
	default:
		return pnpmLockStoreResolution{}
	}

	var metadata pnpmLockPackageMetadata
	if err := record.Decode(&metadata); err != nil ||
		strings.Count(metadata.Version, ".") < 2 || !semver.IsValid("v"+strings.TrimPrefix(metadata.Version, "v")) {
		return pnpmLockStoreResolution{}
	}
	if legacy {
		name = metadata.Name
	}
	if !npmOverrideName.MatchString(name) || (metadata.Name != "" && metadata.Name != name) {
		return pnpmLockStoreResolution{}
	}
	origin, source := metadata.locatorOrigin(locator, legacy)
	if origin == "" {
		return pnpmLockStoreResolution{}
	}

	return pnpmLockStoreResolution{
		id:      pnpmLockPackageID{name: name, version: metadata.Version},
		key:     key,
		origin:  origin,
		locator: source,
	}
}

func (m pnpmLockPackageMetadata) locatorOrigin(locator string, legacy bool) (OriginKind, string) {
	resolution := m.Resolution
	switch {
	case strings.HasPrefix(locator, "file:"):
		path := strings.TrimPrefix(locator, "file:")
		if path == "" || resolution.Repo != "" || resolution.Commit != "" || resolution.Path != "" || resolution.GitHosted ||
			(resolution.Type != "" && resolution.Type != "directory" && resolution.Type != "tarball") ||
			(resolution.Directory != "" && resolution.Directory != path) ||
			(resolution.Tarball != "" && resolution.Tarball != locator) {
			break
		}
		if resolution.Directory != "" || resolution.Tarball != "" || resolution.Integrity != "" {
			return OriginPath, locator
		}
	case resolution.Type == "git":
		if !isPackageJSONGitSpecifier(locator) || resolution.Directory != "" || resolution.Tarball != "" ||
			resolution.Commit == "" || strings.ContainsAny(resolution.Commit, "&#") {
			break
		}
		remote, fragment, _ := strings.Cut(locator, "#")
		expected := resolution.Commit
		if resolution.Path != "" {
			expected += "&path:" + resolution.Path
		}
		if fragment == expected && pnpmLockGitRepositoryMatches(remote, resolution.Repo) {
			return OriginGit, locator
		}
	case pnpmLockURL(resolution.Tarball):
		if (resolution.Type != "" && resolution.Type != "tarball") || resolution.Directory != "" ||
			resolution.Repo != "" || resolution.Commit != "" {
			break
		}
		_, tarballPath, _ := strings.Cut(resolution.Tarball, "://")
		if legacy && locator == "@"+tarballPath {
			locator = resolution.Tarball
		}
		expected := resolution.Tarball
		if resolution.Path != "" {
			if strings.Contains(expected, "#") {
				break
			}
			expected += "#path:" + resolution.Path
		}
		if locator == expected {
			if resolution.GitHosted {
				return OriginGit, locator
			}
			return OriginURL, locator
		}
		if legacy && resolution.Path == "" {
			hostedPath, hosted := strings.CutPrefix(resolution.Tarball, "https://codeload.github.com/")
			repo, commit, ok := strings.Cut(hostedPath, "/tar.gz/")
			if hosted && ok && strings.Count(repo, "/") == 1 && commit != "" &&
				!strings.ContainsAny(commit, "/?#") && locator == "github.com/"+repo+"/"+commit {
				return OriginGit, resolution.Tarball
			}
		}
	}
	return "", ""
}

func pnpmLockGitRepositoryMatches(remote, repo string) bool {
	if repo == "" {
		return false
	}
	remote = strings.TrimPrefix(remote, "git+")
	if repo == remote {
		return true
	}
	scheme, address, ok := strings.Cut(remote, "://")
	if !ok {
		return false
	}
	host, path, ok := strings.Cut(address, "/")
	if !ok {
		return false
	}
	// Some pnpm locators prefix an SCP-style repository with git+https://.
	// A numeric port is part of the authority of a regular URL.
	if scheme == "https" && repo == address {
		_, authority, hasUser := strings.Cut(host, "@")
		_, folder, hasFolder := strings.Cut(authority, ":")
		return hasUser && hasFolder && strings.Trim(folder, "0123456789") != ""
	}
	return scheme == "ssh" && !strings.Contains(host, ":") && repo == host+":"+path
}

func pnpmLockURL(locator string) bool {
	return strings.HasPrefix(locator, "https://") || strings.HasPrefix(locator, "http://")
}

func pnpmLockNamedLocator(key string) (string, string) {
	start := 0
	if strings.HasPrefix(key, "@") {
		slash := strings.IndexByte(key, '/')
		if slash == -1 {
			return "", ""
		}
		start = slash + 1
	}
	name, locator, ok := strings.Cut(key[start:], "@")
	if !ok {
		return "", ""
	}
	return key[:start] + name, locator
}

func (file pnpmLockFile) importerStoreResolution(name, locator string) (pnpmLockStoreResolution, string) {
	if len(file.Packages) == 0 || !strings.ContainsAny(locator, ":/@") {
		return pnpmLockStoreResolution{}, ""
	}
	end := len(locator)
	for {
		key := locator[:end]
		if _, ok := file.Packages[key]; ok {
			return file.nonRegistryPackage(key), locator[end:]
		}
		named := name + "@" + key
		if _, ok := file.Packages[named]; ok {
			return file.nonRegistryPackage(named), locator[end:]
		}
		end = pnpmLockTrailingContextStart(key)
		if end == -1 {
			return pnpmLockStoreResolution{}, ""
		}
	}
}

// Try the full locator before removing parenthesized contexts, so literal
// parentheses in a URL or file path can still match their package-store key.
func pnpmLockTrailingContextStart(locator string) int {
	if !strings.HasSuffix(locator, ")") {
		return -1
	}
	depth := 0
	for i := len(locator) - 1; i >= 0; i-- {
		switch locator[i] {
		case ')':
			depth++
		case '(':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}
