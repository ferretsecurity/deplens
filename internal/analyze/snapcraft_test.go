package analyze

import "testing"

func TestSnapcraftConditionalEntry(t *testing.T) {
	result, err := (snapcraftParser{}).Analyze("snapcraft.yaml", []byte(`parts:
  app:
    build-packages:
      - on amd64: [gcc]
      - cmake
`))
	if err != nil {
		t.Fatal(err)
	}
	if result.Analysis.Extraction != ExtractionPartial || len(result.Diagnostics) != 1 || len(result.Dependencies) != 1 || result.Dependencies[0].Name != "cmake" {
		t.Fatalf("unexpected result: %+v", result)
	}
}
