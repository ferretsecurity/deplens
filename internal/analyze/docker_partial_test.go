package analyze

import "testing"

func TestDockerLiteralImageDynamicTag(t *testing.T) {
	const input = "FROM --platform=linux/amd64 host:5000/org/api:${TAG}-slim AS app\nCOPY --from=app /a /b"
	got, err := (dockerfileParser{}).Analyze("Dockerfile", []byte(input))
	if err != nil || len(got.Dependencies) != 1 || got.Analysis.Extraction != ExtractionPartial {
		t.Fatal(got, err)
	}
	d := got.Dependencies[0]
	if d.Name != "host:5000/org/api" || d.Version != "" || d.Raw != "host:5000/org/api:${TAG}-slim" || d.Scope != ScopeRuntime || d.Attributes["stage"] != "app" || d.Attributes["platform"] != "linux/amd64" {
		t.Fatal(d)
	}
	for _, image := range []string{"$IMAGE:$TAG", "host:$PORT/app", "org/$NAME:1", "repo:${TAG:-latest}", "scratch:$TAG", "repo:$TAG@sha256:abc", "repo:bad$"} {
		got, err := (dockerfileParser{}).Analyze("Dockerfile", []byte("FROM "+image))
		if err != nil || len(got.Dependencies) != 0 {
			t.Fatal(image, got, err)
		}
	}
}

func TestDockerTemplateEnvironment(t *testing.T) {
	for _, env := range []string{"ENV {{{.}}}", "ENV PATH=\\\n{% if enabled %}\n/opt:\\\n{% endif %}\n/bin"} {
		body := "FROM alpine:3.20\n" + env + "\nRUN apt-get install curl {{#deps}}{{{.}}} {{/deps}}\nRUN apt-get install {{ pkg }} fake\nCOPY --from={{ image }} /a /b\n"
		got, err := (dockerfileParser{}).Analyze("Dockerfile", []byte(body))
		if err != nil || got.Analysis.Extraction != ExtractionPartial || len(got.Dependencies) != 2 {
			t.Fatal(got, err)
		}
		dependencyByName(t, got.Dependencies, "curl")
		dependencyByName(t, got.Dependencies, "alpine")
	}
}

func TestDockerRecoveredFragmentSkipsPossibleStageNames(t *testing.T) {
	const input = "FROM runtime AS dev\nENV PATH=\\\n{% if enabled %}\n/opt:\\\n{% endif %}\n/bin\nCOPY --from=builder /a /b\nRUN apt-get install curl"
	got, err := (dockerfileParser{}).Analyze("Dockerfile", []byte(input))
	if err != nil || len(got.Dependencies) != 1 || got.Dependencies[0].Name != "curl" {
		t.Fatal(got, err)
	}
}

func TestScanDockerPartial(t *testing.T) {
	result, err := Scan("../../testdata/docker-partial", nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "Dockerfile")
	if s.Analysis.Extraction != ExtractionPartial || len(s.Dependencies) != 2 {
		t.Fatal(s)
	}
	image := dependencyByName(t, s.Dependencies, "registry.example.org/team/build")
	if image.Scope != ScopeBuild || image.Version != "" || image.SourceGroup != "FROM" {
		t.Fatal(image)
	}
	pkg := dependencyByName(t, s.Dependencies, "curl")
	if pkg.PackageType != "deb" || pkg.SourceGroup != "RUN" {
		t.Fatal(pkg)
	}
}

func TestDockerCopyTemplateTag(t *testing.T) {
	got, err := (dockerfileParser{}).Analyze("Dockerfile", []byte("FROM scratch\nCOPY --from=ghcr.io/example/tool:{{ tool.tag }} /bin/tool /bin/"))
	if err != nil || got.Analysis.Extraction != ExtractionPartial || len(got.Dependencies) != 1 {
		t.Fatal(got, err)
	}
	d := got.Dependencies[0]
	if d.Name != "ghcr.io/example/tool" || d.Version != "" || d.Raw != "ghcr.io/example/tool:{{ tool.tag }}" || d.SourceGroup != "COPY --from" || d.Scope != ScopeBuild {
		t.Fatal(d)
	}
}
