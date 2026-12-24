package analyze

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestDockerfileBasenames(t *testing.T) {
	rules := mustLoadDefaultRules(t)
	for _, tc := range []struct {
		name string
		want bool
	}{
		{"dockerfile", true},
		{"DOCKERFILE.prod", true},
		{"api.build.dOcKeRfIlE", true},
		{"Containerfile", true},
		{"containerFILE.dev", true},
		{"api.Containerfile", true},
		{"ci.containerfile", true},
		{"DockerfileBackendTests", true},
		{"Dockerfile2.alpine", true},
		{"Containerfile1", true},
		{"DockerfileBackend.dockerignore", false},
		{"Dockerfile-dev", true},
		{"Dockerfile_build", true},
		{"Containerfile_test", true},
		{"Dockerfiles", false},
		{"Dockerfile_build.dockerignore", false},
		{"Dockerfile.prod.dockerignore", false},
		{"Containerfile.DOCKERIGNORE", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), tc.name)
			mustWriteFile(t, path, "FROM alpine:3.20\n")
			source, found, err := rules.AnalyzeDependencySource(path, tc.name)
			if err != nil || found != tc.want {
				t.Fatalf("found = %v, want %v, err = %v", found, tc.want, err)
			}
			if found && (source.Detector != "docker-dockerfile" || len(source.Dependencies) != 1 || source.Dependencies[0].Raw != "alpine:3.20") {
				t.Fatalf("unexpected Dockerfile source: %+v", source)
			}
		})
	}
}

func TestDockerfileParserExtractsStagesArgsAndExternalCopyImages(t *testing.T) {
	parser, _ := newDockerfileParser(dockerfileMatcherConfig{})
	result, err := parser.Analyze("Dockerfile", []byte(`
ARG GO_IMAGE=golang:1.24-alpine
FROM ${GO_IMAGE} AS builder
RUN go build -o /out/app
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=builder /out/app /app
COPY --from=ghcr.io/acme/assets:2.0 /assets /assets
`))
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	if len(result.Dependencies) != 3 {
		t.Fatalf("unexpected dependencies: %+v", result.Dependencies)
	}
	for _, dependency := range result.Dependencies {
		switch dependency.Name {
		case "golang":
			if dependency.Scope != ScopeBuild || dependency.Attributes["stage"] != "builder" {
				t.Fatalf("unexpected builder image: %+v", dependency)
			}
		case "gcr.io/distroless/static-debian12":
			if dependency.Scope != ScopeRuntime {
				t.Fatalf("unexpected final image: %+v", dependency)
			}
		case "ghcr.io/acme/assets":
			if dependency.SourceGroup != "COPY --from" || dependency.Scope != ScopeBuild {
				t.Fatalf("unexpected copy image: %+v", dependency)
			}
		}
	}
}

func TestDockerfileParserPreservesDigestAndPlatform(t *testing.T) {
	parser, _ := newDockerfileParser(dockerfileMatcherConfig{})
	result, err := parser.Analyze("Dockerfile", []byte(`FROM --platform=linux/amd64 ghcr.io/acme/app@sha256:abc123`))
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	dependency := result.Dependencies[0]
	if dependency.Attributes["digest"] != "sha256:abc123" || dependency.Attributes["platform"] != "linux/amd64" {
		t.Fatalf("unexpected image attributes: %+v", dependency)
	}
}

func TestDockerfileParserDoesNotTreatPriorStageAsImage(t *testing.T) {
	parser, _ := newDockerfileParser(dockerfileMatcherConfig{})
	result, err := parser.Analyze("Dockerfile", []byte(`
FROM golang:1.24 AS builder
FROM builder AS packaged
COPY --from=builder /out/app /app
`))
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	if len(result.Dependencies) != 1 || result.Dependencies[0].Name != "golang" || result.Dependencies[0].Scope != ScopeRuntime {
		t.Fatalf("unexpected dependencies: %+v", result.Dependencies)
	}
}

func TestDockerfileParserReportsUnresolvedImages(t *testing.T) {
	parser, _ := newDockerfileParser(dockerfileMatcherConfig{})
	result, err := parser.Analyze("Dockerfile", []byte(`
FROM alpine:3.20 AS helper
FROM ${FINAL_IMAGE}
`))
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	if result.Analysis.Extraction != ExtractionPartial || len(result.Dependencies) != 1 || result.Dependencies[0].Scope != ScopeBuild {
		t.Fatalf("unexpected result: %+v", result)
	}
}

