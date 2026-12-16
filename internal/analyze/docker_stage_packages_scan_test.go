package analyze

import "testing"

func TestScanDockerStagePackagePins(t *testing.T) {
	result, err := Scan("../../testdata/docker-stage-packages", nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "Dockerfile")
	d := dependencyByName(t, s.Dependencies, "codec")
	if d.PackageType != "deb" || d.Raw != "codec=${CODEC_VERSION}" || d.Version != "" || d.VersionConstraint != "" || d.Scope != ScopeBuild || d.SourceGroup != "RUN" {
		t.Fatal(d)
	}
	for _, dep := range s.Dependencies {
		if dep.PackageType == "deb" && dep.Name != "codec" {
			t.Fatal(dep)
		}
	}
}
