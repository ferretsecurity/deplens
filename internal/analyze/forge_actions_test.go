package analyze

import "testing"

func TestForgeRepositoryRejectsAmbiguousNames(t *testing.T) {
	p := githubActionsWorkflowParser{forge: true}
	for _, raw := range []string{"https://example.org/repo@v1", "https://user@example.org/team/repo@v1", "https://example.org/team/../repo@v1", "actions/checkout@${{ inputs.ref }}", "https://example.org/team/repo?x=y@v1"} {
		if d, ok := p.repositoryDependency(raw, "steps"); ok {
			t.Errorf("%q: %+v", raw, d)
		}
	}
}
