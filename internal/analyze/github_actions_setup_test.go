package analyze

import "testing"

func TestGitHubCompositeSetupTools(t *testing.T) {
	got, err := (githubActionsActionParser{}).Analyze("action.yml", []byte(`runs:
  using: composite
  steps:
    - uses: actions/setup-python@v5
      with: {python-version: 3.10}
    - uses: other/setup-python@v5
      with: {python-version: "3.11"}
    - uses: actions/setup-node@v4
      with: {node-version: "${{ matrix.node }}"}
    - uses: actions/setup-go@v5
      with: {go-version-file: go.mod}
`))
	if err != nil || len(got.Dependencies) != 5 {
		t.Fatalf("%+v %v", got, err)
	}
	dep := dependencyByName(t, got.Dependencies, "python")
	if dep.VersionConstraint != "3.10" || dep.Version != "" || dep.SourceGroup != "runs.steps[0].with.python-version" || dep.Scope != ScopeBuild {
		t.Fatalf("%+v", dep)
	}
}

func TestGitHubAdditionalSetupTools(t *testing.T) {
	got, err := (githubActionsActionParser{}).Analyze("action.yml", []byte(`runs:
  using: composite
  steps:
    - uses: golangci/golangci-lint-action@v8
      with: {version: v2.12.2}
    - uses: docker/setup-buildx-action@v3
      with: {version: v0.23.0}
    - uses: goreleaser/goreleaser-action@v6
      with: {version: v2}
    - uses: azure/setup-helm@v4
      with: {version: v3.19.2}
    - uses: gradle/actions/setup-gradle@v4
      with: {gradle-version: 9.4.1}
    - uses: subosito/flutter-action@v2
      with: {flutter-version: 3.32.4}
    - uses: other/setup-helm@v4
      with: {version: 1.0.0}
    - uses: gradle/actions/setup-gradle@v4
      with: {version: 1.0.0}
`))
	if err != nil || len(got.Dependencies) != 14 {
		t.Fatalf("%+v %v", got, err)
	}
	for name, version := range map[string]string{
		"golangci-lint": "v2.12.2", "buildx": "v0.23.0", "goreleaser": "v2",
		"helm": "v3.19.2", "gradle": "9.4.1", "flutter": "3.32.4",
	} {
		d := dependencyByName(t, got.Dependencies, name)
		if d.VersionConstraint != version || d.Raw != name+"@"+version || d.Version != "" || d.Scope != ScopeBuild || d.PackageType != "generic" {
			t.Errorf("%+v", d)
		}
	}
}

func TestGitHubSetupAliasesPreserveConsumerAndScalar(t *testing.T) {
	got, err := (githubActionsWorkflowParser{}).Analyze("ci.yml", []byte(`
version: &version 3.10
inputs: &inputs {python-version: *version}
install: &install
  uses: actions/setup-python@v5
  with: *inputs
commands: &commands
  - uses: other/setup-python@v5
    with: *inputs
  - *install
jobs:
  test:
    steps: *commands
`))
	if err != nil || len(got.Dependencies) != 3 {
		t.Fatalf("%+v, %v", got, err)
	}
	dep := dependencyByName(t, got.Dependencies, "python")
	if dep.VersionConstraint != "3.10" || dep.SourceGroup != "jobs.test.steps[1].with.python-version" {
		t.Errorf("%+v", dep)
	}
}

func TestGitHubSetupRanges(t *testing.T) {
	got, err := (githubActionsWorkflowParser{}).Analyze("ci.yml", []byte(`
jobs:
  test:
    steps:
      - uses: actions/setup-go@v5
        with: {go-version: '^1.27'}
      - uses: goreleaser/goreleaser-action@v6
        with: {version: '~> v2'}
      - uses: actions/setup-node@v4
        with: {node-version: '>=22.18.0 <23 || ^24'}
      - uses: actions/setup-node@v4
        with: {node-version: '>=22 ||'}
      - uses: actions/setup-node@v4
        with: {node-version: '>=22 <${{ inputs.upper }}'}
      - uses: actions/setup-node@v4
        with: {node-version: '>=22.4/foo'}
      - uses: actions/setup-node@v4
        with: {node-version: '>>22'}
`))
	if err != nil || len(got.Dependencies) != 10 {
		t.Fatalf("%+v %v", got, err)
	}
	for name, want := range map[string]string{"node": ">=22.18.0 <23 || ^24", "go": "^1.27", "goreleaser": "~> v2"} {
		dep := dependencyByName(t, got.Dependencies, name)
		if dep.Version != "" || dep.VersionConstraint != want || dep.Raw != name+"@"+want {
			t.Errorf("%+v", dep)
		}
	}
}

