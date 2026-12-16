package analyze

import "testing"

func TestGradleLiteralVersionScope(t *testing.T) {
	parser, _ := newGradleBuildParser(gradleBuildMatcherConfig{})
	const dep = "dependencies {\n implementation(\"org.example:lib:$pin\")\n}\n"
	for _, tc := range []struct{ name, file, text, want string }{
		{"root", "build.gradle", "def pin = '1.2' // release\n" + dep, "[1.2]"},
		{"kotlin", "build.gradle.kts", "val pin = \"1.2\"\n" + dep, "[1.2]"},
		{"buildscript", "build.gradle", "buildscript {\n ext.pin = '1.2'\n" + dep + "}\n", "[1.2]"},
		{"project extra", "build.gradle", "project.ext {\n pin = '1.2'\n}\n" + dep, "[1.2]"},
		{"multiline expression", "build.gradle", "def pin = '1.2'\n .plus(suffix)\n" + dep, ""},
		{"indirect extra", "build.gradle", "ext.pin = '1.2'\nproject.ext.set('pin','3')\n" + dep, ""},
		{"late", "build.gradle", dep + "def pin = '1.2'", ""},
		{"sibling", "build.gradle", "dependencies {\n def pin = '1.2'\n}\n" + dep, ""},
		{"nested", "build.gradle", "if (enabled) {\n def pin = '1.2'\n}\n" + dep, ""},
		{"completed closure", "build.gradle", "{ x -> if (x) f(x) }(arg)\n ext.pin = '1.2'\n" + dep, "[1.2]"},
		{"multiline condition", "build.gradle", "if (\n flag\n)\n ext.pin = '1.2'\n" + dep, ""},
		{"conditional", "build.gradle", "if (flag)\n ext.pin = '1.2'\n" + dep, ""},
		{"reassigned", "build.gradle", "def pin = '1.2'\npin = '2'\n" + dep, ""},
		{"comment", "build.gradle", "/* def pin = '1.2' */\n" + dep, ""},
		{"computed", "build.gradle", "def pin = '1.2' + suffix\n" + dep, ""},
		{"mutable", "build.gradle.kts", "var pin = \"1.2\"\n" + dep, ""},
		{"other build scope", "build.gradle", "buildscript {\n ext.pin = '1.2'\n}\n" + dep, ""},
		{"indirect write", "build.gradle", "ext.pin = '1.2'\nproject.setProperty('pin','2')\n" + dep, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parser.Analyze(tc.file, []byte(tc.text))
			if err != nil || len(got.Dependencies) != 1 || got.Dependencies[0].VersionConstraint != tc.want || (got.Analysis.Extraction == ExtractionPartial) != (tc.want == "") {
				t.Fatalf("%+v %v", got, err)
			}
		})
	}
}
