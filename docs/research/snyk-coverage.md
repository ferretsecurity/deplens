# Snyk Open Source dependency source coverage

Preserved from issue #136. References to candidate data and pre-implementation follow-up describe the original research, not additional setup required by deplens. The listed memberships have since shipped as the `snyk` preset; see [Coverage presets](../coverage-presets.md).

Research date: 2026-09-17. Product boundary: Snyk Open Source SCA, using CLI, IDE, or SCM integrations. Snyk Code, Container, and IaC are separate products and do not establish membership here. This report follows the shared preset definition and maps the current default detectors.

The preset means that Snyk has a supported way to analyze the source format with the necessary setup. It does not promise that default auto-discovery finds every file or that every dependency reference appears in a scan. Native tooling, installation, restoration, explicit file selection, and preview settings count as setup.

## Confirmed source formats

Each row's detector IDs are candidates for exclusion. Companion files and tooling are prerequisites, not reasons to call a source unsupported.

| Manager / source | deplens detector IDs | Setup and evidence |
| --- | --- | --- |
| pip requirements, including alternative names and `.in` files | `python-requirements`, `python-requirements-dir`, `python-constraints` | Install dependencies in the selected Python environment. Use `snyk test --file=PATH --package-manager=pip` for nonstandard names, including files under `requirements/`. Requirements syntax is selected by the explicit manager, not the extension. Constraints can be supplied as requirements input to inspect their package entries; normal constraint-only files do not themselves install packages. [CLI file selection](https://docs.snyk.io/developer-tools/snyk-cli/commands/test), [Python resolver](https://github.com/snyk/snyk-python-plugin/blob/master/pysrc/pip_resolve.py). |
| Poetry | `python-poetry-lock` | `pyproject.toml` and `poetry.lock` must both exist. Poetry v1 and v2 are supported. Generate the lockfile with Poetry when missing. [Python CLI](https://docs.snyk.io/supported-languages/supported-languages-list/python/snyk-cli-for-python). |
| Pipenv | `python-pipfile`, `python-pipfile-lock` | Both files and the installed project are needed; `pipenv install` prepares resolution. [Python CLI](https://docs.snyk.io/supported-languages/supported-languages-list/python/snyk-cli-for-python). |
| setuptools `setup.py` | `python-setup-py` | Install the project and select `--file=setup.py`; it is not auto-discovered. Snyk documents `install_requires` analysis. Extras and other reference details are not guaranteed by format support. [Python CLI](https://docs.snyk.io/supported-languages/supported-languages-list/python/snyk-cli-for-python). |
| uv | `python-uv` | Native Early Access support shipped April 9, 2026, for CLI v1.1304 onward. Enable it under Snyk Preview. `test`, `monitor`, and `sbom` support uv. The CLI recognizes `uv.lock`, gated by `enableUvCLI`. This is native support, distinct from the earlier SBOM-export workaround. [Release announcement](https://updates.snyk.io/announcing-native-uv-support-for-the-snyk-cli/), [CLI detection](https://github.com/snyk/cli/blob/master/src/lib/detect.ts). |
| npm, Yarn, pnpm | `js`, `js-npm-lock`, `js-yarn`, `js-pnpm-lock` | `package.json`, npm lockfiles v1-v3, Yarn 1-4, pnpm 7-10. Generate missing lockfiles or use an installed project where supported. Include development dependencies with `--dev`. [JavaScript](https://docs.snyk.io/supported-languages/supported-languages-list/javascript). |
| Maven | `java` | `pom.xml`; working Maven environment, required artifacts installed, project profiles/settings supplied as needed. [Java and Kotlin](https://docs.snyk.io/supported-languages/supported-languages-list/java-and-kotlin), [build requirements](https://docs.snyk.io/developer-tools/snyk-cli/scan-and-maintain-projects-using-the-cli/snyk-cli-for-open-source/open-source-projects-that-must-be-built-before-testing-with-the-snyk-cli). |
| Gradle Groovy / Kotlin | `java-gradle`, `java-gradle-kts`, `java-gradle-lockfile` | Snyk invokes Gradle; CLI supports both build DSLs. Configure subprojects, configurations and attributes as needed. SCM also documents `gradle.lockfile`. [Java and Kotlin](https://docs.snyk.io/supported-languages/supported-languages-list/java-and-kotlin), [SCM Gradle](https://docs.snyk.io/supported-languages/supported-languages-list/java-and-kotlin/git-repositories-with-maven-and-gradle), [Gradle plugin](https://github.com/snyk/snyk-gradle-plugin). |
| sbt | `scala-sbt-build` | `build.sbt`; install sbt and its dependency-graph plugin using the Snyk-documented `addSbtPlugin` form. CLI execution covers computed build declarations more broadly than SCM parsing. [Scala](https://docs.snyk.io/supported-languages/supported-languages-list/scala). |
| Bundler | `ruby-gemfile`, `ruby-gemfile-lock` | Both `Gemfile` and `Gemfile.lock`; generate the lockfile with `bundle install`. Snyk scans all Bundler groups. Platform-specific package limitations remain. [Ruby](https://docs.snyk.io/supported-languages/supported-languages-list/ruby). |
| Composer | `php-composer`, `php-composer-lock` | `composer.json` plus `composer.lock`; run Composer to generate the lockfile when missing. [PHP](https://docs.snyk.io/supported-languages/supported-languages-list/php). |
| Go modules | `go-mod` | Native CLI uses Go tooling and source imports. SCM can use the complete module graph. CLI omission of test imports is a reference coverage limitation. [Go](https://docs.snyk.io/supported-languages/supported-languages-list/go). |
| Go dep | `go-gopkg-lock`, `go-gopkg-toml` | Snyk scans `Gopkg.lock`; run `dep ensure`. Including the manifest is a build-workflow inference: dep resolves it into the lockfile consumed by Snyk, just as Composer/Bundler generate their lockfiles. [Go](https://docs.snyk.io/supported-languages/supported-languages-list/go). |
| NuGet | `dotnet-packages-config`, `dotnet-csproj`, `dotnet-directory-packages-props`, `dotnet-directory-build` | Restore/build projects to produce `obj/project.assets.json` for CLI scanning. Modern SCM uses the .NET SDK and explicitly documents central package management and `Directory.Build.props`. The detector also covers `Directory.Build.targets`; its coverage is inferred from the same SDK build import path. [NET support](https://docs.snyk.io/supported-languages/supported-languages-list/.net). |
| Paket | `dotnet-paket-dependencies`, `dotnet-paket-lock` | Native CLI support; install/restore before scanning. SCM import is not supported for Paket. [NET support](https://docs.snyk.io/supported-languages/supported-languages-list/.net). |
| CocoaPods | `ios-podfile`, `ios-podfile-lock` | `Podfile` plus `Podfile.lock`; use `pod install` when the lockfile is missing. CLI and SCM supported. [Swift and Objective-C](https://docs.snyk.io/supported-languages/supported-languages-list/swift-and-objective-c). |
| Swift Package Manager | `swift-package`, `swift-package-resolved` | CLI invokes `swift package show-dependencies` from a project with `Package.swift`. `Package.resolved` coverage is inferred through Swift's native resolution, not a standalone Snyk parser. Additional post-processing dependencies are omitted. [Swift and Objective-C](https://docs.snyk.io/supported-languages/supported-languages-list/swift-and-objective-c). |
| Elixir Mix / Hex | `elixir-mix`, `elixir-mix-lock` | Install Elixir and Mix; synchronized `mix.exs` and `mix.lock` required. Umbrella projects supported. Hex can contain Erlang packages, but this does not establish Rebar file support. Git/path dependency limitations concern references. [Elixir](https://docs.snyk.io/supported-languages/supported-languages-list/elixir). |

## Native build integration mappings

These candidates rely on the build tool consuming an auxiliary source rather than Snyk parsing it as an independent entry point. A valid containing project is required.

| Source | Detector IDs | Evidence and inference |
| --- | --- | --- |
| Gradle settings and version catalogs | `java-gradle-settings`, `java-gradle-settings-kts`, `java-gradle-version-catalog` | The Snyk plugin injects a Gradle script to resolve dependencies, so settings and catalog references participate in the native build. Gradle documents automatic loading of `gradle/libs.versions.toml`. Unused catalog entries need not appear in a resolved graph. [Snyk plugin](https://github.com/snyk/snyk-gradle-plugin), [Gradle catalogs](https://docs.gradle.org/current/userguide/version_catalogs.html). |
| sbt dependency definitions | `scala-sbt-dependencies` | The CLI runs sbt with a dependency-graph plugin, so project dependencies defined in `project/Dependencies.scala` can resolve. Snyk explicitly warns that SCM parsing alone does not cover this layout. This inclusion is specific to the native CLI workflow. [Scala](https://docs.snyk.io/supported-languages/supported-languages-list/scala). |

Do not automatically extend this reasoning to build-tool distributions or plugins. Reading a wrapper configuration to launch a tool does not establish that the tool distribution becomes an analyzed dependency.

## Partial, uncertain, and separately supported sources

| Source / detector | Finding and initial preset decision |
| --- | --- |
| Generic `python-pyproject` | Poetry and uv support establish coverage for those projects. The detector also recognizes build-system requirements, generic PEP 621 projects and dependency groups independently of the manager. Snyk's Python CLI docs restrict PEP 621 support to Poetry, while the newer uv release extends the product beyond that statement. Retain this broad detector initially rather than hide unrelated PDM/setuptools/Hatch projects. Splitting by project type would allow precise exclusions. [Python CLI](https://docs.snyk.io/supported-languages/supported-languages-list/python/snyk-cli-for-python), [uv release](https://updates.snyk.io/announcing-native-uv-support-for-the-snyk-cli/). |
| `python-setup-cfg` | The Python plugin's setup path reads `setup.py` declarations; native support for standalone `setup.cfg` is not established. Retain. [Resolver source](https://github.com/snyk/snyk-python-plugin/blob/master/pysrc/pip_resolve.py). |
| `ruby-gemspec` | The CLI detection map explicitly accepts `.gemspec`, but the current user docs only promise Gemfile pairs. Recognition alone is insufficient to prove complete handling. Retain pending plugin-path verification. [Detection source](https://github.com/snyk/cli/blob/master/src/lib/detect.ts), [Ruby](https://docs.snyk.io/supported-languages/supported-languages-list/ruby). |
| `js-npm-shrinkwrap` | Include through installation. Use a compatible npm version such as npm 10, whose installer honors shrinkwrap, then scan the resulting `node_modules` with Snyk when no competing `package-lock.json` is present. This is a native installed-project path, not a verified direct shrinkwrap parser. [npm 10 install](https://docs.npmjs.com/cli/v10/commands/npm-install), [Snyk JavaScript](https://docs.snyk.io/supported-languages/supported-languages-list/javascript). |
| `js-pnpm-workspace` | Snyk explicitly supports `pnpm-workspace.yaml` with root package/lock files and `--all-projects`. The detector also matches `.yml`; that spelling is not established as supported. Retain the broad detector until its selector is narrowed or split, then exclude the `.yaml` rule. [JavaScript workspaces](https://docs.snyk.io/supported-languages/supported-languages-list/javascript#support-for-monorepos-and-workspaces). |
| Bazel `bazel-*` | Snyk documents Bazel v7 integration through the Dep Graph API, with an example manually constructing a Maven graph. This is real integration support, but not a generic parser for every Bazel source. C++ is explicitly outside the Dep Graph endpoint coverage. Keep the broad Bazel detectors enabled until there is a source-to-graph adapter mapping for their selectors. [Snyk for Bazel](https://docs.snyk.io/scan-with-snyk/snyk-open-source/snyk-for-bazel), [manual graph example](https://docs.snyk.io/scan-with-snyk/snyk-open-source/snyk-for-bazel/example-of-snyk-for-bazel). |
| `dotnet-fsproj`, `dotnet-vbproj` | Documentation says Open Source supports C# only, but its legacy SCM section also names VB project files and a likely misspelled F# extension. SDK-generated NuGet assets may be scannable regardless of language. Retain due to contradictory product documentation. [NET support](https://docs.snyk.io/supported-languages/supported-languages-list/.net). |
| `dotnet-packages-lock` | NuGet restoration can consume lockfiles, but the Snyk page does not explicitly establish `packages.lock.json` support and includes an ambiguous warning naming `package-lock.json`. Retain until the lockfile-to-assets route is verified. [NET support](https://docs.snyk.io/supported-languages/supported-languages-list/.net). |
| Dart `dart-pubspec`, `dart-pubspec-lock` | Include as conditional adapter coverage. Snyk documents installing the pub `sbom` package, creating `sbom.yaml`, running `dart pub global run sbom`, then `snyk sbom test --file=sbom-pub.json`. This concrete vendor recipe counts under the shared policy, although Snyk does not parse pub sources itself. Flutter platform dependencies use Gradle/CocoaPods after a Flutter build. [Dart and Flutter](https://docs.snyk.io/supported-languages/supported-languages-list/dart-and-flutter). |
| Rust `rust-cargo`, `rust-cargo-lock`, `rust-cargo-config` | Snyk documents third-party SBOM generation or package API queries, not a native Cargo source analyzer. Do not exclude based only on `pkg:cargo` vulnerability support. [Rust](https://docs.snyk.io/supported-languages/supported-languages-list/rust). |
| C/C++ Conan, vcpkg, CMake, Meson, Autotools | `--unmanaged` fingerprints unpacked dependency source files. That does not establish parsing of the manager's dependency sources. Conan PURL/SBOM support is not `conanfile` or `conan.lock` support. Retain the `cpp-*` detectors. [C/C++](https://docs.snyk.io/supported-languages/supported-languages-list/c-c%2B%2B), [C/C++ guidance](https://docs.snyk.io/supported-languages-package-managers-and-frameworks/c-c%2B%2B/guidance-for-snyk-for-c-c%2B%2B). |

The official [language matrix](https://docs.snyk.io/supported-languages/supported-languages-package-managers-and-frameworks) and [CLI manager registry](https://github.com/snyk/cli/blob/master/src/lib/package-managers.ts) do not establish native support for the other current detector families: Bun, Deno, Bower, import maps, Ant/Ivy, Mill, Rebar, Clojure, Haskell, Conda, PDM, Julia, Perl/Raku, R, Lua, Zig, Nim, OCaml, Crystal, Gleam, Fortran, V, Unity, Pants, Nix, Helm, Ansible, Buf, Homebrew, Jsonnet, Puppet/Chef, editor/game-engine sources, Solidity, JavaScript banners, HTML scripts, or Glue dependency declarations. Keep those rules enabled. This is lack of established coverage, not proof that every possible adapter is impossible.

Also retain auxiliary files without verified analysis: `js-pnp`, `js-npmrc`, `js-yarnrc`, `java-gradle-wrapper`, `scala-sbt-plugins`, `scala-sbt-build-props`, `ruby-appraisal`, `ios-podspec`, `dotnet-paket-references`, `dotnet-tools-manifest`, `go-sum`, `go-work`, and monorepo-tool configuration. A supported parent ecosystem does not by itself establish these files as analyzed sources.

## Candidate preset data

These 43 IDs include conditional native support, the documented Dart adapter, and the build-integration inferences identified above. They exclude the broad/uncertain cases. This is a research input, not activated configuration.

```yaml
snyk:
  - python-requirements
  - python-requirements-dir
  - python-constraints
  - python-poetry-lock
  - python-pipfile
  - python-pipfile-lock
  - python-setup-py
  - python-uv
  - js
  - js-npm-lock
  - js-npm-shrinkwrap
  - js-yarn
  - js-pnpm-lock
  - java
  - java-gradle
  - java-gradle-kts
  - java-gradle-lockfile
  - java-gradle-settings
  - java-gradle-settings-kts
  - java-gradle-version-catalog
  - scala-sbt-build
  - scala-sbt-dependencies
  - ruby-gemfile
  - ruby-gemfile-lock
  - php-composer
  - php-composer-lock
  - go-mod
  - go-gopkg-lock
  - go-gopkg-toml
  - dotnet-packages-config
  - dotnet-csproj
  - dotnet-directory-packages-props
  - dotnet-directory-build
  - dotnet-paket-dependencies
  - dotnet-paket-lock
  - ios-podfile
  - ios-podfile-lock
  - swift-package
  - swift-package-resolved
  - elixir-mix
  - elixir-mix-lock
  - dart-pubspec
  - dart-pubspec-lock
```

Before implementation, review the broad `python-pyproject` decision. Pin upstream code citations to a release commit if code-only evidence is promoted into shipped membership. No authenticated Snyk scans were run for this research.
