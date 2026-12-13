package analyze

import (
	"path/filepath"
	"testing"
)

func TestScanPoetryConstraintAndDirectOriginControls(t *testing.T) {
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "pyproject.toml"), `[tool.poetry.dependencies]
pin = "==2.11.0"
any = "*"
wildcard = "2.11.*"
caret = "^2.11.0"
tilde = "~2.11.0"
compatible = "~=2.11.0"
range = ">=2.11.0"
compound = ">= 2.11.0, < 3.0"
space-compound = ">=2.11.0 <3.0"
alternatives = "2.11.0 || 2.12.0"
array = [{ version = "2.11.0", markers = "sys_platform == 'linux'" }, { version = "2.12.0" }]
marked = { version = "==2.11.0", markers = "sys_platform == 'linux'" }
invalid-equality = "===2.11.0"
invalid-text = "not a version"
invalid-numeric = "2.11.0junk"
invalid-empty-branch = ">=2.11.0 ||"
invalid-inline = { version = "===2.11.0" }
"invalid name" = "2.11.0"
Python = "2.11.0"
git = { git = "https://example.test/lib.git", tag = "2.11.0" }
file = { file = "../lib-2.11.0.whl", version = "2.11.0" }
conflicting-path = { file = "../lib-2.11.0.whl", path = "../lib", version = "2.11.0" }
`)
	source := scanPythonSource(t, root, "python-pyproject")
	want := map[string]struct{ constraint, normalized string }{
		"pin":            {"==2.11.0", "vers:pypi/2.11.0"},
		"any":            {"*", "vers:pypi/*"},
		"wildcard":       {"2.11.*", ""},
		"caret":          {"^2.11.0", ""},
		"tilde":          {"~2.11.0", ""},
		"compatible":     {"~=2.11.0", ""},
		"range":          {">=2.11.0", "vers:pypi/>=2.11.0"},
		"compound":       {">= 2.11.0, < 3.0", "vers:pypi/>=2.11.0|<3.0"},
		"space-compound": {">=2.11.0 <3.0", "vers:pypi/>=2.11.0|<3.0"},
		"alternatives":   {"2.11.0 || 2.12.0", ""},
		"marked":         {"==2.11.0", "vers:pypi/2.11.0"},
		"git":            {"", ""},
		"file":           {"", ""},
	}
	if got := len(source.Dependencies); got != len(want)+9 {
		t.Fatalf("got %d declarations, want %d", got, len(want)+9)
	}
	for _, dep := range source.Dependencies {
		expected, structured := want[dep.Name]
		if !structured && dep.Name != "" {
			t.Errorf("unexpected structured declaration: %+v", dep)
		}
		if dep.VersionConstraint != expected.constraint || dep.VERS != expected.normalized || dep.Version != "" {
			t.Errorf("incorrect versions for %q: %+v", dep.Raw, dep)
		}
		switch dep.Name {
		case "git":
			if dep.OriginKind != OriginGit || dep.Attributes["source_ref"] != "2.11.0" {
				t.Errorf("incorrect Git tag: %+v", dep)
			}
		case "file":
			if dep.OriginKind != OriginPath || dep.Attributes["source_path"] != "../lib-2.11.0.whl" {
				t.Errorf("incorrect local wheel: %+v", dep)
			}
		case "marked":
			if dep.Attributes["marker"] != "sys_platform == 'linux'" {
				t.Errorf("incorrect marker: %+v", dep)
			}
		}
	}
}