func TestGitHubRustSetupChannels(t *testing.T) {
	got, err := (githubActionsWorkflowParser{}).Analyze("ci.yml", []byte(`
jobs:
  build:
    steps:
      - uses: dtolnay/rust-toolchain@master
        with: {toolchain: stable}
      - uses: actions-rust-lang/setup-rust-toolchain@v1
        with: {toolchain: nightly-2024-02-29}
      - uses: moonrepo/setup-rust@v1
        with: {channel: 1.90}
      - uses: dtolnay/rust-toolchain@stable
      - uses: dtolnay/rust-toolchain@master
        with: {toolchain: nightly-2025-02-29}
      - uses: moonrepo/setup-rust@v1
        with: {toolchain: stable}
      - uses: actions/setup-node@v4
        with: {node-version: nightly}
`))
	if err != nil || len(got.Dependencies) != 11 {
		t.Fatalf("%+v %v", got, err)
	}
	want := map[string]string{
		"jobs.build.steps[3].uses":           "stable",
		"jobs.build.steps[0].with.toolchain": "stable",
		"jobs.build.steps[1].with.toolchain": "nightly-2024-02-29",
		"jobs.build.steps[2].with.channel":   "1.90",
	}
	for _, dep := range got.Dependencies {
		if dep.Name != "rust" {
			continue
		}
		if dep.Version != "" || dep.VersionConstraint != want[dep.SourceGroup] || dep.Raw != "rust@"+dep.VersionConstraint {
			t.Errorf("%+v", dep)
		}
		delete(want, dep.SourceGroup)
	}
	if len(want) != 0 {
		t.Errorf("missing inputs %v", want)
	}
}

func TestGitHubSetupChannelInputs(t *testing.T) {
	got, err := (githubActionsActionParser{}).Analyze("action.yml", []byte(`
runs:
  using: composite
  steps:
    - uses: actions/setup-node@v4
      with: {node-version: lts/Jod}
    - uses: oven-sh/setup-bun@v2
      with: {bun-version: canary}
    - uses: astral-sh/setup-uv@v6
      with: {version: latest-known}
    - uses: actions/setup-go@v5
      with: {go-version: oldstable}
    - uses: actions/setup-go@v5
      with: {go-version: latest-known}
    - uses: actions/setup-node@v4
      with: {node-version: lts/../../local}
    - uses: actions/setup-python@v5
      with: {python-version: stable}
    - uses: other/setup-bun@v2
      with: {bun-version: canary}
`))
	if err != nil || len(got.Dependencies) != 12 {
		t.Fatalf("%+v %v", got, err)
	}
	for name, want := range map[string]string{"node": "lts/Jod", "bun": "canary", "uv": "latest-known", "go": "oldstable"} {
		dep := dependencyByName(t, got.Dependencies, name)
		if dep.Version != "" || dep.VersionConstraint != want || dep.Raw != name+"@"+want || dep.Scope != ScopeBuild {
			t.Errorf("%+v", dep)
		}
	}
}

func TestGitHubSetupMultipleVersions(t *testing.T) {
	got, err := (githubActionsWorkflowParser{}).Analyze("ci.yml", []byte(`
jobs:
  build:
    steps:
      - uses: actions/setup-python@v5
        with:
          python-version: |
            3.10
            ${{ matrix.runtime }}
            ${{ inputs.python ||
              3.11
            }}
            3.12
      - uses: actions/setup-dotnet@v4
        with:
          dotnet-version: "8.0.x\r\n\r\n10.0.100"
      - uses: actions/setup-java@v5
        with:
          java-version: |
            17
            21
      - uses: actions/setup-node@v4
        with:
          node-version: "20\n22"
`))
	if err != nil || len(got.Dependencies) != 10 {
		t.Fatalf("%+v %v", got, err)
	}
	want := map[string]string{
		"python@3.10":     "jobs.build.steps[0].with.python-version",
		"python@3.12":     "jobs.build.steps[0].with.python-version",
		"dotnet@8.0.x":    "jobs.build.steps[1].with.dotnet-version",
		"dotnet@10.0.100": "jobs.build.steps[1].with.dotnet-version",
		"java@17":         "jobs.build.steps[2].with.java-version",
		"java@21":         "jobs.build.steps[2].with.java-version",
	}
	for _, dep := range got.Dependencies {
		if dep.Scope != ScopeBuild {
			continue
		}
		if dep.SourceGroup != want[dep.Raw] || dep.Raw != dep.Name+"@"+dep.VersionConstraint || dep.Version != "" {
			t.Errorf("%+v", dep)
		}
		delete(want, dep.Raw)
	}
	if len(want) != 0 {
		t.Errorf("missing inputs %v", want)
	}
}

