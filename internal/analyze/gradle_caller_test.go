package analyze

import (
	"os"
	"path/filepath"
	"testing"
)

func TestGradleCallerVersions(t *testing.T) {
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "common.gradle"), `configurations {
 samples
}
dependencies {
 api("example:client:$v") {
   force = true
 }
 samples "example:client:$v"
 if (major == '1.1' || major.startsWith('2')) {
  samples "example:extra:$v"
 }
 if (project.ext.major.startsWith('1')) {
  implementation "example:legacy:$v"
 }
}`)
	for _, version := range []string{"1.0", "2.1"} {
		mustWriteFile(t, filepath.Join(root, version, "build.gradle"), "project.ext {\n v = '"+version+"'\n major = '"+version+"'\n}\napply from: '../common.gradle'\n")
	}
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	for version, name := range map[string]string{"1.0": "example:legacy", "2.1": "example:extra"} {
		s := sourceForPath(t, result, version+"/build.gradle")
		if len(s.Dependencies) != 2 || s.Analysis.Presence != PresencePresent {
			t.Fatal(s)
		}
		for _, n := range []string{name, "example:client"} {
			d := dependencyByName(t, s.Dependencies, n)
			if d.VersionConstraint != "["+version+"]" || d.VERS == "" || d.SourceGroup != "v" || d.Raw != "v = '"+version+"'" || d.PackageType != "maven" || d.Relationship != RelationshipInconclusive {
				t.Fatal(d)
			}
		}
	}
	for _, d := range sourceForPath(t, result, "common.gradle").Dependencies {
		if d.VersionConstraint != "" {
			t.Fatal(d)
		}
	}
}

func TestGradleCallerExclusions(t *testing.T) {
	const version = "ext.v = '1.2'\n"
	const apply = "apply from: 'shared.gradle'\n"
	const dep = "dependencies {\n api \"example:client:$v\"\n}\n"
	for name, pair := range map[string][2]string{
		"late":               {apply + version, dep},
		"local":              {"def v = '1.2'\n" + apply, dep},
		"conditional import": {version + "if (flag)\n" + apply, dep},
		"duplicate":          {version + version + apply, dep},
		"indirect":           {version + "ext.set('v','2')\n" + apply, dep},
		"mutated":            {version + apply, "v = other\n" + dep},
		"shadow":             {version + apply, "def v = other\n" + dep},
		"unknown condition":  {version + apply, "if (flag)\n" + dep},
		"false condition":    {version + apply, "dependencies {\n if (v == '2') {\n api \"example:client:$v\"\n }\n}"},
		"other script":       {version + apply + "apply from: 'other.gradle'\n", dep},
		"comment":            {version + apply, "/*" + dep + "*/"},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			mustWriteFile(t, filepath.Join(root, "build.gradle"), pair[0])
			mustWriteFile(t, filepath.Join(root, "shared.gradle"), pair[1])
			result, err := Scan(root, nil, mustLoadDefaultRules(t))
			if err != nil {
				t.Fatal(err)
			}
			if s := sourceForPath(t, result, "build.gradle"); len(s.Dependencies) != 0 {
				t.Fatal(s)
			}
		})
	}
	t.Run("symlink", func(t *testing.T) {
		root := t.TempDir()
		outside := filepath.Join(t.TempDir(), "other.gradle")
		mustWriteFile(t, outside, dep)
		mustWriteFile(t, filepath.Join(root, "build.gradle"), version+apply)
		if err := os.Symlink(outside, filepath.Join(root, "shared.gradle")); err != nil {
			t.Skip(err)
		}
		result, err := Scan(root, nil, mustLoadDefaultRules(t))
		if err != nil {
			t.Fatal(err)
		}
		if s := sourceForPath(t, result, "build.gradle"); len(s.Dependencies) != 0 {
			t.Fatal(s)
		}
	})
}
