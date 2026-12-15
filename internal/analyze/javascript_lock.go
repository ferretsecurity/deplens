package analyze

import "fmt"

func withUnsupportedLockfileVersions(result sourceAnalyzerResult, manager string, versions ...string) sourceAnalyzerResult {
	if len(versions) == 0 {
		return result
	}
	result.Analysis = identifiedAnalysis()
	if len(result.Dependencies) > 0 {
		result.Analysis = SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionPartial}
	}
	for _, version := range versions {
		result.Diagnostics = append(result.Diagnostics, Diagnostic{
			Severity: DiagnosticWarning,
			Code:     "unsupported-lockfile-version",
			Message:  fmt.Sprintf("%s lockfile version %s is unsupported. Dependency extraction may be incomplete.", manager, version),
		})
	}
	return result
}