func TestGitHubSetupSeveralToolsPerAction(t *testing.T) {
	got, err := (githubActionsWorkflowParser{}).Analyze("ci.yml", []byte(`
jobs:
  test:
    steps:
      - uses: helm/kind-action@v1
        with:
          version: v0.28.0
          kubectl_version: v1.32.1
      - uses: erlef/setup-beam@v1
        with:
          otp-version: '27.0'
          elixir-version: '1.18'
          gleam-version: 1.10
          rebar3-version: ${{ matrix.rebar }}
      - uses: hashicorp/setup-terraform@v3
        with:
          terraform_version: 1.10.3
      - uses: other/setup-terraform@v3
        with:
          terraform_version: 1.11.0
      - uses: denoland/setup-deno@v2
        with:
          version: v2.4.0
`))
	if err != nil || len(got.Dependencies) != 11 {
		t.Fatalf("%+v %v", got, err)
	}
	want := map[string]string{
		"kind@v0.28.0":     "jobs.test.steps[0].with.version",
		"kubectl@v1.32.1":  "jobs.test.steps[0].with.kubectl_version",
		"erlang@27.0":      "jobs.test.steps[1].with.otp-version",
		"elixir@1.18":      "jobs.test.steps[1].with.elixir-version",
		"gleam@1.10":       "jobs.test.steps[1].with.gleam-version",
		"terraform@1.10.3": "jobs.test.steps[2].with.terraform_version",
	}
	for _, dep := range got.Dependencies {
		if dep.Scope != ScopeBuild {
			continue
		}
		if dep.SourceGroup != want[dep.Raw] || dep.Raw != dep.Name+"@"+dep.VersionConstraint || dep.Version != "" {
			t.Errorf("%+v", dep)
		}
		delete(want, dep.Raw)
	}
	if len(want) != 0 {
		t.Errorf("missing inputs %v", want)
	}
}

func TestGitHubRustRevisionDefaults(t *testing.T) {
	got, err := (githubActionsWorkflowParser{}).Analyze("ci.yml", []byte(`
jobs:
  test:
    steps:
      - uses: dtolnay/rust-toolchain@1.89.0
        with: {components: clippy}
      - uses: dtolnay/rust-toolchain@stable
        with: {toolchain: nightly}
      - uses: dtolnay/rust-toolchain@nightly
        with: {toolchain: "${{ matrix.toolchain }}"}
      - uses: dtolnay/rust-toolchain@master
      - uses: dtolnay/rust-toolchain@1234567890123456789012345678901234567890
      - uses: other/rust-toolchain@stable
      - uses: dtolnay/rust-toolchain@v1
`))
	if err != nil || len(got.Dependencies) != 9 {
		t.Fatalf("%+v %v", got, err)
	}
	want := map[string]string{"jobs.test.steps[0].uses": "1.89.0", "jobs.test.steps[1].with.toolchain": "nightly"}
	for _, dep := range got.Dependencies {
		if dep.Name != "rust" {
			continue
		}
		if dep.Version != "" || dep.VersionConstraint != want[dep.SourceGroup] {
			t.Errorf("%+v", dep)
		}
		delete(want, dep.SourceGroup)
	}
	if len(want) != 0 {
		t.Errorf("missing inputs %v", want)
	}
}

func TestGitHubSetupNodeRuntime(t *testing.T) {
	got, err := (githubActionsWorkflowParser{}).Analyze("ci.yml", []byte(`
jobs:
  build:
    steps:
      - uses: pnpm/setup@v1
        with: {version: 10, runtime: node@^26.12.1}
      - uses: voidzero-dev/setup-vp@v1
        with: {node-version: lts}
      - uses: pnpm/setup@v1
        with: {runtime: node@lts}
      - uses: pnpm/setup@v1
        with: {runtime: bun@24}
      - uses: pnpm/setup@v1
        with: {runtime: 24}
      - uses: pnpm/setup@v1
        with: {runtime: 'node@${{ matrix.node }}'}
      - uses: pnpm/setup@v1
        with: {runtime: node@24@25}
      - uses: other/setup-vp@v1
        with: {node-version: 24}
`))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"jobs.build.steps[0].with.version":      "pnpm@10",
		"jobs.build.steps[0].with.runtime":      "node@^26.12.1",
		"jobs.build.steps[1].with.node-version": "node@lts",
		"jobs.build.steps[2].with.runtime":      "node@lts",
	}
	for _, dep := range got.Dependencies {
		if dep.PackageType != "generic" {
			continue
		}
		if want[dep.SourceGroup] != dep.Raw || dep.Raw != dep.Name+"@"+dep.VersionConstraint || dep.Version != "" {
			t.Errorf("unexpected tool %+v", dep)
		}
		delete(want, dep.SourceGroup)
	}
	if len(want) != 0 {
		t.Errorf("missing tools %v", want)
	}
}

