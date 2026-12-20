package analyze

import "testing"

func TestUnityEditorVersion(t *testing.T) {
	parser := unityEditorParser{}
	const v = "m_EditorVersion: 6000.0.2b1"
	for _, input := range []string{"m_StandardAssetsVersion: 0", "m_EditorVersion: latest", v + " # comment", v + "\n" + v, "m_EditorVersionWithRevision: 6000.0.2b1 (123456789abc)"} {
		got, err := parser.Analyze("", []byte(input))
		if err != nil || got.Recognized || len(got.Dependencies) != 0 {
			t.Fatal(input, got, err)
		}
	}
	for _, suffix := range []string{"", "6000.0.1b1 (123456789abc)", "6000.0.2b1 (invalid)"} {
		got, err := parser.Analyze("", []byte("\uFEFF"+v+"\r\nm_EditorVersionWithRevision: "+suffix+"\r\n"))
		if err != nil || len(got.Dependencies) != 1 || got.Dependencies[0].Attributes["revision"] != "" || got.Dependencies[0].VersionConstraint != "6000.0.2b1" {
			t.Fatal(got, err)
		}
	}
}
