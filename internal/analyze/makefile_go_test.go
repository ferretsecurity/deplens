package analyze

import "testing"

func TestMakefileGoRecipeBoundaries(t *testing.T) {
	content := "EXAMPLE = \\\n\tgo install example.com/from-variable@latest\n" +
		"define EXAMPLE\n\tgo install example.com/from-define@latest\nendef\n" +
		"tools:\n\t# go install example.com/from-comment@latest\n" +
		"\t@echo 'go install example.com/from-echo@latest'\n" +
		"\tgo install ./cmd/local . fmt $TOOL\n" +
		"\tgo install -ldflags example.com/flag-value example.com/no-version\n"
	result, err := (makefileGoParser{}).Analyze("makefile", []byte(content))
	if err != nil || len(result.Dependencies) != 1 || result.Dependencies[0].Raw != "example.com/no-version" {
		t.Fatalf("Analyze = %+v, %v", result, err)
	}
}