func TestGitHubSetupLatestSelector(t *testing.T) {
	got, err := (githubActionsWorkflowParser{}).Analyze("ci.yml", []byte(`
jobs:
  build:
    steps:
      - uses: docker/setup-buildx-action@v3
        with: {version: latest}
      - uses: peaceiris/actions-hugo@v3
        with: {hugo-version: latest}
      - uses: other/setup-buildx-action@v3
        with: {version: latest}
      - uses: docker/setup-buildx-action@v3
      - uses: docker/setup-buildx-action@v3
        with: {version: latest-known}
      - uses: gradle/actions/setup-gradle@v4
        with: {gradle-version: latest}
`))
	if err != nil || len(got.Dependencies) != 8 {
		t.Fatalf("%+v %v", got, err)
	}
	for name, group := range map[string]string{"buildx": "jobs.build.steps[0].with.version", "hugo": "jobs.build.steps[1].with.hugo-version"} {
		dep := dependencyByName(t, got.Dependencies, name)
		if dep.Raw != name+"@latest" || dep.VersionConstraint != "latest" || dep.Version != "" || dep.SourceGroup != group || dep.Scope != ScopeBuild {
			t.Errorf("unexpected selector %+v", dep)
		}
	}
}

func TestGitHubParallelSetupSteps(t *testing.T) {
	got, err := (githubActionsWorkflowParser{}).Analyze("ci.yml", []byte(`
jobs:
  build:
    steps:
      - parallel:
          - uses: voidzero-dev/setup-vp@v1
            with: {version: 1.9.0, node-version: 24}
          - uses: actions/setup-python@v5
            with: {python-version: 3.10}
          - uses: other/setup-vp@v1
            with: {version: 2}
      - parallel: {uses: ignored/action@v1}
      - run: echo ok
        parallel:
          - uses: ignored/action@v1
      - uses: github/gh-aw-actions/setup-cli@v1
        with: {version: v1.4.8}
`))
	if err != nil || len(got.Dependencies) != 8 {
		t.Fatalf("%+v %v", got, err)
	}
	for _, tc := range []struct{ name, group, constraint string }{
		{"voidzero-dev/setup-vp", "jobs.build.steps[0].parallel", "v1"},
		{"vite-plus", "jobs.build.steps[0].parallel[0].with.version", "1.9.0"},
		{"node", "jobs.build.steps[0].parallel[0].with.node-version", "24"},
		{"python", "jobs.build.steps[0].parallel[1].with.python-version", "3.10"},
		{"gh-aw", "jobs.build.steps[3].with.version", "v1.4.8"},
	} {
		dep := dependencyByName(t, got.Dependencies, tc.name)
		if dep.SourceGroup != tc.group || dep.VersionConstraint != tc.constraint {
			t.Errorf("%s: %+v", tc.name, dep)
		}
	}
}

func TestGitHubSetupImageInputs(t *testing.T) {
	got, err := (githubActionsWorkflowParser{}).Analyze("ci.yml", []byte(`
jobs:
  build:
    steps:
      - uses: helm/kind-action@v1
        with: {version: v0.27.0, node_image: kindest/node:v1.32.0}
      - uses: renovatebot/github-action@v1
        with:
          renovate-image: localhost:5000/team/image
          renovate-version: 45.4.0@sha256:fee4fdbe137e25cfaa5f4a53f6be4869afae9fd6e32dc94c8855554d8f020f89
      - uses: renovatebot/github-action@v1
        with: {renovate-image: example/image:1, renovate-version: 2}
      - uses: renovatebot/github-action@v1
        with: {renovate-version: 44.10}
      - uses: zizmorcore/zizmor-action@v1
        with: {version: v1.32.0rc1}
      - uses: zizmorcore/zizmor-action@v1
      - uses: helm/kind-action@v1
        with: {node_image: 'bad image'}
      - uses: renovatebot/github-action@v1
        with: {renovate-image: '${{ inputs.image }}', renovate-version: 3}
      - uses: renovatebot/github-action@v1
        with: {renovate-image: other/image, renovate-version: '${{ inputs.tag }}'}
`))
	if err != nil || len(got.Dependencies) != 15 {
		t.Fatalf("%+v %v", got, err)
	}
	for _, tc := range []struct{ name, tag, group string }{
		{"kindest/node", "v1.32.0", "jobs.build.steps[0].with.node_image"},
		{"localhost:5000/team/image", "45.4.0", "jobs.build.steps[1].with.renovate-image"},
		{"example/image", "1", "jobs.build.steps[2].with.renovate-image"},
	} {
		dep := dependencyByName(t, got.Dependencies, tc.name)
		if dep.PackageType != "docker" || dep.Version != tc.tag || dep.SourceGroup != tc.group || dep.Scope != ScopeBuild || dep.OriginKind != OriginRegistry {
			t.Errorf("%+v", dep)
		}
	}
	if dep := dependencyByName(t, got.Dependencies, "localhost:5000/team/image"); dep.Attributes["digest"] != "sha256:fee4fdbe137e25cfaa5f4a53f6be4869afae9fd6e32dc94c8855554d8f020f89" {
		t.Errorf("%+v", dep)
	}
	for name, v := range map[string]string{"renovate": "44.10", "zizmor": "v1.32.0rc1", "kind": "v0.27.0"} {
		dep := dependencyByName(t, got.Dependencies, name)
		if dep.VersionConstraint != v || dep.Version != "" || dep.PackageType != "generic" {
			t.Errorf("%+v", dep)
		}
	}
}

