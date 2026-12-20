# GitHub Actions scan results

The comparison uses `deplens --json` from `main` at `87ec8dd3` and the Actions changes at `34f57247` on the same inputs.
Each row links to a fixture or a test that contains the example.
For Julia, the scan uses the test selector in a setup step.
For local actions, the scan includes the caller and the action metadata.

The output column lists selected changes from the comparison.
Values for added references come from `raw`.
The last column shows historical gains in sources, references, and versions from panel v310.
The comparison covers individual examples and does not rerun the panel.

| Experiment | Example | Change from `main` | Panel v310 sources/references/versions |
| --- | --- | --- | --- |
| 7 | [Node.js and pnpm setup](../../testdata/github-setup/.github/workflows/build.yml) | Adds `node@22.x` and `pnpm@10.15.0`. | 0/17031/6612 |
| 50 | [Linter setup with version v2.12.2 in `TestGitHubAdditionalSetupTools`](../../internal/analyze/github_actions_setup_test.go) | Adds `golangci-lint@v2.12.2`. | 0/462/318 |
| 51 | [Forgejo workflow](../../testdata/forge-actions/.forgejo/workflows/build.yml) | Adds a source with `alpine:3.20` and `node@22`. | 168/480/238 |
| 52 | [Nested release workflow](../../testdata/github-actions/templates/.github/workflows/examples/build/release.yaml) | Adds a source with `acme/shared/.github/workflows/release.yml@v1`. | 45/146/44 |
| 53 | [Aliased Python input in `TestGitHubSetupAliasesPreserveConsumerAndScalar`](../../internal/analyze/github_actions_setup_test.go) | Adds `python@3.10`. | 0/2/0 |
| 54 | [Go range in `TestGitHubSetupRanges`](../../internal/analyze/github_actions_setup_test.go) | Adds `go@^1.27`. | 0/247/0 |
| 55 | [Explicit Rust channel in `TestGitHubRustSetupChannels`](../../internal/analyze/github_actions_setup_test.go) | Adds `rust@stable`. | 0/520/72 |
| 56 | [Node.js and Go channels in `TestGitHubSetupChannelInputs`](../../internal/analyze/github_actions_setup_test.go) | Adds `node@lts/Jod` and `go@oldstable`. | 0/1087/0 |
| 57 | [Multiline Python versions in `TestGitHubSetupMultipleVersions`](../../internal/analyze/github_actions_setup_test.go) | Adds `python@3.10` and `python@3.12`. | 0/74/0 |
| 58 | [Kind action with two tools in `TestGitHubSetupSeveralToolsPerAction`](../../internal/analyze/github_actions_setup_test.go) | Adds `kind@v0.28.0` and `kubectl@v1.32.1`. | 0/625/304 |
| 59 | [Rust action revision 1.89.0 in `TestGitHubRustRevisionDefaults`](../../internal/analyze/github_actions_setup_test.go) | Adds `rust@1.89.0`. | 0/366/0 |
| 60 | [SHA pin with comment `tag=v3` in `TestGitHubActionPinAnnotations`](../../internal/analyze/github_actions_workflow_test.go) | Keeps the commit and adds `attributes.version_comment` with value `v3`. | 0/0/169 |
| 61 | [Docker action with registry image](../../testdata/github-actions/docker-action-registry/action.yaml) | Adds `registry.example.org/team/build` with tag `v2` and the digest. | 0/9/6 |
| 63 | [pnpm runtime input in `TestGitHubSetupNodeRuntime`](../../internal/analyze/github_actions_setup_test.go) | Adds `node@^26.12.1`. | 0/90/23 |
| 64 | [Buildx latest selector in `TestGitHubSetupLatestSelector`](../../internal/analyze/github_actions_setup_test.go) | Adds `buildx@latest`. | 0/224/0 |
| 65 | [Parallel Vite+ setup step in `TestGitHubParallelSetupSteps`](../../internal/analyze/github_actions_setup_test.go) | Adds `vite-plus@1.9.0` and `node@24`. | 0/181/86 |
| 66 | [Kind node image in `TestGitHubSetupImageInputs`](../../internal/analyze/github_actions_setup_test.go) | Adds `kindest/node:v1.32.0`. | 0/48/45 |
| 67 | [Cargo installer with crate version in `TestGitHubCargoInstall`](../../internal/analyze/github_actions_setup_test.go) | Adds `cargo-nextest@=0.9.152`. | 0/91/12 |
| 68 | [Relative Rust toolchain in `TestGitHubRustExplicitSelectors`](../../internal/analyze/github_actions_setup_test.go) | Adds `rust@stable 2 weeks ago`. | 0/6/0 |
| 69 | [Miniconda runtime inputs in `TestGitHubSetupRuntimeAndDistribution`](../../internal/analyze/github_actions_setup_test.go) | Adds `miniforge@latest` and `python@3.10`. | 0/120/25 |
| 70 | [Step with duplicate `env` keys in `TestWorkflowDuplicateStepEnv`](../../internal/analyze/github_actions_workflow_test.go) | Changes `failed` to `partial` with a warning and retains `actions/setup-python@v5` and `python@3.10`. | 0/15/0 |
| 72 | [Binaryen release tag in `TestGitHubReleaseInstallers`](../../internal/analyze/github_actions_setup_test.go) | Adds `WebAssembly/binaryen@version_133`. | 0/34/4 |
| 73 | [Job container with Docker scheme in `TestWorkflowDockerScheme`](../../internal/analyze/github_actions_workflow_test.go) | Adds `docker://rust:1.90.0`. | 0/12/5 |
| 76 | [Docker version `type=image,tag=29` in `TestDockerSetupImageTag`](../../internal/analyze/github_actions_setup_test.go) | Adds `docker@29`. | 0/5/0 |
| 77 | [Python equality and range in `TestPythonSetupNumericRanges`](../../internal/analyze/github_actions_setup_test.go) | Adds `python@==3.8` and `python@3.8 - 3.15`. | 0/2/1 |
| 79 | [Julia `lts` with `julia-actions/setup-julia@v2` in `TestGitHubSetupToolSpecificSelectors`](../../internal/analyze/github_actions_setup_test.go) | Adds `julia@lts`. | 0/13/1 |
| 80 | [mise minimum and Java runtime in `TestSetupMiseMinimumAndJavaRuntime`](../../internal/analyze/github_actions_setup_test.go) | Adds `mise@>=2026.12.0` and `java-jre@17`. | 0/8/1 |
| 81 | [Local wrapper in the `good` project in `TestScanLocalSetupForwarding`](../../internal/analyze/github_actions_local_test.go) | Adds `node@22`. | 0/12/8 |
| 82 | [Forwarded Java input in the `jdk` action in `TestScanForwardedJDK`](../../internal/analyze/github_actions_local_test.go) | Adds `java@17`. | 0/4/0 |
| 87 | [Fast .NET SDK wildcard in `TestFastDotnetSDK`](../../internal/analyze/github_actions_setup_test.go) | Adds `dotnet@11.x.x`. | 0/2/0 |
| 89 | [Named pnpm runtime and Docker channel in `TestSetupRuntimeNamesAndDockerChannels`](../../internal/analyze/github_actions_setup_test.go) | Adds `deno` and `docker@stable`. | 0/2/0 |