func TestDockerfileParserRejectsUnterminatedContinuation(t *testing.T) {
	parser, _ := newDockerfileParser(dockerfileMatcherConfig{})
	_, err := parser.Analyze("Dockerfile", []byte("FROM alpine:3.20 \\\n"))
	if err == nil || !strings.Contains(err.Error(), "unterminated") {
		t.Fatalf("expected continuation error, got %v", err)
	}
}

func TestDockerComposeParserExtractsImagesAndReportsInterpolation(t *testing.T) {
	parser, _ := newDockerComposeParser(dockerComposeMatcherConfig{})
	result, err := parser.Analyze("compose.yaml", []byte(`
services:
  api:
    image: ghcr.io/acme/api:2.4.0
  database:
    image: postgres:16.3
  worker:
    image: ${WORKER_IMAGE:-worker:latest}
`))
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	if result.Analysis.Extraction != ExtractionPartial || len(result.Dependencies) != 3 || len(result.Diagnostics) != 1 {
		t.Fatalf("unexpected result: %+v", result)
	}
	d := dependencyByName(t, result.Dependencies, "worker")
	if d.Version != "" || d.VersionConstraint != "latest" || d.Relationship != RelationshipInconclusive || d.Attributes["variable"] != "WORKER_IMAGE" || d.Attributes["default_operator"] != ":-" {
		t.Fatal(d)
	}
}

func TestDockerfileInstructionCheckDirectives(t *testing.T) {
	got, err := (dockerfileParser{}).Analyze("Dockerfile", []byte(`FROM alpine:3.20 AS build
# check=skip=all
RUN echo ok
# check=skip=all
FROM busybox:1.36
# check=skip=all
COPY --from=build /etc/os-release /etc/os-release
`))
	if err != nil || len(got.Dependencies) != 2 {
		t.Fatalf("%+v %v", got, err)
	}
	if dependencyByName(t, got.Dependencies, "busybox").Version != "1.36" {
		t.Fatal(got.Dependencies)
	}
}

func TestScanDockerfileNamedGoTest(t *testing.T) {
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "dockerfile_parser_test.go"), "package dockerfile\nconst example = `\nFROM ignored:1\n`\n")
	mustWriteFile(t, filepath.Join(root, "Dockerfile.go"), "FROM golang:1.25\n")
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Sources) != 1 || result.Sources[0].Path != "Dockerfile.go" {
		t.Fatalf("%+v", result.Sources)
	}
}