func TestGitHubCargoInstall(t *testing.T) {
	got, err := (githubActionsWorkflowParser{}).Analyze("ci.yml", []byte(`
jobs:
  build:
    steps:
      - uses: baptiste0928/cargo-install@v3
        with: {crate: cargo-nextest, version: '=0.9.152'}
      - uses: baptiste0928/cargo-install@v3
        with: {crate: cargo-insta}
      - uses: baptiste0928/cargo-install@v3
        with: {crate: cross, git: https://github.com/cross-rs/cross}
      - uses: baptiste0928/cargo-install@v3
        with: {crate: tool, version: 0.10}
      - uses: baptiste0928/cargo-install@v3
        with: {crate: example, version: '${{ matrix.version }}'}
      - uses: other/cargo-install@v3
        with: {crate: ignored}
      - uses: baptiste0928/cargo-install@v3
        with: {crate: '${{ matrix.crate }}'}
      - uses: baptiste0928/cargo-install@v3
        with: {crate: bad/name}
      - uses: baptiste0928/cargo-install@v3
        with: {crate: ignored, git: '${{ inputs.source }}'}
`))
	if err != nil || len(got.Dependencies) != 14 {
		t.Fatalf("%+v %v", got, err)
	}
	for name, v := range map[string]string{"cargo-nextest": "=0.9.152", "cargo-insta": "", "tool": "0.10", "example": ""} {
		dep := dependencyByName(t, got.Dependencies, name)
		if dep.PackageType != "cargo" || dep.OriginKind != OriginRegistry || dep.Scope != ScopeBuild || dep.Relationship != RelationshipDirect || dep.VersionConstraint != v || dep.Version != "" {
			t.Errorf("%+v", dep)
		}
	}
	dep := dependencyByName(t, got.Dependencies, "cross")
	if dep.SourceGroup != "jobs.build.steps[2].with.crate" || dep.OriginKind != OriginGit || dep.Attributes["source_url"] != "https://github.com/cross-rs/cross" || dep.VersionConstraint != "" {
		t.Errorf("%+v", dep)
	}
}

func TestGitHubRustExplicitSelectors(t *testing.T) {
	got, err := (githubActionsWorkflowParser{}).Analyze("ci.yml", []byte(`
jobs:
  build:
    steps:
      - uses: dtolnay/rust-toolchain@master
        with: {toolchain: stable 2 weeks ago}
      - uses: dtolnay/rust-toolchain@stable
        with: {toolchain: stable-x86_64-pc-windows-msvc}
      - uses: dtolnay/rust-toolchain@master
        with: {toolchain: 1.100}
      - uses: dtolnay/rust-toolchain@master
        with: {toolchain: stable 0 weeks ago}
      - uses: dtolnay/rust-toolchain@master
        with: {toolchain: stable-unknown-platform}
      - uses: actions-rust-lang/setup-rust-toolchain@v1
        with: {toolchain: stable 2 weeks ago}
      - uses: dtolnay/rust-toolchain@stable-x86_64-pc-windows-msvc
`))
	if err != nil || len(got.Dependencies) != 10 {
		t.Fatalf("%+v %v", got, err)
	}
	want := map[string]string{
		"jobs.build.steps[0].with.toolchain": "stable 2 weeks ago",
		"jobs.build.steps[1].with.toolchain": "stable-x86_64-pc-windows-msvc",
		"jobs.build.steps[2].with.toolchain": "1.100",
	}
	for _, dep := range got.Dependencies {
		if dep.Name != "rust" {
			continue
		}
		if dep.Version != "" || want[dep.SourceGroup] != dep.VersionConstraint {
			t.Errorf("%+v", dep)
		}
		delete(want, dep.SourceGroup)
	}
	if len(want) != 0 {
		t.Errorf("missing %v", want)
	}
}

func TestGitHubSetupRuntimeAndDistribution(t *testing.T) {
	got, err := (githubActionsWorkflowParser{}).Analyze("ci.yml", []byte(`
jobs:
  build:
    steps:
      - uses: conda-incubator/setup-miniconda@v3
        with: {python-version: 3.10, miniforge-version: latest}
      - uses: graalvm/setup-graalvm@v1
        with: {java-version: 17, version: 22.3.0}
      - uses: other/setup-graalvm@v1
        with: {java-version: 17, version: 22.3.0}
      - uses: helm/chart-testing-action@v2
        with: {version: 3.15.0}
      - uses: pulumi/actions@v6
        with: {pulumi-version: dev}
`))
	if err != nil || len(got.Dependencies) != 11 {
		t.Fatalf("%+v %v", got, err)
	}
	for _, tc := range []struct{ name, group, value string }{
		{"pulumi", "jobs.build.steps[4].with.pulumi-version", "dev"},
		{"python", "jobs.build.steps[0].with.python-version", "3.10"},
		{"miniforge", "jobs.build.steps[0].with.miniforge-version", "latest"},
		{"java", "jobs.build.steps[1].with.java-version", "17"},
		{"graalvm", "jobs.build.steps[1].with.version", "22.3.0"},
		{"chart-testing", "jobs.build.steps[3].with.version", "3.15.0"},
	} {
		dep := dependencyByName(t, got.Dependencies, tc.name)
		if dep.SourceGroup != tc.group || dep.VersionConstraint != tc.value || dep.Version != "" || dep.Scope != ScopeBuild {
			t.Errorf("%+v", dep)
		}
	}
}

