# Socket SCA dependency source coverage

Preserved from issue #136. References to candidate data and pre-implementation follow-up describe the original research, not additional setup required by deplens. The listed memberships have since shipped as the `socket` preset; see [Coverage presets](../coverage-presets.md).

Research date: 2026-09-17. Implementation input for the proposed `socket` preset; no exclusions are active yet. Apply the shared coverage definition. IDs below come from `internal/analyze/default_rules.yaml`.

## Scope and findings

Count source formats that Socket can analyze with documented setup, including its local build adapters. This is source coverage, not a promise that every reference will appear in a particular scan. The candidate list includes conditional and experimental support, with conditions below.

Socket's GitHub integration reads selected dependency sources. CLI users can generate dependency graphs locally before uploading them. These are different execution paths, so using the preset assumes the customer performs the necessary setup. [GitHub installation](https://docs.socket.dev/docs/socket-for-github-installation), [manifest generation](https://docs.socket.dev/docs/socket-manifest).

## Confirmed source mappings

"Direct" means documented dependency-source parsing. "Adapter" means a documented build or package-manager workflow. Companion configuration files are not automatically covered merely because their language is supported.

| Dependency sources | Exact detector IDs | Path and conditions |
| --- | --- | --- |
| npm, Yarn, pnpm, Bun sources | `js`, `js-npm-lock`, `js-npm-shrinkwrap`, `js-yarn`, `js-pnpm-lock`, `js-bun-lock`, `js-bun-lockb` | Direct. Bun is public beta. [File detection](https://docs.socket.dev/docs/manifest-file-detection-in-socket). |
| pnpm workspace and Rush | `js-pnpm-workspace`, `js-rush` | Workspace support is documented; the collection list explicitly names both `.yaml` and `.yml` for pnpm workspaces. [Ecosystem support](https://docs.socket.dev/docs/language-support), [collected files](https://docs.socket.dev/docs/permissions). |
| Python lockfiles and project metadata | `python-uv`, `python-poetry-lock`, `python-pipfile-lock`, `python-pipfile`, `python-pyproject`, `python-setup-py` | Direct. [File detection](https://docs.socket.dev/docs/manifest-file-detection-in-socket). |
| Text files in requirements directories | `python-requirements-dir` | Explicit directory pattern. [File detection](https://docs.socket.dev/docs/manifest-file-detection-in-socket). |
| Maven | `java` | Direct `pom.xml` parsing. [Manifest generation](https://docs.socket.dev/docs/socket-manifest). |
| Gradle Groovy/Kotlin builds | `java-gradle`, `java-gradle-kts` | Adapter, using the actual Gradle build. [Gradle setup](https://docs.socket.dev/docs/gradle-setup-instructions-for-java-kotlin-and-scala). |
| Gradle resolution and catalog | `java-gradle-lockfile`, `java-gradle-version-catalog` | Direct; catalog declarations do not prove actual use. [Gradle setup](https://docs.socket.dev/docs/gradle-setup-instructions-for-java-kotlin-and-scala). |
| sbt | `scala-sbt-build` | Adapter invoking sbt. [Scala setup](https://docs.socket.dev/docs/scala-setup-instructions). |
| Gradle settings and sbt dependency definitions | `java-gradle-settings`, `java-gradle-settings-kts`, `scala-sbt-dependencies` | Conditional inference: the adapters execute the native build, so definitions used by that build contribute to its resolved project graph. This does not claim analysis of tool/plugin distributions. [Gradle setup](https://docs.socket.dev/docs/gradle-setup-instructions-for-java-kotlin-and-scala), [Scala setup](https://docs.socket.dev/docs/scala-setup-instructions). |
| Ruby | `ruby-gemfile-lock` | Direct. [Ruby support announcement](https://socket.dev/blog/rubygems-ecosystem-support-now-generally-available). |
| Ruby declarations | `ruby-gemfile`, `ruby-gemspec` | Adapter required for dependable coverage; generate CycloneDX using the vendor-recommended Ruby integration. [Ruby guidance](https://socket.dev/blog/rubygems-ecosystem-support-now-generally-available), [generator](https://github.com/CycloneDX/cyclonedx-ruby-gem). |
| NuGet projects and package lists | `dotnet-csproj`, `dotnet-fsproj`, `dotnet-vbproj`, `dotnet-packages-config`, `dotnet-packages-lock` | Direct. [File detection](https://docs.socket.dev/docs/manifest-file-detection-in-socket). |
| Go modules | `go-mod`, `go-sum` | Direct. [File detection](https://docs.socket.dev/docs/manifest-file-detection-in-socket). |
| Cargo | `rust-cargo`, `rust-cargo-lock` | Direct. [File detection](https://docs.socket.dev/docs/manifest-file-detection-in-socket). |
| Composer | `php-composer`, `php-composer-lock` | Direct. [File detection](https://docs.socket.dev/docs/manifest-file-detection-in-socket). |
| GitHub workflows and action definitions | `github-actions-workflow`, `github-actions-action` | Experimental, requires feature access. Direct and transitive composite-action dependencies count. [Actions announcement](https://socket.dev/blog/introducing-github-actions-scanning-support), [collected files](https://docs.socket.dev/docs/permissions). |

Socket documents npm 6-11, Yarn 1-3, and pnpm 5-11. Yarn/pnpm protocols have limitations; Yarn Plug'n'Play is planned. Poetry optional dependencies have documented limitations. These are reference-coverage restrictions on supported formats, not reasons to remove those formats from this list. [Ecosystem support](https://docs.socket.dev/docs/language-support).

## Required workflows

Gradle projects can run `socket manifest gradle .`, then `socket scan create .`. This resolves dependencies locally, so CI needs a working build environment and dependency access. Multiple independent builds need `socket manifest dynamic-sbom-inference .`. A committed lockfile is another supported path. Catalog-only scanning includes declared but unused entries and misses dependencies declared outside the catalog. [Gradle setup](https://docs.socket.dev/docs/gradle-setup-instructions-for-java-kotlin-and-scala).

sbt projects use `socket manifest scala .`, then scan the generated output. The adapter invokes sbt; its options allow selecting the binary, input/output directories, and passing sbt arguments. A source-only GitHub scan should not be assumed equivalent. [Scala setup](https://docs.socket.dev/docs/scala-setup-instructions).

Ruby's documented alternative is the CycloneDX Ruby generator. Install `cyclonedx-ruby`, run it against the resolved Ruby project, and commit or upload the resulting supported SBOM. This is a specific vendor-recommended workflow for Gemfile/gemspec projects, rather than an inference from generic SBOM import. [Ruby guidance](https://socket.dev/blog/rubygems-ecosystem-support-now-generally-available), [generator usage](https://github.com/CycloneDX/cyclonedx-ruby-gem).

Socket also exposes `socket manifest cdxgen`. Its default lifecycle is pre-build; a build-dependent workflow needs `--lifecycle build`. The existence of this generic command alone does not establish complete native coverage of every cdxgen input. [Socket cdxgen](https://docs.socket.dev/docs/socket-cdxgen).

## Partial, separate, or unverified mappings

| Sources / detector IDs | Finding and preset decision |
| --- | --- |
| `python-requirements` | Standard requirements text and variants are supported. However, deplens also matches `.in` and a broader filename regex. Full selector coverage is unverified, so retain this detector. `python-requirements-dir` is independently confirmed. [Collected files](https://docs.socket.dev/docs/permissions). |
| `python-pdm-lock`, `python-setup-cfg`, `python-constraints` | Do not infer these from Python support. PDM is documented through pyproject/pylock, not `pdm.lock`. No matching direct support was established for the other two. [Ecosystem support](https://docs.socket.dev/docs/language-support). |
| `python-conda-environment`, `python-conda-env-alt`, `python-conda-lock` | Conda has a native manifest-generation command and an environment-export recipe. Coverage is limited to packages also published on PyPI. Alternate filenames and conda-lock parsing remain unverified. Retain these detectors. [Manifest generation](https://docs.socket.dev/docs/socket-manifest), [Anaconda setup](https://docs.socket.dev/docs/anaconda-setup-instructions). |
| `java-gradle-wrapper`, `scala-sbt-build-props`, `scala-sbt-plugins` | Executing a native build does not establish analysis of build plugins or tool distributions. Keep outside the first list pending adapter verification. [Gradle setup](https://docs.socket.dev/docs/gradle-setup-instructions-for-java-kotlin-and-scala), [Scala setup](https://docs.socket.dev/docs/scala-setup-instructions). |
| `java-ivy`, `clojure-project-clj` | Socket collects the files, but collection alone does not prove dependency extraction. Retain pending parser evidence. [Collected files](https://docs.socket.dev/docs/permissions). |
| `dotnet-directory-packages-props`, `dotnet-directory-build` | Socket collects `*.props` and `*.targets`. Its broad MSBuild support claim suggests these configuration inputs work, but exact central-package and imported-target behavior was not established. Keep outside the confirmed list, consistently with Ivy's collection-only evidence. [Collected files](https://docs.socket.dev/docs/permissions). |
| `bazel-workspace`, `bazel-module`, `bazel-module-lock`, `bazel-build-file`, `bazel-third-party-bzl` | Native Bazel adapter covers Maven and PyPI. These detectors cover broader Bazel sources and dependency ecosystems. Do not exclude whole detectors. [Manifest generation](https://docs.socket.dev/docs/socket-manifest). |
| `swift-package`, `swift-package-resolved` | Exact inputs are documented, but the ecosystem table puts Swift CVE support behind Socket Basics. Keep separate from the initial SCA preset until that product boundary is deliberately included. [File detection](https://docs.socket.dev/docs/manifest-file-detection-in-socket), [ecosystem support](https://docs.socket.dev/docs/language-support). |
| `cpp-conanfile`, `cpp-conanfile-py`, `cpp-conan-lock`; `julia-project`, `julia-manifest`; `dart-pubspec`, `dart-pubspec-lock`; `elixir-mix`, `elixir-mix-lock`; `erlang-rebar-config`, `erlang-rebar-lock` | Socket Basics advertises Conan, Julia Pkg, Pub, and Hex CVE support. Exact source mappings are not documented in the reviewed SCA pages. These are candidates for separate Basics research, not verified SCA exclusions. [Ecosystem support](https://docs.socket.dev/docs/language-support). |
| `docker-dockerfile`, `docker-compose` | Basics has container scanning. That does not establish SCA source coverage of arbitrary Dockerfile commands or Compose references. [Basics product description](https://socket.dev/blog/socket-basics). |

Socket Basics is a separate scanning suite with its own execution and configuration. Its current repository describes bundled Trivy and other scanners. Do not copy all upstream scanner capabilities into the Socket SCA preset without verifying Socket's actual invocation and supported inputs. [Basics repository](https://github.com/SocketDev/socket-basics), [Basics API](https://docs.socket.dev/reference/getsocketbasicsconfig).

The remaining deplens ecosystems and source families have no established mapping in this research: Deno/Bower/import maps, legacy Go managers, Paket, CocoaPods/Carthage, Mill/Ant, other C/C++ managers, Clojure deps/Boot, Haskell, Perl/Raku/R, Lua/Zig/Nim/OCaml/Crystal/Gleam/Fortran/V, infrastructure/package orchestration, game engines, Solidity, vendored JavaScript banners, HTML scripts, and AWS Glue declarations. Absence from this report means unverified, not a claim that support is impossible. CocoaPods is explicitly planned in the [ecosystem table](https://docs.socket.dev/docs/language-support).

## Candidate preset data

The following list contains confirmed source-format mappings, the labeled native-resolver inferences for settings/dependency definitions, documented Ruby and JVM adapters, and experimental GitHub Actions. It excludes unresolved selector and product-boundary cases above. These are research data, not a new configuration schema.

```yaml
socket:
  - python-requirements-dir
  - python-uv
  - python-poetry-lock
  - python-pipfile-lock
  - python-pyproject
  - python-pipfile
  - python-setup-py
  - js
  - js-npm-shrinkwrap
  - js-npm-lock
  - js-yarn
  - js-pnpm-lock
  - js-bun-lock
  - js-bun-lockb
  - js-pnpm-workspace
  - js-rush
  - java
  - java-gradle-lockfile
  - java-gradle
  - java-gradle-kts
  - java-gradle-settings
  - java-gradle-settings-kts
  - java-gradle-version-catalog
  - scala-sbt-build
  - scala-sbt-dependencies
  - ruby-gemfile
  - ruby-gemfile-lock
  - ruby-gemspec
  - php-composer
  - php-composer-lock
  - dotnet-packages-config
  - dotnet-packages-lock
  - dotnet-fsproj
  - dotnet-vbproj
  - dotnet-csproj
  - go-mod
  - go-sum
  - rust-cargo
  - rust-cargo-lock
  - github-actions-action
  - github-actions-workflow
```

Before implementation, capture the authenticated supported-files response for a representative Socket organization if credentials are available. It exposes actual accepted filename patterns and can settle the requirements-selector question. This research used public sources and did not call an authenticated customer API. [Supported-files API](https://docs.socket.dev/reference/getsupportedfiles).
