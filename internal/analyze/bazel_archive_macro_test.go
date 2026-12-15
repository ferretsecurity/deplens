package analyze

import "testing"

func TestBazelArchiveMacroRecognition(t *testing.T) {
	const load = "load('@bazel_tools//tools/build_defs/repo:http.bzl', 'http_archive')\n"
	const call = "http_archive(url='https://github.com/example/demo/archive/v1.zip')"
	parser := bazelArchiveMacroParser{}
	for _, src := range []string{
		call, "# " + load + call, load + "# " + call, load + "other." + call,
		load + "def fake(http_archive):\n    " + call,
		load + "http_archive = custom\n" + call,
		"load('@bazel_tools//tools/build_defs/repo:http.bzl', alias='http_archive')\n" + call,
		load + "wrapper(" + call + ")",
	} {
		result, err := parser.Analyze("deps.bzl", []byte(src))
		if err != nil || result.Recognized {
			t.Errorf("%s: %+v %v", src, result, err)
		}
	}
	result, err := parser.Analyze("deps.bzl", []byte(load+call+"\nhttp_archive(url=dynamic)"))
	if err != nil || len(result.Dependencies) != 1 || result.Analysis.Extraction != ExtractionPartial {
		t.Fatal(result, err)
	}
}