func TestGitHubSetupToolSpecificSelectors(t *testing.T) {
	for _, tc := range []struct{ tool, valid, invalid string }{
		{"python", "3.14t", "3.14tt"},
		{"python", "pypy-3.11-nightly", "pypy-3.11/script"},
		{"dotnet", "10.0.1xx", "10.0.1xx.zip"},
		{"go", "^1.16.x", "^1.16.x.0"},
		{"node", "16 || 22", "16 ||"},
		{"ruby", "jruby-9.4", "jruby-9."},
		{"ruby", "mswin", "mswin/script"},
		{"biome", "latest", "latest-known"},
		{"elixir", "latest", "lts"},
		{"tflint", "latest", "nightly"},
		{"deno", "vx.x.x", "vx.x.x.x"},
		{"bun", "canary", "vx.x.x"},
		{"julia", "lts", "lts/*"},
		{"foundry", "nightly", "nightly/path"},
		{"graalvm", "25i-latest", "0i-latest"},
		{"graalvm", "mandrel-latest", "mandrel-latest.zip"},
		{"prek", "latest-known", "latest-known/extra"},
		{"golangci-lint", "abcdef0123456789abcdef0123456789abcdef01", "abcdef0"},
		{"goreleaser", "nightly", "ruby"},
		{"dart", "stable", "dev"},
	} {
		if !githubSetupChannel(tc.tool, tc.valid) || githubSetupChannel(tc.tool, tc.invalid) {
			t.Errorf("%+v", tc)
		}
	}
}

func TestGitHubReleaseInstallers(t *testing.T) {
	got, err := (githubActionsWorkflowParser{}).Analyze("ci.yml", []byte(`
jobs:
  build:
    steps:
      - uses: sigoden/install-binary@v1
        with: {repo: WebAssembly/binaryen, tag: version_133}
      - uses: jaxxstorm/action-install-gh-release@v1
        with: {repo: team/tool, tag: release/v2.0}
      - uses: other/install-binary@v1
        with: {repo: team/wrong, tag: v1}
      - uses: sigoden/install-binary@v1
        with: {repo: team/nested/tool, tag: v1}
      - uses: sigoden/install-binary@v1
        with: {repo: team/dynamic, tag: '${{ inputs.tag }}'}
      - uses: sigoden/install-binary@v1
        with: {repo: team/untagged}
      - uses: sigoden/install-binary@v1
        with: {repo: team/invalid, tag: '../v2'}
`))
	if err != nil || len(got.Dependencies) != 9 {
		t.Fatalf("%+v %v", got, err)
	}
	for _, tc := range []struct{ name, tag, group string }{
		{"WebAssembly/binaryen", "version_133", "jobs.build.steps[0].with.tag"},
		{"team/tool", "release/v2.0", "jobs.build.steps[1].with.tag"},
	} {
		dep := dependencyByName(t, got.Dependencies, tc.name)
		if dep.Raw != tc.name+"@"+tc.tag || dep.VersionConstraint != tc.tag || dep.Version != "" || dep.SourceGroup != tc.group || dep.OriginKind != OriginGit || dep.Scope != ScopeBuild || dep.Attributes["source_ref_kind"] != "tag" || dep.Attributes["source_url"] != "https://github.com/"+tc.name {
			t.Errorf("%+v", dep)
		}
	}
}

func TestGitHubFlutterChannelFallback(t *testing.T) {
	got, err := (githubActionsWorkflowParser{}).Analyze("ci.yml", []byte(`
jobs:
  build:
    steps:
      - uses: subosito/flutter-action@v2
        with: {channel: beta}
      - uses: subosito/flutter-action@v2
        with: {channel: stable, flutter-version: 3.10}
      - uses: subosito/flutter-action@v2
        with: {channel: master, flutter-version-file: pubspec.yaml}
      - uses: subosito/flutter-action@v2
        with: {channel: stable, flutter-version: '${{ inputs.version }}'}
      - uses: subosito/flutter-action@v2
        with: {channel: arbitrary}
`))
	if err != nil || len(got.Dependencies) != 7 {
		t.Fatalf("%+v %v", got, err)
	}
	want := map[string]string{"jobs.build.steps[0].with.channel": "beta", "jobs.build.steps[1].with.flutter-version": "3.10"}
	for _, dep := range got.Dependencies {
		if dep.Name != "flutter" {
			continue
		}
		if dep.VersionConstraint != want[dep.SourceGroup] || dep.Version != "" {
			t.Errorf("%+v", dep)
		}
		delete(want, dep.SourceGroup)
	}
	if len(want) != 0 {
		t.Errorf("missing %+v", want)
	}
}

