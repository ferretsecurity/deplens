package analyze

import (
	"path/filepath"
	"testing"
)

func TestScanPartialNpmVersions(t *testing.T) {
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "package.json"), `{"devDependencies":{"@types/react":"19.2"}}`)
	mustWriteFile(t, filepath.Join(root, ".github/workflows/ci.yml"), `jobs:
  test-matrix:
    runs-on: ubuntu-latest
    steps:
      - run: npm install -g web-ext@10
`)
	mustWriteFile(t, filepath.Join(root, "Dockerfile"), "FROM node:22\nRUN npm install prisma@6.19\n")

	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		path, name, constraint, want string
	}{
		{"package.json", "@types/react", "19.2", "vers:npm/>=19.2.0|<19.3.0"},
		{".github/workflows/ci.yml", "web-ext", "10", "vers:npm/>=10.0.0|<11.0.0"},
		{"Dockerfile", "prisma", "6.19", "vers:npm/>=6.19.0|<6.20.0"},
	} {
		source := sourceForPath(t, result, tc.path)
		dep := dependencyByName(t, source.Dependencies, tc.name)
		if dep.VersionConstraint != tc.constraint || dep.VERS != tc.want {
			t.Errorf("%s: got %q and %q, want %q and %q", tc.path, dep.VersionConstraint, dep.VERS, tc.constraint, tc.want)
		}
	}
}
