package analyze

import (
	"errors"
	"fmt"
	"strings"

	"github.com/github/actions-lockfile/go/pkg/lockfile"
)

type githubActionsLockParserConfig struct{}
type githubActionsLockParser struct{}

func newGithubActionsLockParser(githubActionsLockParserConfig) (sourceAnalyzer, error) {
	return githubActionsLockParser{}, nil
}

func (githubActionsLockParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	lock, err := lockfile.Parse(content)
	if errors.Is(err, lockfile.ErrFutureVersion) {
		return sourceAnalyzerResult{
			Recognized:  true,
			Analysis:    identifiedAnalysis(),
			Diagnostics: diagnosticsFromMessages(DiagnosticWarning, incompleteExtractionCode, []string{err.Error()}),
		}, nil
	}
	if err != nil {
		return sourceAnalyzerResult{}, fmt.Errorf("parse GitHub Actions lockfile %q: %w", path, err)
	}

	dependencies := make([]DependencyReference, 0, len(lock.Dependencies))
	for _, key := range sortedStringKeys(lock.Dependencies) {
		action := lock.Dependencies[key]
		name, _, _ := strings.Cut(key, "@")
		_, commit, _ := strings.Cut(action.Commit, "-")
		attributes := map[string]string{"source_ref": action.Ref}
		if action.Hostname != "" {
			attributes["source_url"] = "https://" + action.Hostname + "/" + name
		}
		dependencies = append(dependencies, DependencyReference{
			Raw:         key,
			Name:        name,
			Version:     commit,
			SourceGroup: "dependencies",
			OriginKind:  OriginGit,
			Scope:       ScopeRuntime,
			Attributes:  attributes,
		})
	}
	sortDependencyReferences(dependencies)
	return semanticAnalyzerResult(dependencies, nil), nil
}