func TestDockerSetupImageTag(t *testing.T) {
	got, err := (githubActionsWorkflowParser{}).Analyze("ci.yml", []byte(`jobs:
  build:
    steps:
      - uses: docker/setup-docker-action@v5
        with: {version: "type=image,tag=29"}
      - uses: docker/setup-docker-action@v5
        with: {version: "type=image,tag=29,tag=30"}
      - uses: docker/setup-docker-action@v5
        with: {version: "type=image,tag=${{ matrix.tag }}"}
      - uses: docker/setup-docker-action@v5
        with: {version: "type=image,tag=>=20"}
      - uses: docker/setup-buildx-action@v3
        with: {version: "type=image,tag=29"}
`))
	if err != nil || len(got.Dependencies) != 6 {
		t.Fatalf("%+v %v", got, err)
	}
	d := dependencyByName(t, got.Dependencies, "docker")
	if d.VersionConstraint != "29" || d.SourceGroup != "jobs.build.steps[0].with.version" || d.Scope != ScopeBuild || d.Version != "" {
		t.Fatalf("%+v", d)
	}
}

func TestPythonSetupNumericRanges(t *testing.T) {
	got, err := (githubActionsWorkflowParser{}).Analyze("ci.yml", []byte(`jobs:
  test:
    steps:
      - uses: actions/setup-python@v6
        with:
          python-version: |
            ==3.8
            3.8 - 3.15
            3.8 - ${{ matrix.upper }}
            3.8 -
            3.8 - 3.9.0.1
            ===3.10
            ==3.10.txt
      - uses: actions/setup-node@v5
        with: {node-version: "==3.8"}
`))
	if err != nil || len(got.Dependencies) != 4 {
		t.Fatalf("%+v %v", got, err)
	}
	want := map[string]bool{"==3.8": true, "3.8 - 3.15": true}
	for _, d := range got.Dependencies {
		if d.Name != "python" {
			continue
		}
		if !want[d.VersionConstraint] || d.Version != "" || d.SourceGroup != "jobs.test.steps[0].with.python-version" {
			t.Errorf("%+v", d)
		}
		delete(want, d.VersionConstraint)
	}
	if len(want) != 0 {
		t.Errorf("missing %v", want)
	}
}

func TestSetupMiseMinimumAndJavaRuntime(t *testing.T) {
	got, err := (githubActionsWorkflowParser{}).Analyze("ci.yml", []byte(`jobs:
  build:
    steps:
      - uses: jdx/mise-action@v5
        with: {min_version: 2026.12.0}
      - uses: jdx/mise-action@v5
        with: {min_version: 2025.9.0, version: 2026.1.1}
      - uses: jdx/mise-action@v5
        with: {min_version: 2026.2.0, version: "${{ inputs.version }}"}
      - uses: jdx/mise-action@v5
        with: {min_version: "${{ inputs.minimum }}"}
      - uses: jdx/mise-action@v5
        with: {min_version: ">=1.2"}
      - uses: actions/setup-java@v5
        with: {java-version: 17}
      - uses: actions/setup-java@v5
        with:
          java-package: jre
          java-version: |
            17
            21
`))
	if err != nil || len(got.Dependencies) != 12 {
		t.Fatalf("%+v %v", got, err)
	}
	want := map[string]string{
		"mise@>=2026.12.0": "jobs.build.steps[0].with.min_version",
		"mise@2026.1.1":    "jobs.build.steps[1].with.version",
		"java@17":          "jobs.build.steps[5].with.java-version",
		"java-jre@17":      "jobs.build.steps[6].with.java-version",
		"java-jre@21":      "jobs.build.steps[6].with.java-version",
	}
	for _, d := range got.Dependencies {
		if d.Scope != ScopeBuild {
			continue
		}
		if want[d.Raw] != d.SourceGroup || d.Version != "" || d.Raw != d.Name+"@"+d.VersionConstraint {
			t.Errorf("%+v", d)
		}
		delete(want, d.Raw)
	}
	if len(want) != 0 {
		t.Errorf("missing %v", want)
	}
}

