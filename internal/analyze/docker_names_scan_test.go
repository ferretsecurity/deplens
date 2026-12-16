package analyze

import "testing"

func TestScanDockerfileVariants(t *testing.T) {
	result, err := Scan("../../testdata/docker-names", nil, mustLoadDefaultRules(t))
	if err != nil || len(result.Sources) != 2 {
		t.Fatal(result, err)
	}
	builder := sourceForPath(t, result, "DockerfileBuilder")
	if builder.Detector != "docker-dockerfile" || dependencyByName(t, builder.Dependencies, "alpine").Version != "3.20" || dependencyByName(t, builder.Dependencies, "curl").PackageType != "apk" {
		t.Fatal(builder)
	}
	ci := sourceForPath(t, result, "ci.Containerfile")
	if ci.Detector != "docker-dockerfile" || dependencyByName(t, ci.Dependencies, "busybox").Version != "1.37" {
		t.Fatal(ci)
	}
}
