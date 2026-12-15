# Dependency coverage

This inventory is derived from `internal/analyze/default_rules.yaml`. It describes the 198 built-in dependency-source detectors using source forms, roles, analyzers, and derived capabilities. Of these, 151 have content analyzers and 47 are selector-only. The YAML file remains the source of truth for selectors and analyzer configuration.

Capabilities are `select`, `recognize`, `assess-presence`, `extract`, `normalize`, and `relate`. Relationship fields are available in the shared model but are only populated when an analyzer has that information.

The `docker-compose` analyzer extracts service images from modern `services` mappings regardless of the obsolete `version` value. Unversioned format 1 files also support top-level service mappings with an `image` field. Top-level Compose metadata and `x-*` extensions are excluded from this fallback. See [Compose service images](docs/dependency-reference.md#compose-service-images) for source groups and extraction limits.

`ruby-gemfile-lock` extracts resolved gems from both `Gemfile.lock` and `Gemfile.next.lock`. Each lockfile is reported at its own path. The analyzer records a platform suffix separately from the gem version and retains the full spec in `raw`.

`py-requirements` reads UTF-8 and BOM-marked UTF-16 in either byte order, including files loaded through `-r` directives.

`helm-chart` reads inline dependencies in `Chart.yaml`. For API v1 charts, it
reads dependencies from a sibling `requirements.yaml` within the scan root.
A chart with a name, version, and a sibling dependency list also supports an
omitted `apiVersion`. Legacy dependencies appear once on `Chart.yaml`.
The sibling remains an Ansible source when it also declares `roles` or
`collections`. API v2 charts keep their inline dependencies.

The `python-compiled-requirements-lock` fallback scans `.lock` files after
the other built-in detectors and all extension rules. It requires supported
pip syntax throughout the file and a registry pin with a pip-compile or
`uv pip compile` header, or a pin carrying a pip SHA-256 hash. The source
uses the existing pip requirements parser.

`python-setup-cfg` reads inline semicolon-separated requirements and indented continuation values. It normalizes supported package names, constraints, extras, and multiline environment markers. It does not expand `file:` directives or interpolation.

`python-uv` and `dotnet-deps-json` report [project identities](docs/dependency-reference.md#project-identities) separately from dependencies. These include versioned uv editable roots, virtual projects, explicit workspace entries and .NET project libraries. An editable root also appears as a path dependency when a resolved edge from another package uniquely selects it.

The Python lockfile analyzers warn with `unsupported-lockfile-version` for explicit unsupported schema versions. They keep readable dependency references and report `present` with `partial` extraction, or `unknown` with `unsupported` extraction when no references remain. Compatibility follows each format:

- `uv.lock` supports schema `version = 1`, as defined in [uv's reader](https://github.com/astral-sh/uv/blob/3632192b759629547739e40e182032d0321f1988/crates/uv-lock/src/lock/mod.rs). The independent `revision` field is [backward compatible](https://docs.astral.sh/uv/concepts/resolution/#lockfile-versioning) and does not trigger a version warning.
- `poetry.lock` supports metadata `lock-version` in major versions 1 and 2, following [Poetry's `>=1,<3` read range](https://github.com/python-poetry/poetry/blob/3e3f1827b91d1c9b11be8fe6a8bcdb59732d2bfe/src/poetry/packages/locker.py).
- `pdm.lock` supports major 4 through minor 6, with any patch version, following [PDM's 4.6.0 compatibility check](https://github.com/pdm-project/pdm/blob/944a6f8fd09d10e149486675584bdafcf86343c3/src/pdm/project/lockfile/pdmlock.py). Both metadata `lock_version` and the top-level `version` accepted by deplens are checked. The top-level field is retained for existing inputs; upstream PDM reads the metadata field. Distinct unsupported declarations each produce a warning.
- `pylock.toml` and named variants support major 1, including newer minor versions, following [PyPA's major/minor rules](https://packaging.python.org/en/latest/specifications/pylock-toml/#lock-version). As an inventory tool, deplens warns rather than aborting on unknown majors and does not validate unknown keys in newer minors.
- `Pipfile.lock` supports integer `_meta.pipfile-spec = 6`, the [Pipenv reference implementation's current spec](https://github.com/pypa/pipenv/blob/98e32ce6dcb84b69379907efdde232df71bcb6b9/pipenv/vendor/plette/lockfiles.py). This field names the file-format spec, not the Pipenv release or a package version; other integers produce a warning.

Existing handling of missing and malformed version metadata is preserved. In particular, the PyPA and Pipfile analyzers continue to ignore malformed metadata they previously ignored. Typed TOML decoding errors still fail extraction. Empty supported PyPA lockfiles still produce no source result.

JavaScript scans also resolve used `package.json` catalog references through the owning pnpm workspace configuration, Yarn `.yarnrc.yml`, or Bun root `package.json`, independently of policy checks. Default and named catalogs enrich the manifest references with normalized targets and catalog provenance. Explicit workspace membership and nested project boundaries constrain ownership. Missing, ambiguous, malformed, or unsupported targets produce partial extraction and diagnostics. The `js-pnpm-workspace` and `js-yarnrc` sources remain identification-only and do not emit unused catalog definitions as dependencies.

When an npm, pnpm, or Bun text lockfile declares an unsupported `lockfileVersion`, the scan reports an `unsupported-lockfile-version` warning. If the analyzer can read dependency references, it keeps them and reports `present` with `partial` extraction. Otherwise, it reports `unknown` presence with `unsupported` extraction.

Deno `deno.lock`, NuGet `packages.lock.json`, Swift `Package.resolved`, Conan
`conan.lock`, Pixi `pixi.lock`, Crystal `shard.lock`, and Buf `buf.lock` use the
same warning and recovery states for an explicit unsupported `version`.
See [lockfile version compatibility](docs/lockfile-version-compatibility.md)
for the supported versions, upstream evidence, and recovery limits.

The `buf` manifest analyzer supports `buf.yaml` versions `v1beta1`, `v1`, and
`v2`. It reads registry references from `deps` and workspace references from
`modules[].path`. Legacy `build.roots` are import paths, not dependencies, as
documented in the [Buf v1beta1 configuration reference](https://buf.build/docs/configuration/v1beta1/buf-yaml/#roots).
Explicit unknown versions retain readable references with an
`unsupported-manifest-version` warning and `present` / `partial` analysis.
When no references can be read, including unfamiliar layouts such as `imports`,
the result is `unknown` / `unsupported` with the same warning.
Missing versions remain unrecognized; malformed YAML or incompatible field
types fail analysis.

The `js-npm-shrinkwrap` analyzer supports legacy `npm-shrinkwrap.json` files without `lockfileVersion`, as well as versions 1, 2, and 3. It also supports Meteor versions 4 and 5 for `npm-shrinkwrap.json` files inside a `.npm` directory with a nested `dependencies` tree and no `packages` map. Legacy files, v1 lockfiles, and these Meteor files include transitive dependencies from that tree, deduplicated by name and version. The `js-npm-lock` analyzer supports explicit versions 1, 2, and 3.

The npm v2/v3 lockfile analyzers also extract non-root local package records outside `node_modules` when they have an explicit `name` and are not targets of installed links. This includes records marked `extraneous`. These references preserve recorded versions and have no root dependency group. They are lockfile evidence, not proof of installation or direct dependency status. Unnamed directory keys and root identity are excluded.

The npm v1 dependency tree extracts exact registry aliases as the target name and selected version. The original alias entry is preserved in `raw`, and `attributes.declared_name` records a differing install name.

For v2 and v3 npm lockfiles, installed entries with `link: true` use the name and version from their `resolved` target in the same `packages` map. Missing targets retain the installed entry's fields. For an unnamed target, an in-scope, regular `package.json` read by the scan can supply the name when its exact version equals the lock version. Otherwise the install name is retained. Differing target names use the existing alias convention in `raw` and `attributes.declared_name`.

The `js-pnpm-lock` analyzer extracts package-store references from `/name/version` keys in v5, `/name@version` keys in v6, and `name@version` keys in v9 and v13. In v5 and v6 it also normalizes registry-qualified keys using their matching package-store name and exact version. Scoped names remain intact. Importer references retain the explicit registry host. Deduplicated store references retain it when all keys agree. Root importer and legacy top-level resolutions separate selected versions from peer context, normalize alias target names while retaining declared names, and classify link/file paths without a selected version. Workspace declarations resolved through links retain workspace origin. Package-store references are deduplicated against normalized root dependency identities.

For pnpm v13, deplens reads direct dependencies from `projects["."]` and resolves catalog entries from `settings.catalogs`. It uses named workspace projects to resolve local links. A lockfile can contain a v9 document for pnpm itself and a v13 document for the application. Deplens reads both.

The `js-bun-lock` analyzer extracts package tuples from Bun text lockfiles with an explicit `lockfileVersion` from 0 through 3. It reads names and selected versions from the first tuple value, including scoped names and nested package keys. Workspace and tarball references retain their locator in the version field. Root workspace declarations supply source groups. Binary `bun.lockb` files are selector-only.

The `js-yarn` analyzer reads Classic numeric header versions 0 and 1, including zero-padded values, and Berry `__metadata.version` schemas 1 through 10. These are lockfile schemas, not Yarn release versions. Other explicit versions produce an `unsupported-lockfile-version` warning. Recoverable references remain `present` with `partial` extraction; without references, presence is `unknown` and extraction is `unsupported`. Missing or null Berry versions retain their existing behavior. See [Yarn lockfile versions](docs/dependency-reference.md#yarn-lockfile-versions) for upstream evidence and compatibility exceptions.

The `java` analyzer reads `pom.xml` and published `*.pom` files. It inventories dependencies, managed dependencies, build plugins, managed plugins, and reporting plugins at the project and profile level. It also reads dependencies declared inside build and managed plugins, and project build extensions. Direct dependencies can take their version from matching project or profile dependency management. Directory scans include dependencies inherited from local parent POMs, record where each was declared, and apply local dependency management and inherited properties. Profile references retain their ID and activation declarations without evaluating profile activity. See [Maven profiles](docs/dependency-reference.md#maven-profiles) for groups, attributes, and property handling.

POMs and their local parents also support Maven's built-in HTML 4 named entities, such as `&ndash;` and `&copy;`. Unknown entity references still produce a parse error.

The `python-pyproject` analyzer extracts named Poetry dependencies from the main table, named groups, and the legacy development table. It also follows explicit setuptools dynamic dependency files within the scan root. Unreadable or unsupported dynamic declarations produce incomplete extraction diagnostics. The `python-setup-py` analyzer extracts inline and locally assigned literal collections and reports unresolved expressions, even when literal extras are readable. See [Python declarations](docs/extraction-notes.md#python-declarations) for supported syntax and limits.

The `go-mod` analyzer records matching module or local directory replacements on the declared requirement.

The `haskell-stack-lock` analyzer extracts resolved Hackage versions from plain package coordinates and coordinates with a SHA-256 digest and size in `stack.yaml.lock`. See [Stack lockfile packages](docs/dependency-reference.md#stack-lockfile-packages) for the output fields.

The `go-sum` analyzer emits one Go reference per distinct module path and version. Archive and `/go.mod` checksum records collapse into the same reference, including versions with only a `/go.mod` record. Module path suffixes and distinct versions remain intact. These references provide integrity evidence, not the selected build list.

The `snapcraft` analyzer reads literal Debian packages in each named part of `snapcraft.yaml`. The source group records the full field path. Entries in `build-packages` have build scope and entries in `stage-packages` have runtime scope. Conditional entries produce an incomplete extraction diagnostic.

| Detector ID | Form | Roles | Analyzer | Capabilities |
| --- | --- | --- | --- | --- |
| `python-requirements` | `requirements` | `declaration, constraint` | `py-requirements` | select, recognize, extract, normalize |
| `python-requirements-dir` | `requirements` | `declaration, constraint` | `py-requirements` | select, recognize, extract, normalize |
| `python-compiled-requirements-lock` | `lockfile` | `resolution, integrity` | `py-requirements` | select, recognize, extract, normalize |
| `python-uv` | `lockfile` | `resolution, integrity` | `uv-lock` | select, recognize, extract, normalize |
| `python-poetry-lock` | `lockfile` | `resolution, integrity` | `poetry-lock` | select, recognize, extract, normalize |
| `python-pipfile-lock` | `lockfile` | `resolution, integrity` | `pipfile-lock` | select, recognize, extract, normalize |
| `python-pdm-lock` | `lockfile` | `resolution, integrity` | `pdm-lock` | select, recognize, extract, normalize |
| `python-pylock` | `lockfile` | `resolution, integrity` | `pylock` | select, recognize, extract, normalize |
| `python-pixi-lock` | `lockfile` | `resolution, integrity` | `pixi-lock` | select, recognize, extract selected PyPI artifacts (schema 7), normalize |
| `python-conda-lock` | `lockfile` | `resolution, integrity` | `yaml` | select, recognize, assess-presence |
| `python-conda-env-alt` | `manifest` | `declaration, constraint` | `conda-environment` | select, recognize, extract, normalize, relate |
| `python-pyproject` | `manifest` | `declaration, constraint` | `python-pyproject` | select, recognize, extract, normalize |
| `python-conda-environment` | `manifest` | `declaration, constraint` | `conda-environment` | select, recognize, extract, normalize, relate |
| `python-pipfile` | `manifest` | `declaration, constraint` | `toml` | select, recognize, extract, normalize |
| `python-setup-py` | `manifest` | `declaration, constraint` | `python` | select, recognize, extract, normalize |
| `python-setup-cfg` | `manifest` | `declaration, constraint` | `ini` | select, recognize, extract, normalize |
| `python-constraints` | `constraint-file` | `constraint` | `py-requirements` | select, recognize, extract, normalize |
| `js` | `manifest` | `declaration, constraint` | `package-json` | select, recognize, extract, normalize, relate |
| `js-bower` | `manifest` | `declaration, constraint` | `bower` | select, recognize, extract, normalize, relate |
| `js-npm-shrinkwrap` | `lockfile` | `resolution, integrity` | `package-lock` | select, recognize, extract, normalize |
| `js-npm-lock` | `lockfile` | `resolution, integrity` | `package-lock` | select, recognize, extract, normalize |
| `js-yarn` | `lockfile` | `resolution, integrity` | `yarn-lock` | select, recognize, extract, normalize |
| `js-pnpm-lock` | `lockfile` | `resolution, integrity` | `pnpm-lock` | select, recognize, extract, normalize |
| `js-bun-lock` | `lockfile` | `resolution, integrity` | `bun-lock` | select, recognize, extract, normalize |
| `js-bun-lockb` | `lockfile` | `resolution, integrity` | — | select |
| `deno-lock` | `lockfile` | `resolution, integrity` | `deno-lock` | select, recognize, extract, normalize, relate |
| `deno-json` | `manifest` | `declaration, constraint` | `deno-json` | select, recognize, assess-presence, extract, normalize, relate |
| `deno-jsonc` | `manifest` | `declaration, constraint` | `deno-jsonc` | select, recognize, assess-presence, extract, normalize, relate |
| `js-pnp` | `vendored-file` | `inventory, resolution` | — | select |
| `js-pnpm-workspace` | `workspace-definition` | `workspace, configuration` | — | select |
| `js-npmrc` | `tool-config` | `configuration` | — | select |
| `js-yarnrc` | `tool-config` | `configuration` | — | select |
| `js-importmap` | `manifest` | `declaration, constraint` | `importmap` | select, recognize, extract, normalize, relate |
| `java` | `manifest` | `declaration, constraint` | `maven-pom` | select, recognize, extract, normalize, relate |
| `java-gradle-lockfile` | `lockfile` | `resolution, integrity` | `gradle-lock` | select, recognize, extract, normalize, relate |
| `java-gradle` | `build-definition` | `declaration, constraint, configuration` | `gradle-build` | select, recognize, extract, normalize, relate |
| `java-gradle-kts` | `build-definition` | `declaration, constraint, configuration` | `gradle-build` | select, recognize, extract, normalize, relate |
| `java-gradle-settings` | `workspace-definition` | `workspace, configuration` | — | select |
| `java-gradle-settings-kts` | `workspace-definition` | `workspace, configuration` | — | select |
| `java-gradle-verification-metadata` | `checksum-file` | `integrity, configuration` | `gradle-verification-metadata` | select, recognize, extract, normalize |
| `java-gradle-version-catalog` | `version-catalog` | `declaration, constraint` | `gradle-version-catalog` | select, recognize, extract, normalize, relate |
| `java-gradle-wrapper` | `tool-config` | `configuration` | — | select |
| `scala-sbt-build` | `build-definition` | `declaration, constraint, configuration` | `scala-sbt-build` | select, recognize, extract, normalize, relate |
| `scala-sbt-plugins` | `build-definition` | `declaration, constraint, configuration` | — | select |
| `scala-sbt-dependencies` | `build-definition` | `declaration, constraint, configuration` | — | select |
| `scala-sbt-build-props` | `tool-config` | `configuration` | — | select |
| `scala-mill` | `build-definition` | `declaration, constraint, configuration` | `scala-mill` | select, recognize, extract, normalize, relate |
| `java-ant-build` | `build-definition` | `declaration, constraint, configuration` | — | select |
| `java-ivy` | `manifest` | `declaration, constraint` | `java-ivy` | select, recognize, extract, normalize, relate |
| `java-ivy-settings` | `tool-config` | `configuration` | — | select |
| `ruby-gemfile` | `manifest` | `declaration, constraint` | `gemfile` | select, recognize, extract, normalize, relate |
| `ruby-gemfile-lock` | `lockfile` | `resolution, integrity` | `gemfile-lock` | select, recognize, extract, normalize, relate |
| `ruby-gemspec` | `manifest` | `declaration, constraint` | `gemspec` | select, recognize, extract, normalize, relate |
| `ruby-appraisal` | `manifest` | `declaration, constraint` | — | select |
| `swift-package` | `manifest` | `declaration, constraint` | `swift-package` | select, recognize, assess-presence, extract, normalize, relate |
| `ios-podfile` | `manifest` | `declaration, constraint` | `ios-podfile` | select, recognize, extract, normalize, relate |
| `ios-cartfile` | `manifest` | `declaration, constraint` | `ios-cartfile` | select, recognize, assess-presence, extract, normalize, relate |
| `ios-podspec` | `manifest` | `declaration, constraint` | `ios-podspec` | select, recognize, extract, normalize, relate |
| `ios-cartfile-resolved` | `lockfile` | `resolution, integrity` | `ios-cartfile-resolved` | select, recognize, assess-presence, extract, normalize, relate |
| `php-composer` | `manifest` | `declaration, constraint` | `composer-manifest` | select, recognize, extract, normalize, relate |
| `php-composer-lock` | `lockfile` | `resolution, integrity` | `composer-lock` | select, recognize, extract, normalize |
| `dart-pubspec` | `manifest` | `declaration, constraint` | `dart-pubspec` | select, recognize, assess-presence, extract, normalize, relate |
| `dart-pubspec-lock` | `lockfile` | `resolution, integrity` | `dart-pubspec-lock` | select, recognize, assess-presence, extract, normalize, relate |
| `erlang-rebar-config` | `manifest` | `declaration, constraint` | `erlang-rebar-config` | select, recognize, extract, normalize, relate |
| `erlang-rebar-lock` | `lockfile` | `resolution, integrity` | `erlang-rebar-lock` | select, recognize, extract, normalize, relate |
| `clojure-deps-edn` | `manifest` | `declaration, constraint` | `clojure-deps-edn` | select, recognize, extract, normalize, relate |
| `clojure-project-clj` | `manifest` | `declaration, constraint` | `clojure-project-clj` | select, recognize, extract, normalize, relate |
| `clojure-boot` | `manifest` | `declaration, constraint` | `clojure-boot` | select, recognize, extract, normalize, relate |
| `haskell-stack` | `manifest` | `declaration, constraint` | `haskell-stack` | select, recognize, extract, normalize, relate |
| `haskell-stack-lock` | `lockfile` | `resolution, integrity` | `haskell-stack-lock` | select, recognize, extract, normalize, relate |
| `haskell-cabal-project` | `manifest` | `declaration, constraint` | — | select |
| `haskell-cabal-project-freeze` | `lockfile` | `resolution, integrity` | `haskell-cabal-project-freeze` | select, recognize, extract, normalize, relate |
| `haskell-cabal` | `manifest` | `declaration, constraint` | `haskell-cabal` | select, recognize, extract, normalize, relate |
| `haskell-package-yaml` | `manifest` | `declaration, constraint` | `haskell-package-yaml` | select, recognize, extract, normalize, relate |
| `dotnet-packages-config` | `manifest` | `declaration, constraint` | `dotnet-packages-config` | select, recognize, extract, normalize, relate |
| `dotnet-packages-lock` | `lockfile` | `resolution, integrity` | `dotnet-packages-lock` | select, recognize, extract, normalize, relate |
| `dotnet-deps-json` | `manifest` | `resolution, inventory` | `dotnet-deps-json` | select, recognize, extract, normalize |
| `dotnet-directory-packages-props` | `version-catalog` | `declaration, constraint` | `dotnet-central-packages` | select, recognize, extract, normalize, relate |
| `dotnet-paket-dependencies` | `requirements` | `declaration, constraint` | `dotnet-paket-dependencies` | select, recognize, extract, normalize, relate |
| `dotnet-paket-lock` | `lockfile` | `resolution, integrity` | `dotnet-paket-lock` | select, recognize, extract, normalize, relate |
| `dotnet-fsproj` | `build-definition` | `declaration, constraint, configuration` | `dotnet-project` | select, recognize, extract, normalize, relate |
| `dotnet-vbproj` | `build-definition` | `declaration, constraint, configuration` | `dotnet-project` | select, recognize, extract, normalize, relate |
| `dotnet-directory-build` | `build-definition` | `declaration, constraint, configuration` | `dotnet-project` | select, recognize, extract, normalize, relate |
| `dotnet-paket-references` | `requirements` | `declaration, constraint` | `dotnet-paket-references` | select, recognize, extract, normalize, relate |
| `dotnet-tools-manifest` | `manifest` | `declaration, constraint` | — | select |
| `go-mod` | `manifest` | `declaration, constraint, resolution` | `go-mod` | select, recognize, extract, normalize |
| `go-sum` | `checksum-file` | `integrity` | `go-sum` | select, recognize, extract, normalize |
| `go-work` | `workspace-definition` | `workspace, configuration` | — | select |
| `go-gopkg-toml` | `manifest` | `declaration, constraint` | `go-gopkg-toml` | select, recognize, extract, normalize, relate |
| `go-glide-yaml` | `manifest` | `declaration, constraint` | `go-glide-yaml` | select, recognize, assess-presence, extract, normalize, relate |
| `go-godep` | `manifest` | `declaration, constraint` | — | select |
| `rust-cargo` | `manifest` | `declaration, constraint` | `cargo-manifest` | select, recognize, extract, normalize, relate |
| `rust-cargo-lock` | `lockfile` | `resolution, integrity` | `cargo-lock` | select, recognize, extract, normalize |
| `rust-cargo-config` | `tool-config` | `configuration` | — | select |
| `go-gopkg-lock` | `lockfile` | `resolution, integrity` | `go-gopkg-lock` | select, recognize, assess-presence, extract, normalize, relate |
| `go-glide-lock` | `lockfile` | `resolution, integrity` | `go-glide-lock` | select, recognize, extract, normalize, relate |
| `dotnet-csproj` | `build-definition` | `declaration, constraint, configuration` | `dotnet-project` | select, recognize, extract, normalize, relate |
| `cpp-conanfile` | `manifest` | `declaration, constraint` | `conanfile` | select, recognize, extract, normalize, relate |
| `cpp-conan-lock` | `lockfile` | `resolution, integrity` | `conan-lock` | select, recognize, extract, normalize, relate |
| `cpp-vcpkg` | `manifest` | `declaration, constraint` | `vcpkg` | select, recognize, extract, normalize, relate |
| `cpp-cmake` | `build-definition` | `declaration, constraint, configuration` | — | select |
| `cpp-conanfile-py` | `manifest` | `declaration, constraint` | `conanfile-py` | select, recognize, extract, normalize, relate |
| `cpp-vcpkg-config` | `tool-config` | `configuration` | `vcpkg-configuration` | select, recognize, extract, normalize, relate |
| `cpp-meson` | `build-definition` | `declaration, constraint, configuration` | `meson` | select, recognize, extract, normalize, relate |
| `cpp-autotools` | `build-definition` | `declaration, constraint, configuration` | — | select |
| `cpp-cmake-modules` | `build-definition` | `declaration, constraint, configuration` | — | select |
| `cpp-meson-wrap` | `build-definition` | `declaration, constraint, configuration` | — | select |
| `swift-package-resolved` | `lockfile` | `resolution, integrity` | `swift-package-resolved` | select, recognize, assess-presence, extract, normalize, relate |
| `ios-podfile-lock` | `lockfile` | `resolution, integrity` | `ios-podfile-lock` | select, recognize, assess-presence, extract, normalize, relate |
| `elixir-mix` | `manifest` | `declaration, constraint` | `elixir-mix` | select, recognize, extract, normalize, relate |
| `elixir-mix-lock` | `lockfile` | `resolution, integrity` | `elixir-mix-lock` | select, recognize, assess-presence, extract, normalize |
| `julia-project` | `manifest` | `declaration, constraint` | `julia-project` | select, recognize, assess-presence, extract, normalize, relate |
| `julia-manifest` | `lockfile` | `resolution, integrity` | `julia-manifest` | select, recognize, assess-presence, extract, normalize |
| `perl-cpanfile` | `manifest` | `declaration, constraint` | `perl-cpanfile` | select, recognize, extract, normalize, relate |
| `perl-cpanfile-snapshot` | `lockfile` | `resolution, integrity` | `perl-cpanfile-snapshot` | select, recognize, assess-presence, extract, normalize, relate |
| `perl-makefile-pl` | `build-definition` | `declaration, constraint, configuration` | `perl-makefile-pl` | select, recognize, assess-presence, extract, normalize, relate |
| `perl-build-pl` | `build-definition` | `declaration, constraint, configuration` | `perl-build-pl` | select, recognize, assess-presence, extract, normalize, relate |
| `perl-meta` | `manifest` | `declaration, constraint` | — | select |
| `perl-dist-ini` | `tool-config` | `configuration` | — | select |
| `raku-meta` | `manifest` | `declaration, constraint` | `raku-meta` | select, recognize, extract, normalize, relate |
| `r-renv-lock` | `lockfile` | `resolution, integrity` | `r-renv-lock` | select, recognize, extract, normalize |
| `r-packrat-lock` | `lockfile` | `resolution, integrity` | — | select |
| `lua-rockspec` | `manifest` | `declaration, constraint` | `lua-rockspec` | select, recognize, extract, normalize, relate |
| `zig-build-zon` | `manifest` | `declaration, constraint` | `zig-build-zon` | select, recognize, extract, normalize, relate |
| `zig-build` | `build-definition` | `declaration, constraint, configuration` | — | select |
| `nim-nimble` | `manifest` | `declaration, constraint` | — | select |
| `ocaml-opam` | `manifest` | `declaration, constraint` | `ocaml-opam` | select, recognize, extract, normalize, relate |
| `ocaml-opam-locked` | `lockfile` | `resolution` | — | select |
| `ocaml-dune-project` | `workspace-definition` | `workspace, configuration` | `ocaml-dune-project` | select, recognize, extract, normalize, relate |
| `ocaml-esy` | `manifest` | `declaration, constraint` | `ocaml-esy` | select, recognize, extract, normalize, relate |
| `crystal-shard` | `manifest` | `declaration, constraint` | `crystal-shard` | select, recognize, assess-presence, extract, normalize, relate |
| `crystal-shard-lock` | `lockfile` | `resolution, integrity` | `crystal-shard-lock` | select, recognize, extract, normalize, relate |
| `gleam` | `manifest` | `declaration, constraint` | `gleam` | select, recognize, assess-presence, extract, normalize, relate |
| `gleam-manifest` | `lockfile` | `resolution, integrity` | — | select |
| `fortran-fpm` | `manifest` | `declaration, constraint` | `fortran-fpm` | select, recognize, extract, normalize, relate |
| `vlang` | `manifest` | `declaration, constraint` | `vlang` | select, recognize, extract, normalize, relate |
| `helm-chart` | `deployment-definition` | `declaration, configuration` | `helm-chart` | select, recognize, extract, normalize, relate |
| `ansible-requirements` | `requirements` | `declaration, constraint` | `yaml` | select, recognize, assess-presence |
| `buf` | `manifest` | `declaration, constraint` | `buf` | select, recognize, extract, normalize, relate |
| `homebrew-brewfile` | `manifest` | `declaration, constraint` | `homebrew-brewfile` | select, recognize, extract, normalize, relate |
| `jsonnet-bundler` | `manifest` | `declaration, constraint` | `jsonnet-bundler` | select, recognize, extract, normalize, relate |
| `terraform-lock` | `lockfile` | `resolution, integrity` | `terraform-lock` | select, recognize, extract, normalize, relate |
| `unity-packages-manifest` | `manifest` | `declaration, constraint` | `json` | select, recognize, assess-presence |
| `unity-packages-lock` | `lockfile` | `resolution, integrity` | — | select |
| `snapcraft` | `build-definition` | `declaration, configuration` | `snapcraft` | select, recognize, extract, normalize, relate |
| `docker-dockerfile` | `deployment-definition` | `declaration, configuration` | `dockerfile` | select, recognize, extract, normalize, relate |
| `docker-compose` | `deployment-definition` | `declaration, configuration` | `docker-compose` | select, recognize, extract, normalize, relate |
| `github-actions-action` | `automation-definition` | `configuration, usage` | `github-actions-action` | select, recognize, extract, normalize, relate |
| `github-actions-workflow` | `automation-definition` | `configuration, usage` | `github-actions-workflow` | select, recognize, extract, normalize, relate |
| `github-actions-lock` | `lockfile` | `resolution, integrity` | `github-actions-lock` | select, recognize, extract, normalize |
| `gitlab-ci` | `automation-definition` | `configuration, usage` | `gitlab-ci` | select, recognize, extract, normalize, relate |
| `gitlab-ci-fragment` | `automation-definition` | `configuration, usage` | `gitlab-ci` | select, recognize, extract, normalize, relate |
| `bazel-workspace` | `workspace-definition` | `workspace, configuration` | — | select |
| `bazel-module` | `manifest` | `declaration, constraint` | — | select |
| `bazel-module-lock` | `lockfile` | `resolution, integrity` | — | select |
| `bazel-build-file` | `build-definition` | `declaration, constraint, configuration` | — | select |
| `bazel-third-party-bzl` | `build-definition` | `declaration, constraint, configuration` | — | select |
| `js-nx` | `tool-config` | `configuration` | — | select |
| `js-lerna` | `tool-config` | `configuration` | — | select |
| `js-rush` | `tool-config` | `configuration` | — | select |
| `rush-common-versions` | `constraint-file` | `constraint` | — | select |
| `js-turbo` | `tool-config` | `configuration` | — | select |
| `pants-config` | `tool-config` | `configuration` | `pants-config` | select, recognize, assess-presence, extract, normalize, relate |
| `pants-jvm-build` | `build-definition` | `declaration, constraint, configuration` | — | select |
| `git-submodules` | `manifest` | `declaration, constraint` | `git-submodules` | select, recognize, extract, normalize, relate |
| `nix-default-shell` | `manifest` | `declaration, constraint` | `nix-default-shell` | select, recognize, extract, normalize, relate |
| `nix-flake` | `manifest` | `declaration, constraint` | `nix-flake` | select, recognize, extract, normalize, relate |
| `nix-flake-lock` | `lockfile` | `resolution, integrity` | `nix-flake-lock` | select, recognize, extract, normalize, relate |
| `helm-chart-lock` | `lockfile` | `resolution, integrity` | `helm-chart-lock` | select, recognize, extract, normalize, relate |
| `homebrew-brewfile-lock` | `lockfile` | `resolution, integrity` | `homebrew-brewfile-lock` | select, recognize, extract, normalize, relate |
| `buf-lock` | `lockfile` | `resolution, integrity` | `buf-lock` | select, recognize, extract, normalize, relate |
| `puppet-puppetfile` | `manifest` | `declaration, constraint` | — | select |
| `chef-berksfile` | `manifest` | `declaration, constraint` | `chef-berksfile` | select, recognize, extract, normalize, relate |
| `chef-berksfile-lock` | `lockfile` | `resolution, integrity` | `chef-berksfile-lock` | select, recognize, extract, normalize, relate |
| `chef-metadata` | `manifest` | `declaration, constraint` | `chef-metadata` | select, recognize, extract, normalize, relate |
| `chef-policyfile` | `manifest` | `declaration, constraint` | `chef-policyfile` | select, recognize, extract, normalize, relate |
| `chef-policyfile-lock` | `lockfile` | `resolution, integrity` | `chef-policyfile-lock` | select, recognize, extract, normalize, relate |
| `jsonnet-lock` | `lockfile` | `resolution, integrity` | `jsonnet-lock` | select, recognize, extract, normalize, relate |
| `emacs-cask` | `manifest` | `declaration, constraint` | `emacs-cask` | select, recognize, extract, normalize, relate |
| `unreal-uproject` | `manifest` | `declaration, constraint` | — | select |
| `unreal-uplugin` | `manifest` | `declaration, constraint` | — | select |
| `godot-plugin-cfg` | `tool-config` | `configuration` | — | select |
| `foundry-toml` | `tool-config` | `configuration` | `foundry-toml` | select, recognize, extract, normalize, relate |
| `foundry-remappings` | `constraint-file` | `constraint` | — | select |
| `soldeer-lock` | `lockfile` | `resolution, integrity` | `soldeer-lock` | select, recognize, extract, normalize, relate |
| `js-banner-block-start` | `source-code` | `usage, inventory` | `banner-regex` | select, recognize, extract, normalize |
| `js-banner-plain-block-start` | `source-code` | `usage, inventory` | `banner-regex` | select, recognize, extract, normalize |
| `js-banner-multiline-preserved` | `source-code` | `usage, inventory` | `banner-regex` | select, recognize, extract, normalize |
| `js-banner-line-comment` | `source-code` | `usage, inventory` | `banner-regex` | select, recognize, extract, normalize |
| `js-banner-version-tagged` | `source-code` | `usage, inventory` | `banner-regex` | select, recognize, extract, normalize |
| `html-external-scripts` | `markup` | `usage` | `html` | select, recognize, extract, normalize |
| `terraform-providers` | `manifest` | `declaration, constraint` | `terraform-providers` | select, recognize, extract, normalize, relate |
| `terraform.aws_glue_job.python` | `source-code` | `usage, inventory` | `terraform-glue-python` | select, recognize, extract, normalize |
| `typescript.cdk.aws_glue_job.python` | `source-code` | `usage, inventory` | `typescript` | select, recognize, extract, normalize |
| `python.cdk.aws_glue_job.python` | `source-code` | `usage, inventory` | `python` | select, recognize, extract, normalize |

Gradle version catalogs normalize simple version strings. Rich version tables retain their fields in `raw` and `attributes` with partial extraction; they do not produce a shared version constraint or VERS.

Deplens reads Maven names and exact versions from the component records in `gradle/verification-metadata.xml`. Each component contributes one reference across its artifacts and checksums. Trust rules apply only to verification configuration.

Gradle builds can have both a project lockfile (`gradle.lockfile`) and a buildscript lockfile (`buildscript-gradle.lockfile`). Deplens extracts dependencies from both and lists each local lockfile on the build definition. It skips the `empty=` entry, which lists configurations with no locked dependencies.

Deplens recognizes legacy `Cargo.lock` files without a top-level `version` when at least one `[[package]]` entry has a name and a version.

Cargo lockfiles support explicit versions 3 and 4, matching the [stable Cargo reader](https://github.com/rust-lang/cargo/blob/366e562c2b856ae6f1b31aeb3068438f2bc0cf37/src/resolver/encode.rs#L145-L165). Cargo's legacy V1/V2 encodings omit the version field; explicit `version = 1` or `version = 2` is unsupported. Version 5 remains experimental.

Nix `flake.lock` supports versions 5, 6, and 7, matching the [Nix reader](https://github.com/NixOS/nix/blob/bda79ed5f29e7cf96393f2b05bf6d6b17ab97fe1/src/libflake/lockfile.cc#L122-L168). Extraction remains limited to GitHub inputs with `owner`, `repo`, and `rev` in `locked`. Version 5 inputs that keep their revision only in the separate `info` object still produce an incomplete-extraction diagnostic; this change does not add `info` recovery.

Other explicit integer versions in either format produce an `unsupported-lockfile-version` warning. Trustworthy references remain visible with `present` presence and `partial` extraction. With no references, the source reports `unknown` presence and `unsupported` extraction, even if an unsupported Nix lockfile lacks the known `root` and `nodes` layout. Missing or null Nix versions remain unrecognized. TOML has no null value; Cargo `version = null` and malformed version fields still fail parsing.

The `julia-manifest` analyzer extracts package names, optional selected versions,
and UUIDs from legacy `[[Package]]` and modern `[[deps.Package]]` records.
Scalar manifest metadata, ordinary tables, and array records without a package
UUID do not produce dependency references. It does not infer origin, scope,
or direct versus transitive relationships.

Julia, Rebar, and Jsonnet lockfiles report `unsupported-lockfile-version` for
explicit unsupported versions. Recovered references remain visible with
`present` presence and `partial` extraction. Without usable references, the
source reports `unknown` presence and `unsupported` extraction.

- Julia accepts `manifest_format` strings with major version 1 or 2, including
  newer 2.x versions, as [Pkg's reader does](https://github.com/JuliaLang/Pkg.jl/blob/9b2dc8e5eb2c6c6f9a934f95c67887d0ad6a21dc/src/manifest.jl).
  Version syntax follows [Julia's `VersionNumber`](https://github.com/JuliaLang/julia/blob/8f0cfa8fcadee72312c55013b0ab094c80936b13/base/version.jl).
  Missing format metadata preserves legacy `[[Package]]` extraction.
  Non-string or malformed version metadata retains its previous behavior.
- Rebar accepts an unversioned list and string tags `1.1.0` and `1.2.0`, matching
  [Rebar's supported versions](https://github.com/erlang/rebar3/blob/4990da474ff7e3ed822aa9b90e696dfd6616aac2/apps/rebar/src/rebar.hrl).
  Other string tags warn, as [Rebar's reader does](https://github.com/erlang/rebar3/blob/4990da474ff7e3ed822aa9b90e696dfd6616aac2/apps/rebar/src/rebar_config.erl).
  Atom tags and unrecognized tuple shapes retain their previous behavior.
- Jsonnet accepts integer versions 0 and 1, matching
  [jsonnet-bundler's reader](https://github.com/jsonnet-bundler/jsonnet-bundler/blob/1ed9abf9464091454c4a4248e7cb2380b60fb074/pkg/jsonnetfile/jsonnetfile.go).
  Missing and null versions retain legacy extraction. Version metadata with an
  invalid type or integer representation remains ignored. Dependency arrays
  still use the existing Git reference extraction.

Malformed TOML, Erlang, and JSON syntax still produces a parse error.