func TestSetupJavaEarlyAccess(t *testing.T) {
	got, err := (githubActionsWorkflowParser{}).Analyze("ci.yml", []byte(`jobs:
  build:
    steps:
      - uses: oracle-actions/setup-java@v1
        with: {release: EA}
      - uses: graalvm/setup-graalvm@v1
        with: {java-version: latest-ea}
      - uses: oracle-actions/setup-java@v1
        with: {release: "${{ matrix.release }}", version: 21}
      - uses: other/setup-java@v1
        with: {release: EA}
      - uses: actions/setup-node@v5
        with: {node-version: EA}
`))
	if err != nil || len(got.Dependencies) != 7 {
		t.Fatalf("%+v %v", got, err)
	}
	want := map[string]string{"jobs.build.steps[0].with.release": "EA", "jobs.build.steps[1].with.java-version": "latest-ea"}
	for _, dep := range got.Dependencies {
		if dep.Scope != ScopeBuild {
			continue
		}
		if dep.Name != "java" || dep.Version != "" || want[dep.SourceGroup] != dep.VersionConstraint {
			t.Errorf("%+v", dep)
		}
		delete(want, dep.SourceGroup)
	}
	if len(want) != 0 {
		t.Errorf("missing %v", want)
	}
}

func TestVendoredPnpmSetup(t *testing.T) {
	const workflow = `jobs:
  test:
    steps:
      - uses: tempoxyz/gh-actions/vendor/pnpm/action-setup@v1
        with: {version: 10.1.2}
      - uses: other/gh-actions/vendor/pnpm/action-setup@v1
        with: {version: 10.1.3}
      - uses: tempoxyz/gh-actions/vendor/pnpm/action-setup/example@v1
        with: {version: 10.1.4}
      - uses: tempoxyz/gh-actions/vendor/pnpm/action-setup@v1
        with: {version: "${{ inputs.version }}"}
      - uses: tempoxyz/gh-actions/vendor/pnpm/action-setup@v1
`
	got, err := (githubActionsWorkflowParser{}).Analyze("ci.yml", []byte(workflow))
	if err != nil {
		t.Fatal(err)
	}
	var tools []DependencyReference
	for _, dep := range got.Dependencies {
		if dep.Name == "pnpm" {
			tools = append(tools, dep)
		}
	}
	if len(tools) != 1 || tools[0].VersionConstraint != "10.1.2" || tools[0].SourceGroup != "jobs.test.steps[0].with.version" {
		t.Fatalf("%+v", got.Dependencies)
	}
}

func TestFastDotnetSDK(t *testing.T) {
	const workflow = `jobs:
  test:
    steps:
      - uses: fast-actions/setup-dotnet@v1.6.0
        with:
          sdk-version: |
            11.x.x, 10.x
            9.0.100-preview.7
            lts, sts
          aspnetcore-version: 8.0.1
      - uses: fast-actions/setup-dotnet@v1
        with: {runtime-version: 8.0.2}
      - uses: fast-actions/setup-dotnet@v1
        with: {sdk-version: "${{ format('x, 7.0.1, y', inputs.version) }}"}
      - uses: other/setup-dotnet@v1
        with: {sdk-version: 6.x.x}
      - uses: fast-actions/setup-dotnet@v1
        with: {sdk-version: 5.x.x.bad}
`
	got, err := (githubActionsWorkflowParser{}).Analyze("ci.yml", []byte(workflow))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{"11.x.x": true, "10.x": true, "9.0.100-preview.7": true, "lts": true, "sts": true}
	for _, dep := range got.Dependencies {
		if dep.Name != "dotnet" {
			continue
		}
		if !want[dep.VersionConstraint] || dep.SourceGroup != "jobs.test.steps[0].with.sdk-version" || dep.Version != "" {
			t.Errorf("%+v", dep)
		}
		delete(want, dep.VersionConstraint)
	}
	if len(want) != 0 {
		t.Errorf("missing SDKs %v", want)
	}
}

func TestSetupRuntimeNamesAndDockerChannels(t *testing.T) {
	got, err := (githubActionsWorkflowParser{}).Analyze("ci.yml", []byte(`jobs:
  test:
    steps:
      - uses: pnpm/setup@v3
        with: {runtime: node}
      - uses: pnpm/setup@v3
        with: {runtime: deno}
      - uses: pnpm/setup@v3
        with: {runtime: bun}
      - uses: pnpm/setup@v3
        with: {runtime: node@}
      - uses: docker/setup-docker-action@v4
        with: {channel: stable}
      - uses: docker/setup-docker-action@v4
        with: {channel: test, version: 27}
      - uses: docker/setup-docker-action@v4
        with: {channel: edge, version: "${{ inputs.version }}"}
      - uses: docker/setup-docker-action@v4
        with: {channel: nightly}
`))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"node": "", "bun": "", "deno": "", "docker@stable": "stable", "docker@27": "27"}
	for _, dep := range got.Dependencies {
		if dep.PackageType != "generic" {
			continue
		}
		if v, ok := want[dep.Raw]; !ok || dep.VersionConstraint != v || dep.Version != "" {
			t.Errorf("%+v", dep)
		}
		delete(want, dep.Raw)
	}
	if len(want) != 0 {
		t.Errorf("missing %v", want)
	}
}
