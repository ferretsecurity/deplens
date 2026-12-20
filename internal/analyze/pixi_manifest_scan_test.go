package analyze

import "testing"

func TestScanPixi(t *testing.T) {
	root := "../../testdata/python/pixi-manifest"
	standalone := scanPythonSource(t, root, "python-pixi")
	assertPythonAnalysis(t, standalone, PresencePresent, ExtractionComplete)
	if len(standalone.Dependencies) != 3 {
		t.Fatal(standalone.Dependencies)
	}
	embedded := scanPythonSource(t, root, "python-pyproject")
	assertPythonAnalysis(t, embedded, PresencePresent, ExtractionComplete)
	d := embedded.Dependencies
	if len(d) != 2 || d[0].Name != "requests" || d[1].Name != "numpy" || d[1].SourceGroup != "tool.pixi.dependencies" {
		t.Fatal(d)
	}
}

func TestScanPixiOnlyPyproject(t *testing.T) {
	root := t.TempDir()
	mustWriteFile(t, root+"/pyproject.toml", "[tool.pixi.dependencies]\nmkdocs = \"*\"\n")
	source := scanPythonSource(t, root, "python-pyproject")
	assertPythonAnalysis(t, source, PresencePresent, ExtractionComplete)
	if len(source.Dependencies) != 1 || source.Dependencies[0].Name != "mkdocs" {
		t.Fatal(source.Dependencies)
	}
}