func TestDockerfileFrontendDirectivePosition(t *testing.T) {
	got, err := (dockerfileParser{}).Analyze("Dockerfile", []byte("FROM alpine\n# syntax=wrong:1\n"))
	if err != nil || len(got.Dependencies) != 1 || got.Dependencies[0].Name != "alpine" {
		t.Fatalf("%+v %v", got, err)
	}
	got, err = (dockerfileParser{}).Analyze("Dockerfile", []byte("# syntax=$FRONTEND\nFROM alpine\n"))
	if err != nil || len(got.Dependencies) != 1 || got.Analysis.Extraction != ExtractionPartial {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestDockerfileFrontendSurvivesParseError(t *testing.T) {
	for _, body := range []string{"FROM alpine\nFROM invalid extra", "FROM scratch\nRUN echo \\", "FROM alpine\nRUN <<EOF\nmissing"} {
		got, err := (dockerfileParser{}).Analyze("Dockerfile", []byte("# syntax=docker/dockerfile:1\n"+body))
		if err != nil || got.Analysis.Extraction != ExtractionPartial || len(got.Diagnostics) != 1 || len(got.Dependencies) != 1 || got.Dependencies[0].SourceGroup != "syntax" {
			t.Errorf("%q: %+v %v", body, got, err)
		}
	}
	for _, prefix := range []string{"", "# syntax=$FRONTEND\n", "FROM alpine\n# syntax=docker/dockerfile:1\n"} {
		got, err := (dockerfileParser{}).Analyze("Dockerfile", []byte(prefix+"FROM invalid extra"))
		if err == nil || len(got.Dependencies) != 0 {
			t.Errorf("%q: %+v %v", prefix, got, err)
		}
	}
}

func TestDockerfileVariantsRequireStage(t *testing.T) {
	rules := mustLoadDefaultRules(t)
	for name, text := range map[string]string{
		"DockerfileBuilder.cs": "namespace Example;\nFROM ubuntu:24.04\n",
		"DockerfileStage.py":   "from os import path\n",
		"Dockerfile21.ftl":     "<#-- template -->\nFROM alpine\n",
		"ci.Containerfile":     "# syntax=docker/dockerfile:1\nARG BASE=alpine\n",
		"DockerfileTest":       "RUN apt-get install fake\nFROM alpine\n",
		"DockerfileCode":       "example " + `\` + "\n",
		"Containerfile2":       "# only comments\n",
	} {
		path := filepath.Join(t.TempDir(), name)
		mustWriteFile(t, path, text)
		if source, found, err := rules.AnalyzeDependencySource(path, name); err != nil || found {
			t.Errorf("%s: %+v %v", name, source, err)
		}
	}
}

func TestComposeRejectsUnresolvedDefaults(t *testing.T) {
	for _, raw := range []string{`$IMAGE`, `${IMAGE}`, `${IMAGE:-}`, `${IMAGE:-app:$VERSION}`, `${IMAGE:-app}:1`, `${IMAGE:+app}`, `${IMAGE:?app}`, `${IMAGE:-app@sha256:abcd}`, `$${IMAGE:-foo}`, `${IMAGE:-${ALT:-foo}}`, `${IMAGE:-bad name}`} {
		if _, ok := composeDefaultDependency(raw); ok {
			t.Errorf("accepted %q", raw)
		}
	}
}

func TestDockerComposeParserRecognizesFilesWithoutImagesAsEmpty(t *testing.T) {
	parser, _ := newDockerComposeParser(dockerComposeMatcherConfig{})
	result, err := parser.Analyze("compose.yaml", []byte(`
services:
  api:
    build: .
`))
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	if result.Analysis != (SourceAnalysis{Presence: PresenceAbsent, Extraction: ExtractionComplete}) {
		t.Fatalf("unexpected analysis: %+v", result.Analysis)
	}
}

func TestDockerComposeParserRejectsNonMappingServices(t *testing.T) {
	parser, _ := newDockerComposeParser(dockerComposeMatcherConfig{})
	_, err := parser.Analyze("compose.yaml", []byte("services: []\n"))
	if err == nil || !strings.Contains(err.Error(), "must be a mapping") {
		t.Fatalf("expected services error, got %v", err)
	}
}

func TestDockerComposeParserLegacyServices(t *testing.T) {
	parser, _ := newDockerComposeParser(dockerComposeMatcherConfig{})
	result, err := parser.Analyze("docker-compose.yml", []byte(`
db: {image: redis:7}
app: {build: .}
worker: {image: "${WORKER_IMAGE}"}
empty: {image: ""}
invalid: {image: [alpine]}
malformed: {image: "invalid image"}
`))
	if err != nil {
		t.Fatal(err)
	}
	if result.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionPartial}) || len(result.Dependencies) != 1 || len(result.Diagnostics) != 4 {
		t.Fatalf("unexpected result: %+v", result)
	}
	dep := result.Dependencies[0]
	if dep.Raw != "redis:7" || dep.SourceGroup != "db.image" {
		t.Fatalf("unexpected dependency: %+v", dep)
	}
	for _, diagnostic := range result.Diagnostics {
		if strings.Contains(diagnostic.Message, "services.") {
			t.Fatalf("legacy diagnostic uses modern path: %+v", diagnostic)
		}
	}
}

func TestDockerComposeParserDoesNotTreatMetadataAsLegacyServices(t *testing.T) {
	parser, _ := newDockerComposeParser(dockerComposeMatcherConfig{})
	for _, content := range []string{
		"name: {image: fake:1}\nnetworks: {image: fake:1}\nvolumes: {image: fake:1}\nsecrets: {image: fake:1}\nconfigs: {image: fake:1}\ninclude: {image: fake:1}\nx-defaults: {image: fake:1}\n",
		"name: app\nnetworks: {default: {}}\nvolumes: {db: {}}\n",
		"db: {build: .}\nother: {labels: {image: fake:1}}\nscalar: redis:7\n",
		"version: '2'\ndb: {image: redis:7}\n",
		"version: null\ndb: {image: redis:7}\n",
		"services: {}\ndb: {image: redis:7}\n",
	} {
		t.Run(content, func(t *testing.T) {
			result, err := parser.Analyze("docker-compose.yml", []byte(content))
			if err != nil {
				t.Fatal(err)
			}
			if result.Analysis != (SourceAnalysis{Presence: PresenceAbsent, Extraction: ExtractionComplete}) || len(result.Dependencies) != 0 || len(result.Diagnostics) != 0 {
				t.Fatalf("unexpected result: %+v", result)
			}
		})
	}
}

func TestDockerfileHeredocsKeepFinalImage(t *testing.T) {
	analyzer, _ := newDockerfileParser(dockerfileMatcherConfig{})
	result, err := analyzer.Analyze("Dockerfile", []byte(`from python:3.12-slim AS VoiceServer
RUN python - <<'PY'
from pocket_tts import TTSModel
from engines import POCKET_VOICES
PY
COPY <<TEXT /example
COPY --from=other /file /file
TEXT
`))
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Dependencies) != 1 {
		t.Fatalf("expected only the Python base image, got %+v", result.Dependencies)
	}
	image := result.Dependencies[0]
	if image.Raw != "python:3.12-slim" || image.Scope != ScopeRuntime || image.Attributes["stage"] != "VoiceServer" {
		t.Fatalf("unexpected final image: %+v", image)
	}
}

func TestDockerfileWithOnlyCommentsHasNoDependencies(t *testing.T) {
	analyzer, _ := newDockerfileParser(dockerfileMatcherConfig{})
	result, err := analyzer.Analyze("Dockerfile", []byte("# syntax=docker/dockerfile:1\n\n# empty\n"))
	if err != nil {
		t.Fatal(err)
	}
	if result.Analysis != (SourceAnalysis{Presence: PresenceAbsent, Extraction: ExtractionComplete}) {
		t.Fatalf("unexpected analysis: %+v", result.Analysis)
	}
}

func TestDockerfileFrontendFlagsPreserveBaseImage(t *testing.T) {
	analyzer, _ := newDockerfileParser(dockerfileMatcherConfig{})
	result, err := analyzer.Analyze("Dockerfile", []byte("# syntax=docker/dockerfile:1-labs\nFROM --reset=all --platform=linux/amd64 alpine:3.20\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Dependencies) != 2 {
		t.Fatalf("unexpected dependencies: %+v", result.Dependencies)
	}
	frontend := dependencyByName(t, result.Dependencies, "docker/dockerfile")
	if frontend.Version != "1-labs" || frontend.Scope != ScopeBuild || frontend.SourceGroup != "syntax" {
		t.Fatalf("%+v", frontend)
	}
	image := dependencyByName(t, result.Dependencies, "alpine")
	if image.Raw != "alpine:3.20" || image.Scope != ScopeRuntime || image.Attributes["platform"] != "linux/amd64" {
		t.Fatalf("unexpected final image: %+v", image)
	}
}

func TestComposeVariantSelection(t *testing.T) {
	rules := mustLoadDefaultRules(t)
	for _, tc := range []struct {
		name, content string
		want          bool
	}{
		{"docker-compose.dev.yml", "services: {db: {image: redis:7}}", true},
		{"docker-compose3.yaml", "services: {db: {image: redis:7}}", true},
		{"compose-v3.yaml", "services: {db: {image: redis:7}}", true},
		{"compose_override.yml", "services: {db: {image: redis:7}}", true},
		{"composer.yml", "services: {db: {image: redis:7}}", false},
		{"compose.notes.yaml", "notes: hello", false},
		{"compose.notes.yml", "services: [foo]", false},
		{"compose.bad.yml", "bad: [", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), tc.name)
			mustWriteFile(t, path, tc.content)
			source, found, err := rules.AnalyzeDependencySource(path, tc.name)
			if err != nil || found != tc.want {
				t.Fatalf("found=%v err=%v", found, err)
			}
			if found && (source.Detector != "docker-compose" || len(source.Dependencies) != 1 || source.Dependencies[0].Version != "7") {
				t.Fatalf("%+v", source)
			}
		})
	}
}

func TestScanComposeDirectory(t *testing.T) {
	root := t.TempDir()
	const services = "services: {db: {image: redis:7}}\n"
	for path, body := range map[string]string{
		"templates/compose/db.yaml": "x-extra: true\n" + services,
		"compose/sidecar.yml":       services,
		"compose/compose.yml":       services,
		"compose/nested/db.yml":     services,
		"other/db.yaml":             services,
		"compose/bad.yml":           "services: [",
		"compose/empty.yml":         "services: {db: {port: 80}}",
		"compose/config.yaml":       "unrelated: true\n" + services,
		"compose/list.yml":          "services: [redis]",
		"compose/readme.txt":        services,
	} {
		mustWriteFile(t, filepath.Join(root, path), body)
	}
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]DetectorID{"templates/compose/db.yaml": "docker-compose-directory", "compose/sidecar.yml": "docker-compose-directory", "compose/compose.yml": "docker-compose"}
	for _, source := range result.Sources {
		if source.Detector != want[source.Path] || len(source.Dependencies) != 1 {
			t.Fatalf("%+v", source)
		}
		d := source.Dependencies[0]
		if d.Name != "redis" || d.Version != "7" || d.SourceGroup != "services.db.image" {
			t.Fatal(d)
		}
		delete(want, source.Path)
	}
	if len(want) != 0 {
		t.Fatal(want)
	}
}

func TestComposeTopLevelServiceContext(t *testing.T) {
	for _, body := range []string{
		"x-template: {image: wrong}",
		"volumes: {image: wrong}",
		"metadata: {title: unrelated}\napp: {image: wrong}",
		"app: {image: wrong}\nversion: '3'",
		"invalid name: {image: wrong}",
		"app: {image: [wrong]}",
		"redis: {image: redis, key: !!example 'text'}",
		"cover: {image: logo.png, description: brochure}",
		"app: {build: .}",
		"services: {}\napp: {image: wrong}",
	} {
		got, err := (dockerComposeParser{}).Analyze("compose.dev.yaml", []byte(body))
		if err != nil || len(got.Dependencies) != 0 {
			t.Fatal(body, got, err)
		}
	}
	got, err := (dockerComposeParser{requireServiceImage: true}).Analyze("compose/custom.yaml", []byte("app: {image: wrong}"))
	if err != nil || len(got.Dependencies) != 0 {
		t.Fatal(got, err)
	}
}

func TestDockerfileARGScopeForFROM(t *testing.T) {
	for _, tc := range []struct {
		name, content, version string
		count                  int
		extraction             ExtractionState
	}{
		{"global survives stage override", "ARG VERSION=3.20\nFROM alpine:${VERSION} AS build\nARG VERSION=3.21\nFROM alpine:${VERSION}\n", "3.20", 1, ExtractionComplete},
		{"stage argument is unavailable to FROM", "FROM scratch AS build\nARG VERSION=3.21\nFROM alpine:${VERSION}\n", "", 1, ExtractionPartial},
		{"literal stages", "FROM alpine:3.20 AS build\nARG VERSION=3.21\nFROM alpine:3.22\n", "3.22", 2, ExtractionComplete},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result, err := (dockerfileParser{}).Analyze("Dockerfile", []byte(tc.content))
			if err != nil || len(result.Dependencies) != tc.count || result.Analysis.Extraction != tc.extraction {
				t.Fatalf("result = %+v, %v", result, err)
			}
			if tc.version == "" && (result.Dependencies[0].Name != "alpine" || result.Dependencies[0].Version != "") {
				t.Fatal(result.Dependencies)
			}
			if tc.version != "" {
				found := false
				for _, dep := range result.Dependencies {
					if dep.Scope == ScopeRuntime && dep.Version == tc.version {
						found = true
					}
				}
				if !found {
					t.Fatalf("runtime version %q missing: %+v", tc.version, result)
				}
			}
		})
	}
}

func TestDockerfileInheritedRuntimeScope(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    map[string]DependencyScope
	}{
		{"transitive ancestry", "FROM alpine:3.20 AS base\nFROM base AS middle\nFROM busybox:1 AS unrelated\nFROM middle AS final\n", map[string]DependencyScope{"alpine": ScopeRuntime, "busybox": ScopeBuild}},
		{"case insensitive stage", "FROM alpine:3.20 AS Base\nFROM BASE AS final\n", map[string]DependencyScope{"alpine": ScopeRuntime}},
		{"scratch ancestry", "FROM alpine:3.20 AS build\nFROM scratch AS empty\nFROM empty AS final\nCOPY --from=build /out /out\n", map[string]DependencyScope{"alpine": ScopeBuild}},
		{"independent final image", "FROM alpine:3.20 AS base\nFROM base AS builder\nFROM busybox:1\n", map[string]DependencyScope{"alpine": ScopeBuild, "busybox": ScopeRuntime}},
		{"unresolved ancestry", "FROM alpine:3.20 AS build\nFROM ${UNKNOWN} AS unknown\nFROM unknown AS final\n", map[string]DependencyScope{"alpine": ScopeBuild}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			result, err := (dockerfileParser{}).Analyze("Dockerfile", []byte(tc.content))
			if err != nil {
				t.Fatal(err)
			}
			if len(result.Dependencies) != len(tc.want) {
				t.Fatalf("dependencies = %+v", result.Dependencies)
			}
			for _, dep := range result.Dependencies {
				if scope, ok := tc.want[dep.Name]; !ok || dep.Scope != scope {
					t.Fatalf("dependency = %+v, want scopes %v", dep, tc.want)
				}
			}
		})
	}
}

func TestDockerfileGlobalDefaults(t *testing.T) {
	parser, _ := newDockerfileParser(dockerfileMatcherConfig{})
	result, err := parser.Analyze("Dockerfile", []byte(`
ARG REGISTRY='registry.example:5000'
ARG VERSION=3.1
ARG BASE="$REGISTRY/tools/base:${VERSION}"
ARG VERSION=4
ARG NEXT=${BASE}
FROM $NEXT AS builder
ARG NEXT=wrong:9
FROM $NEXT
`))
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Dependencies) != 1 || result.Dependencies[0].Scope != ScopeRuntime {
		t.Fatal(result)
	}
	for _, d := range result.Dependencies {
		if d.Name != "registry.example:5000/tools/base" || d.Version != "3.1" || d.Raw != "registry.example:5000/tools/base:3.1" || d.SourceGroup != "FROM" {
			t.Fatal(d)
		}
	}
}

func TestDockerfileGlobalDefaultBoundaries(t *testing.T) {
	parser, _ := newDockerfileParser(dockerfileMatcherConfig{})
	for name, body := range map[string]string{
		"later definition":     "ARG BASE=$NEXT\nARG NEXT=alpine",
		"self reference":       "ARG BASE=$BASE",
		"unavailable":          "ARG NEXT\nARG BASE=\"$NEXT/image\"",
		"overwritten":          "ARG BASE=alpine\nARG BASE=$MISSING",
		"literal dollar":       "ARG NEXT=alpine\nARG BASE='$NEXT'",
		"escaped":              "ARG NEXT=alpine\nARG BASE=\\$NEXT",
		"stage local":          "FROM scratch\nARG BASE=alpine",
		"unsupported fallback": "ARG BASE=${MISSING:-alpine}",
		"excessive":            "ARG BASE=xx\n" + strings.Repeat("ARG BASE=$BASE$BASE\n", 48),
	} {
		t.Run(name, func(t *testing.T) {
			result, err := parser.Analyze("Dockerfile", []byte(body+"\nFROM $BASE\n"))
			if err != nil || len(result.Dependencies) != 0 || result.Analysis.Extraction == ExtractionComplete {
				t.Fatalf("%v %+v", err, result)
			}
		})
	}
}

func TestDockerfileGlobalDefaultStages(t *testing.T) {
	parser, _ := newDockerfileParser(dockerfileMatcherConfig{})
	result, err := parser.Analyze("Dockerfile", []byte("ARG NAME=build\nARG STAGE=\"$NAME-er\"\nARG EMPTY='scratch'\nFROM $EMPTY AS build-er\nFROM $STAGE\n"))
	if err != nil || len(result.Dependencies) != 0 {
		t.Fatalf("%v %+v", err, result)
	}
}

func TestDockerfileQuotedFromAndEmptyRepository(t *testing.T) {
	parser, _ := newDockerfileParser(dockerfileMatcherConfig{})
	result, err := parser.Analyze("Dockerfile", []byte("ARG BASE=\"example/tool:3\"\nARG EMPTY=\"\"\nFROM \"$BASE\" AS build\nFROM docker.io/library/${EMPTY} AS empty\nCOPY --from=empty /bin /bin\n"))
	if err != nil || len(result.Dependencies) != 1 || result.Dependencies[0].Raw != "example/tool:3" || result.Analysis.Extraction != ExtractionPartial {
		t.Fatalf("%v %+v", err, result)
	}
}

func TestDockerfileQuotedTag(t *testing.T) {
	parser, _ := newDockerfileParser(dockerfileMatcherConfig{})
	result, err := parser.Analyze("Dockerfile", []byte("ARG version=24.04\nFROM ubuntu:\"${version}\"\n"))
	if err != nil || len(result.Dependencies) != 1 || result.Dependencies[0].Raw != "ubuntu:24.04" {
		t.Fatalf("%v %+v", err, result)
	}
}
