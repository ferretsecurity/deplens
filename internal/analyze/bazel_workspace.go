package analyze

import (
	"regexp"
	"strings"

	sitter "github.com/tree-sitter/go-tree-sitter"
)

type bazelWorkspaceParser struct{}

func newBazelWorkspaceParser(struct{}) (sourceAnalyzer, error) { return bazelWorkspaceParser{}, nil }

func (bazelWorkspaceParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	result, err := bazelCalls(path, content, bazelWorkspaceFile)
	// Other repository rules and macros can supply dependencies too.
	if err == nil && len(result.Dependencies) == 0 && len(result.Diagnostics) == 0 {
		result.Analysis = identifiedAnalysis()
	}
	return result, err
}

var bazelGitHubArchive = regexp.MustCompile(`^https://github\.com/([A-Za-z0-9_-]+/[A-Za-z0-9_.-]+)/(?:archive/(?:refs/tags/)?([A-Za-z0-9_.+-]+)\.(?:tar\.gz|zip)|releases/download/([A-Za-z0-9_.+-]+)/[A-Za-z0-9_.+-]+)$`)

func bazelArchive(args *sitter.Node, content []byte) (DependencyReference, bool) {
	var dep DependencyReference
	seen := map[string]bool{}
	for _, arg := range namedChildren(args) {
		if arg.Kind() == "comment" {
			continue
		}
		if arg.Kind() != "keyword_argument" {
			return DependencyReference{}, false
		}
		key := arg.ChildByFieldName("name").Utf8Text(content)
		if seen[key] {
			return DependencyReference{}, false
		}
		seen[key] = true
		if key != "url" && key != "urls" {
			continue
		}
		if seen["url"] && seen["urls"] {
			return DependencyReference{}, false
		}
		value := arg.ChildByFieldName("value")
		urls := []*sitter.Node{value}
		if key == "urls" {
			if value.Kind() != "list" {
				return DependencyReference{}, false
			}
			urls = namedChildren(value)
		}
		for _, node := range urls {
			if node.Kind() == "comment" {
				continue
			}
			raw, ok := pythonDependencyStringLiteral(node.Utf8Text(content))
			if !ok {
				return DependencyReference{}, false
			}
			m := bazelGitHubArchive.FindStringSubmatch(raw)
			if m == nil {
				if strings.HasPrefix(raw, "https://github.com/") {
					return DependencyReference{}, false
				}
				continue // A mirror is an alternative location for the same archive.
			}
			name, ref := m[1], m[2]+m[3]
			if strings.HasSuffix(name, "/.") || strings.HasSuffix(name, "/..") || ref == "." || ref == ".." {
				return DependencyReference{}, false
			}
			if dep.Name != "" {
				if !strings.EqualFold(name, dep.Name) || ref != dep.Attributes["source_ref"] {
					return DependencyReference{}, false
				}
				continue
			}
			dep = DependencyReference{Name: name, Raw: raw, PackageType: "github", OriginKind: OriginURL, Scope: ScopeBuild, Relationship: RelationshipDirect, SourceGroup: "http_archive",
				Attributes: map[string]string{"source_url": raw, "source_ref": ref, "source_ref_kind": "revision"}}
		}
	}
	return dep, dep.Name != ""
}

const bazelGitRules = "@bazel_tools//tools/build_defs/repo:git.bzl"

var bazelGitRemote = regexp.MustCompile(`^https://github\.com/([a-zA-Z0-9_-]+/[a-zA-Z0-9_.-]+)$`)
var bazelGitCommit = regexp.MustCompile(`^[0-9a-fA-F]{40}$`)
var bazelGitTag = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.+/-]*$`)

func bazelGitRepository(args *sitter.Node, content []byte, group string, scope DependencyScope) (DependencyReference, bool) {
	var empty DependencyReference
	fields := map[string]string{}
	for _, arg := range namedChildren(args) {
		if arg.Kind() == "comment" {
			continue
		}
		if arg.Kind() != "keyword_argument" {
			return empty, false
		}
		key := arg.ChildByFieldName("name").Utf8Text(content)
		switch key {
		case "branch":
			return empty, false
		case "remote", "commit", "tag", "name":
			val, ok := pythonDependencyStringLiteral(arg.ChildByFieldName("value").Utf8Text(content))
			if !ok || val == "" || fields[key] != "" {
				return empty, false
			}
			fields[key] = val
		}
	}
	remote := fields["remote"]
	match := bazelGitRemote.FindStringSubmatch(strings.TrimSuffix(remote, ".git"))
	if match == nil || strings.HasSuffix(match[1], "/.") || strings.HasSuffix(match[1], "/..") || fields["name"] == "" {
		return empty, false
	}
	kind, ref := "commit", fields["commit"]
	if tag := fields["tag"]; tag != "" {
		if ref != "" || !bazelGitTag.MatchString(tag) || strings.Contains(tag, "..") || strings.HasSuffix(tag, "/") {
			return empty, false
		}
		kind, ref = "tag", tag
	} else if !bazelGitCommit.MatchString(ref) {
		return empty, false
	}
	return DependencyReference{
		Name:         match[1],
		Raw:          remote,
		PackageType:  "github",
		OriginKind:   OriginGit,
		Scope:        scope,
		Relationship: RelationshipDirect,
		SourceGroup:  group,
		Attributes:   map[string]string{"source_url": remote, "source_ref": ref, "source_ref_kind": kind},
	}, true
}
