package analyze

import "testing"

func TestGradleLiteralVersionScope(t *testing.T) {
	parser, _ := newGradleBuildParser(gradleBuildMatcherConfig{})
	const constraint = "constraints {\n api(\"org.example:lib:$pin\")\n}\n"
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
		{"local extra", "build.gradle", "dependencies {\n ext.pin = '1.2'\n implementation \"org.example:lib:$pin\"\n}", "[1.2]"},
		{"local extra overwritten", "build.gradle", "dependencies {\n ext.pin = '1.2'\n ext.set('pin','2')\n implementation \"org.example:lib:$pin\"\n}", ""},
		{"sibling extra", "build.gradle", "dependencies {\n ext.pin = '1.2'\n}\n" + dep, ""},
		{"constraint", "build.gradle", "dependencies {\n def pin = '1.2'\n" + constraint + "}", "[1.2]"},
		{"constraint Kotlin", "build.gradle.kts", "dependencies {\n val pin = \"1.2\"\n" + constraint + "}", "[1.2]"},
		{"late constraint", "build.gradle", "dependencies {\n" + constraint + "def pin = '1.2'\n}", ""},
		{"shadowed constraint", "build.gradle", "dependencies {\n def pin = '1.2'\n pin = other\n" + constraint + "}", ""},
		{"buildscript project extra", "build.gradle", "buildscript {\n ext.pin = '1.2'\n}\n" + dep, "[1.2]"},
		{"buildscript local", "build.gradle", "buildscript {\n def pin = '1.2'\n}\n" + dep, ""},
		{"buildscript shadow", "build.gradle", "buildscript {\n ext.pin = '1.2'\n}\n" + "def pin = '4'\n" + dep, ""},
		{"conditional buildscript extra", "build.gradle", "buildscript {\n if (flag)\n ext.pin = '1.2'\n}\n" + dep, ""},
		{"buildscript indirect write", "build.gradle", "buildscript {\n ext.pin = '1.2'\n}\n" + "project.setProperty('pin','4')\n" + dep, ""},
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
