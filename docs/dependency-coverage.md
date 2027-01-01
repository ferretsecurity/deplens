# Dependency coverage

deplens reports only the files that a built-in detector matches, and skips all other files without a message.
The [built-in detectors](#built-in-detectors) table lists every detector and how much deplens gets from the files it matches.
To report a file that no detector matches, see [Report a file that deplens skips](custom-rules.md#report-a-file-that-deplens-skips).
For where detection fits in a scan, see [How a scan works](how-a-scan-works.md#detect-dependency-sources).

## Check which detector reports your file

Prerequisites:

- deplens is installed. See [Install](../README.md#install).
- `jq` is installed.

To check your repository:

1. List each dependency source with the detector that reported it:

   ```shell
   deplens --json . | jq -r '.sources[] | "\(.path)  \(.detector)"'
   ```

   Example output:

   ```plaintext
   Dockerfile  docker-dockerfile
   package.json  js
   ```

1. Find the detector ID in the [built-in detectors](#built-in-detectors) table to see what deplens gets from the file.

If your file is not in the output, no detector matches it, or no detector recognizes its content.
To see which file names or paths a detector matches, read its `filename-regex` or `path-glob` in [`default_rules.yaml`](../internal/analyze/default_rules.yaml).

For names such as `DockerfileBuilder`, `Containerfile2`, and `ci.Containerfile`, deplens requires a build stage that starts with `FROM`.
It skips matching Go files that declare a package, even when they contain Dockerfile examples.

## Files that deplens does not read

deplens skips these folders at any depth below the scan root: `.git`, `node_modules`, `.venv`, `venv`, `vendor`, `.tox`, `.mypy_cache`, and `.pytest_cache`.

To choose the folders yourself, pass `--ignore` with a comma-separated list of folder names:

```shell
deplens --ignore .git,node_modules,build .
```

The list replaces the defaults.
In this example, deplens skips `build` but reads `.venv` again. Example output, trimmed:

```plaintext
.venv/lib/package.json [manifest · 1 dependency]
app/package.json [manifest · 1 dependency]
```

To keep a default, repeat it in the list.
`--ignore` matches folder names, not paths. For example, `--ignore sub/foo` skips nothing.

deplens reads regular files, and symbolic links to regular files.
It reads a file only when the real location of the file is inside the scanned folder.
This rule applies to symbolic links and to `-r` includes in requirements files.
A link that a detector matches, or a file that a `-r` line includes, can be a full-path link that ends inside the scanned folder.
A refused file gives `source-read-failed`, and a refused include gives `included-requirement-unreadable`.
For what to do, see [Diagnostic codes](json-output.md#diagnostic-codes).

- It skips named pipes, sockets, and devices, and symbolic links to them.
- It does not enter a symbolic link to a directory, but it can still find the files in that directory. See [Linked folders](#linked-folders). The scanned folder itself can be a link.
- It reports a symbolic link to a regular file at the path of the link.
- A broken symbolic link that a detector matches gives a `source-read-failed` error when deplens reads the file.
  A detector without an analyzer does not read the file, so a broken or refused link shows as `identified only`.
  The exceptions are `.yarnrc.yml` and `pnpm-workspace.yaml`, which deplens reads for checks.
- A `CODEOWNERS` file must be a regular file. A symbolic link gives `codeowners-read-failed` in the `dependency-source-codeowners-missing` check.
  A folder that holds it, such as `.github`, can be a link to a folder inside the scanned folder.
  deplens reads it even in a skipped folder, for example with `--ignore docs`.

deplens also does not read a file whose real location is in a skipped folder, when another file leads to it.
The message then says `file is in a skipped folder`.
This rule applies to:

- symbolic links
- `-r` includes in requirements files
- Gradle version catalogs, Helm `requirements.yaml` files, and `pyproject.toml` file lists
- Skaffold modules, which deplens leaves out without this message
- Maven parent POMs, which give an `unavailable local parent` warning instead

To read such a file in `vendor`, pass `--ignore` with a list that does not name `vendor`.

### Linked folders

A linked folder is a symbolic link to a directory.
deplens lists the files in each real folder once, and does not list them again through a link.
So a loop of links cannot make a scan endless, and a linked folder does not cause duplicates.
deplens finds the files behind a link at their real paths, when they are in the scanned folder and not in a skipped folder.

Some detectors select a file by its folder names, with a `path-glob`, for example `.github/workflows/`.
For these detectors, deplens also tries the path through the link. For example, with the link `.github -> ci/github`:

1. deplens finds `ci/github/workflows/build.yml`. No detector reports it, because the path does not contain `.github`.
1. deplens replaces `ci/github` with `.github`, and tries these detectors with `.github/workflows/build.yml`.
1. A detector matches. deplens reports `ci/github/workflows/build.yml`, and shows `.github/workflows/build.yml` as the [link path](human-output.md#source-entries).

A link such as `lib -> shared/lib` needs no second try for `requirements.txt`, because its detector uses only the file name.
When several link paths match, deplens uses the first one in alphabetical order that gives a source.

Linked folders have these limits:

- deplens does not use a link that leads outside the scanned folder or into a skipped folder.
- deplens does not use a link that has the name of a skipped folder, or a `\` in its path.
- deplens does not find a file that needs two linked folders in one path.
- When `.github` is a link, deplens finds the workflows, but not the tool versions that [local actions](formats/containers-and-ci.md#github-actions) forward.

## Capabilities

The Capabilities column of the table says how much deplens gets from the files that a detector matches.

| Capability | What deplens does | What you see |
| --- | --- | --- |
| `select` | Picks files by name or path. Every detector selects. A detector that only selects does not read the file. | `identified only` in the report |
| `recognize` | Reads the file and confirms that it is this kind of source. When it is not, the next detector in rule order can match the file. | Nothing extra |
| `assess-presence` | Tells whether the file has dependency references, without listing them. | `references present, not extracted` or `no dependency references` |
| `extract` | Lists the dependency references. | `<n> dependencies`, and the list |
| `normalize` | Splits each reference into fields beyond its raw text, for example `name` and `version`. | The fields in [JSON output](dependency-reference.md) |
| `relate` | Sets how each dependency relates to the project, for example `direct`, when the file shows it. | The `relationship` field in JSON output |

In a custom rule, the `exists`, `exists-any`, and `table-exists-any` analyzer keys assess presence. See [Analyzer types](analyzer-types.md).
For what deplens reads from each file, see the [file format pages](README.md#check-what-deplens-reads-from-your-files).

## Built-in detectors

Rows are grouped by ecosystem, and most detector IDs start with it, for example `python-` or `js-`. Detectors run in the order of `default_rules.yaml`, not the order of this table.
The Capabilities column is written by hand from what each analyzer does.
`unity-packages-manifest` and `unity-packages-lock` find `Packages/manifest.json` and `Packages/packages-lock.json` only at the top of the scanned folder.
To report them, scan the Unity project folder itself.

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
| `python-pixi` | `manifest` | `declaration, constraint` | `pixi-manifest` | select, recognize, extract, normalize |
| `python-pixi-lock` | `lockfile` | `resolution, integrity` | `pixi-lock` | select, recognize, extract selected PyPI artifacts (schema 7), normalize |
| `python-conda-lock` | `lockfile` | `resolution, integrity` | `yaml` | select, recognize, assess-presence |
| `python-conda-env-alt` | `manifest` | `declaration, constraint` | `conda-environment` | select, recognize, extract, normalize, relate |
| `asdf-tools` | `tool-config` | `configuration, constraint` | `asdf-tools` | select, recognize, extract, normalize |
| `mise-lock` | `lockfile` | `resolution` | `mise-lock` | select, recognize, extract, normalize |
| `mise-tools` | `tool-config` | `configuration, constraint` | `mise-tools` | select, recognize, extract, normalize |
| `mise-config` | `tool-config` | `configuration, constraint` | `mise-tools` | select, recognize, extract, normalize |
| `mise-dot-config` | `tool-config` | `configuration, constraint` | `mise-tools` | select, recognize, extract, normalize |
| `tool-version-file` | `tool-config` | `configuration, constraint` | `tool-version-file` | select, recognize, extract, normalize |
| `python-version` | `tool-config` | `configuration, constraint` | `python-version` | select, recognize, extract, normalize |
| `python-pyproject` | `manifest` | `declaration, constraint` | `python-pyproject` | select, recognize, extract, normalize |
| `python-conda-environment` | `manifest` | `declaration, constraint` | `conda-environment` | select, recognize, extract, normalize, relate |
| `python-pipfile` | `manifest` | `declaration, constraint` | `pipfile` | select, recognize, extract, normalize |
| `python-setup-py` | `manifest` | `declaration, constraint` | `python` | select, recognize, extract, normalize |
| `python-setup-cfg` | `manifest` | `declaration, constraint` | `ini` | select, recognize, extract, normalize |
| `python-constraints` | `constraint-file` | `constraint` | `py-requirements` | select, recognize, extract, normalize |
| `meteor-package` | `manifest` | `declaration, constraint` | `meteor-package` | select, recognize, extract, normalize |
| `js` | `manifest` | `declaration, constraint` | `package-json` | select, recognize, extract, normalize, relate |
| `js-bower` | `manifest` | `declaration, constraint` | `bower` | select, recognize, extract, normalize, relate |
| `js-npm-shrinkwrap` | `lockfile` | `resolution, integrity` | `package-lock` | select, recognize, extract, normalize |
| `js-npm-lock` | `lockfile` | `resolution, integrity` | `package-lock` | select, recognize, extract, normalize |
| `js-yarn` | `lockfile` | `resolution, integrity` | `yarn-lock` | select, recognize, extract, normalize |
| `js-pnpm-lock` | `lockfile` | `resolution, integrity` | `pnpm-lock` | select, recognize, extract, normalize |
| `js-bun-lock` | `lockfile` | `resolution, integrity` | `bun-lock` | select, recognize, extract, normalize |
| `js-bun-lockb` | `lockfile` | `resolution, integrity` | none | select |
| `deno-lock` | `lockfile` | `resolution, integrity` | `deno-lock` | select, recognize, extract, normalize, relate |
| `deno-json` | `manifest` | `declaration, constraint` | `deno-json` | select, recognize, extract, normalize, relate |
| `deno-jsonc` | `manifest` | `declaration, constraint` | `deno-jsonc` | select, recognize, extract, normalize, relate |
| `js-pnp` | `vendored-file` | `inventory, resolution` | none | select |
| `js-pnpm-workspace` | `workspace-definition` | `workspace, configuration` | `pnpm-workspace` | select, recognize, extract, normalize, relate |
| `js-npmrc` | `tool-config` | `configuration` | none | select |
| `js-yarnrc` | `tool-config` | `configuration` | none | select |
| `js-importmap` | `manifest` | `declaration, constraint` | `importmap` | select, recognize, extract, normalize, relate |
| `java` | `manifest` | `declaration, constraint` | `maven-pom` | select, recognize, extract, normalize, relate |
| `java-gradle-lockfile` | `lockfile` | `resolution, integrity` | `gradle-lock` | select, recognize, extract, normalize, relate |
| `java-gradle` | `build-definition` | `declaration, constraint, configuration` | `gradle-build` | select, recognize, extract, normalize, relate |
| `java-gradle-kts` | `build-definition` | `declaration, constraint, configuration` | `gradle-build` | select, recognize, extract, normalize, relate |
| `java-gradle-settings` | `workspace-definition` | `workspace, configuration` | none | select |
| `java-gradle-settings-kts` | `workspace-definition` | `workspace, configuration` | none | select |
| `java-gradle-verification-metadata` | `checksum-file` | `integrity, configuration` | `gradle-verification-metadata` | select, recognize, extract, normalize |
| `java-gradle-version-catalog` | `version-catalog` | `declaration, constraint` | `gradle-version-catalog` | select, recognize, extract, normalize, relate |
| `java-gradle-wrapper` | `tool-config` | `configuration` | `gradle-wrapper` | select, recognize, extract, normalize |
| `java-maven-extensions` | `manifest` | `declaration, constraint` | `maven-extensions` | select, recognize, extract, normalize |
| `scalafmt` | `tool-config` | `configuration, constraint` | `scalafmt` | select, recognize, extract, normalize, relate |
| `scala-sbt-build` | `build-definition` | `declaration, constraint, configuration` | `scala-sbt-build` | select, recognize, extract, normalize, relate |
| `scala-sbt-plugins` | `build-definition` | `declaration, constraint, configuration` | `scala-sbt-plugins` | select, recognize, extract, normalize, relate |
| `scala-sbt-dependencies` | `build-definition` | `declaration, constraint, configuration` | none | select |
| `scala-sbt-build-props` | `tool-config` | `configuration` | none | select |
| `scala-mill` | `build-definition` | `declaration, constraint, configuration` | `scala-mill` | select, recognize, extract, normalize, relate |
| `java-ant-build` | `build-definition` | `declaration, constraint, configuration` | `java-ant` | select, recognize, extract, normalize, relate |
| `java-ivy` | `manifest` | `declaration, constraint` | `java-ivy` | select, recognize, extract, normalize, relate |
| `java-ivy-settings` | `tool-config` | `configuration` | none | select |
| `ruby-gemfile` | `manifest` | `declaration, constraint` | `gemfile` | select, recognize, extract, normalize, relate |
| `ruby-gemfile-lock` | `lockfile` | `resolution, integrity` | `gemfile-lock` | select, recognize, extract, normalize, relate |
| `ruby-gemspec` | `manifest` | `declaration, constraint` | `gemspec` | select, recognize, extract, normalize, relate |
| `ruby-appraisal` | `manifest` | `declaration, constraint` | none | select |
| `unity-editor` | `tool-config` | `configuration, constraint` | `unity-editor` | select, recognize, extract, normalize, relate |
| `fvm` | `tool-config` | `configuration, constraint` | `fvm` | select, recognize, extract, normalize, relate |
| `xcodegen` | `manifest` | `declaration, constraint` | `xcodegen` | select, recognize, extract, normalize, relate |
| `swift-package` | `manifest` | `declaration, constraint` | `swift-package` | select, recognize, extract, normalize, relate |
| `ios-podfile` | `manifest` | `declaration, constraint` | `ios-podfile` | select, recognize, extract, normalize, relate |
| `ios-cartfile` | `manifest` | `declaration, constraint` | `ios-cartfile` | select, recognize, extract, normalize, relate |
| `ios-podspec` | `manifest` | `declaration, constraint` | `ios-podspec` | select, recognize, extract, normalize, relate |
| `ios-cartfile-resolved` | `lockfile` | `resolution, integrity` | `ios-cartfile-resolved` | select, recognize, extract, normalize, relate |
| `php-composer` | `manifest` | `declaration, constraint` | `composer-manifest` | select, recognize, extract, normalize, relate |
| `php-composer-lock` | `lockfile` | `resolution, integrity` | `composer-lock` | select, recognize, extract, normalize |
| `dart-pubspec` | `manifest` | `declaration, constraint` | `dart-pubspec` | select, recognize, extract, normalize, relate |
| `dart-pubspec-lock` | `lockfile` | `resolution, integrity` | `dart-pubspec-lock` | select, recognize, extract, normalize, relate |
| `erlang-rebar-config` | `manifest` | `declaration, constraint` | `erlang-rebar-config` | select, recognize, extract, normalize, relate |
| `erlang-rebar-lock` | `lockfile` | `resolution, integrity` | `erlang-rebar-lock` | select, recognize, extract, normalize, relate |
| `clojure-deps-edn` | `manifest` | `declaration, constraint` | `clojure-deps-edn` | select, recognize, extract, normalize, relate |
| `clojure-project-clj` | `manifest` | `declaration, constraint` | `clojure-project-clj` | select, recognize, extract, normalize, relate |
| `clojure-boot` | `manifest` | `declaration, constraint` | `clojure-boot` | select, recognize, extract, normalize, relate |
| `haskell-stack` | `manifest` | `declaration, constraint` | `haskell-stack` | select, recognize, extract, normalize, relate |
| `haskell-stack-lock` | `lockfile` | `resolution, integrity` | `haskell-stack-lock` | select, recognize, extract, normalize, relate |
| `haskell-cabal-project` | `manifest` | `declaration, constraint` | none | select |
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
| `dotnet-msbuild-packages` | `build-definition` | `declaration, constraint, configuration` | `dotnet-central-packages` | select, recognize, extract, normalize, relate |
| `dotnet-paket-references` | `requirements` | `declaration, constraint` | `dotnet-paket-references` | select, recognize, extract, normalize, relate |
| `dotnet-global-json` | `tool-config` | `configuration, constraint` | `dotnet-global-json` | select, recognize, extract, normalize, relate |
| `dotnet-tools-manifest` | `manifest` | `declaration, constraint` | `dotnet-tools-manifest` | select, recognize, extract, normalize, relate |
| `go-mod` | `manifest` | `declaration, constraint, resolution` | `go-mod` | select, recognize, extract, normalize |
| `go-sum` | `checksum-file` | `integrity` | `go-sum` | select, recognize, extract, normalize |
| `go-work` | `workspace-definition` | `workspace, configuration` | none | select |
| `go-gopkg-toml` | `manifest` | `declaration, constraint` | `go-gopkg-toml` | select, recognize, extract, normalize, relate |
| `go-glide-yaml` | `manifest` | `declaration, constraint` | `go-glide-yaml` | select, recognize, extract, normalize, relate |
| `go-godep` | `manifest` | `declaration, constraint` | none | select |
| `rust-cargo` | `manifest` | `declaration, constraint` | `cargo-manifest` | select, recognize, extract, normalize, relate |
| `rust-cargo-lock` | `lockfile` | `resolution, integrity` | `cargo-lock` | select, recognize, extract, normalize |
| `rust-cargo-config` | `tool-config` | `configuration` | none | select |
| `go-gopkg-lock` | `lockfile` | `resolution, integrity` | `go-gopkg-lock` | select, recognize, extract, normalize, relate |
| `go-glide-lock` | `lockfile` | `resolution, integrity` | `go-glide-lock` | select, recognize, extract, normalize, relate |
| `dotnet-csproj` | `build-definition` | `declaration, constraint, configuration` | `dotnet-project` | select, recognize, extract, normalize, relate |
| `cpp-conanfile` | `manifest` | `declaration, constraint` | `conanfile` | select, recognize, extract, normalize, relate |
| `cpp-conan-lock` | `lockfile` | `resolution, integrity` | `conan-lock` | select, recognize, extract, normalize, relate |
| `cpp-vcpkg` | `manifest` | `declaration, constraint` | `vcpkg` | select, recognize, extract, normalize, relate |
| `cpp-cmake` | `build-definition` | `declaration, constraint, configuration` | none | select |
| `cpp-conanfile-py` | `manifest` | `declaration, constraint` | `conanfile-py` | select, recognize, extract, normalize, relate |
| `cpp-vcpkg-config` | `tool-config` | `configuration` | `vcpkg-configuration` | select, recognize, extract, normalize, relate |
| `cpp-meson` | `build-definition` | `declaration, constraint, configuration` | `meson` | select, recognize, extract, normalize, relate |
| `cpp-autotools` | `build-definition` | `declaration, constraint, configuration` | none | select |
| `cpp-cmake-modules` | `build-definition` | `declaration, constraint, configuration` | none | select |
| `cpp-meson-wrap` | `build-definition` | `declaration, constraint, configuration` | none | select |
| `swift-package-resolved` | `lockfile` | `resolution, integrity` | `swift-package-resolved` | select, recognize, extract, normalize, relate |
| `ios-podfile-lock` | `lockfile` | `resolution, integrity` | `ios-podfile-lock` | select, recognize, extract, normalize, relate |
| `elixir-mix` | `manifest` | `declaration, constraint` | `elixir-mix` | select, recognize, extract, normalize, relate |
| `elixir-mix-lock` | `lockfile` | `resolution, integrity` | `elixir-mix-lock` | select, recognize, extract, normalize |
| `julia-project` | `manifest` | `declaration, constraint` | `julia-project` | select, recognize, extract, normalize, relate |
| `julia-manifest` | `lockfile` | `resolution, integrity` | `julia-manifest` | select, recognize, extract, normalize |
| `perl-cpanfile` | `manifest` | `declaration, constraint` | `perl-cpanfile` | select, recognize, extract, normalize, relate |
| `perl-cpanfile-snapshot` | `lockfile` | `resolution, integrity` | `perl-cpanfile-snapshot` | select, recognize, extract, normalize, relate |
| `perl-makefile-pl` | `build-definition` | `declaration, constraint, configuration` | `perl-makefile-pl` | select, recognize, extract, normalize, relate |
| `perl-build-pl` | `build-definition` | `declaration, constraint, configuration` | `perl-build-pl` | select, recognize, extract, normalize, relate |
| `perl-meta` | `manifest` | `declaration, constraint` | none | select |
| `perl-dist-ini` | `tool-config` | `configuration` | none | select |
| `raku-meta` | `manifest` | `declaration, constraint` | `raku-meta` | select, recognize, extract, normalize, relate |
| `r-renv-lock` | `lockfile` | `resolution, integrity` | `r-renv-lock` | select, recognize, extract, normalize |
| `r-packrat-lock` | `lockfile` | `resolution, integrity` | none | select |
| `lua-rockspec` | `manifest` | `declaration, constraint` | `lua-rockspec` | select, recognize, extract, normalize, relate |
| `zig-build-zon` | `manifest` | `declaration, constraint` | `zig-build-zon` | select, recognize, extract, normalize, relate |
| `zig-build` | `build-definition` | `declaration, constraint, configuration` | none | select |
| `nim-nimble` | `manifest` | `declaration, constraint` | none | select |
| `ocaml-opam` | `manifest` | `declaration, constraint` | `ocaml-opam` | select, recognize, extract, normalize, relate |
| `ocaml-opam-locked` | `lockfile` | `resolution` | none | select |
| `ocaml-dune-project` | `workspace-definition` | `workspace, configuration` | `ocaml-dune-project` | select, recognize, extract, normalize, relate |
| `ocaml-esy` | `manifest` | `declaration, constraint` | `ocaml-esy` | select, recognize, extract, normalize, relate |
| `crystal-shard` | `manifest` | `declaration, constraint` | `crystal-shard` | select, recognize, extract, normalize, relate |
| `crystal-shard-lock` | `lockfile` | `resolution, integrity` | `crystal-shard-lock` | select, recognize, extract, normalize, relate |
| `gleam` | `manifest` | `declaration, constraint` | `gleam` | select, recognize, extract, normalize, relate |
| `gleam-manifest` | `lockfile` | `resolution, integrity` | `gleam-manifest` | select, recognize, extract, normalize |
| `fortran-fpm` | `manifest` | `declaration, constraint` | `fortran-fpm` | select, recognize, extract, normalize, relate |
| `vlang` | `manifest` | `declaration, constraint` | `vlang` | select, recognize, extract, normalize, relate |
| `helm-chart` | `deployment-definition` | `declaration, configuration` | `helm-chart` | select, recognize, extract, normalize, relate |
| `helm-requirements` | `requirements` | `declaration, constraint` | `helm-requirements` | select, recognize, extract, normalize, relate |
| `ansible-tasks` | `automation-definition` | `configuration, usage` | `ansible-tasks` | select, recognize, extract, normalize, relate |
| `ansible-requirements` | `requirements` | `declaration, constraint` | `ansible-galaxy` | select, recognize, extract, normalize, relate |
| `ansible-galaxy` | `manifest` | `declaration, constraint` | `ansible-galaxy` | select, recognize, extract, normalize, relate |
| `buf` | `manifest` | `declaration, constraint` | `buf` | select, recognize, extract, normalize, relate |
| `homebrew-formula` | `manifest` | `declaration, constraint` | `homebrew-formula` | select, recognize, extract, normalize |
| `homebrew-brewfile` | `manifest` | `declaration, constraint` | `homebrew-brewfile` | select, recognize, extract, normalize, relate |
| `jsonnet-bundler` | `manifest` | `declaration, constraint` | `jsonnet-bundler` | select, recognize, extract, normalize, relate |
| `terraform-lock` | `lockfile` | `resolution, integrity` | `terraform-lock` | select, recognize, extract, normalize, relate |
| `unity-packages-manifest` | `manifest` | `declaration, constraint` | `json` | select, recognize, assess-presence |
| `unity-packages-lock` | `lockfile` | `resolution, integrity` | none | select |
| `home-assistant` | `manifest` | `declaration, constraint` | `home-assistant` | select, recognize, extract, normalize |
| `snapcraft` | `build-definition` | `declaration, configuration` | `snapcraft` | select, recognize, extract, normalize, relate |
| `devcontainer` | `tool-config` | `configuration, usage` | `devcontainer` | select, recognize, extract, normalize, relate |
| `devbox` | `tool-config` | `configuration, constraint` | `devbox` | select, recognize, extract, normalize, relate |
| `quadlet` | `deployment-definition` | `declaration, configuration` | `quadlet` | select, recognize, extract, normalize, relate |
| `docker-dockerfile` | `deployment-definition` | `declaration, configuration` | `dockerfile` | select, recognize, extract, normalize, relate |
| `docker-compose` | `deployment-definition` | `declaration, configuration` | `docker-compose` | select, recognize, extract, normalize, relate |
| `docker-compose-directory` | `deployment-definition` | `declaration, configuration` | `docker-compose` | select, recognize, extract, normalize, relate |
| `pulumi-project` | `deployment-definition` | `declaration, configuration` | `pulumi-project` | select, recognize, extract, relate |
| `skaffold-images` | `deployment-definition` | `declaration, configuration` | `skaffold-images` | select, recognize, extract, normalize, relate |
| `kustomize-images` | `deployment-definition` | `declaration, configuration` | `kustomize-images` | select, recognize, extract, normalize, relate |
| `cloudformation-images` | `deployment-definition` | `declaration, configuration` | `cloudformation-images` | select, recognize, extract, normalize, relate |
| `bicep-images` | `deployment-definition` | `declaration, constraint, configuration` | `bicep-images` | select, recognize, extract, normalize, relate |
| `kubernetes-images` | `deployment-definition` | `declaration, configuration` | `kubernetes-images` | select, recognize, extract, normalize, relate |
| `github-actions-action` | `automation-definition` | `configuration, usage` | `github-actions-action` | select, recognize, extract, normalize, relate |
| `github-actions-workflow` | `automation-definition` | `configuration, usage` | `github-actions-workflow` | select, recognize, extract, normalize, relate |
| `github-actions-template` | `automation-definition` | `configuration, usage` | `github-actions-workflow` | select, recognize, extract, normalize, relate |
| `github-actions-nested` | `automation-definition` | `configuration, usage` | `github-actions-workflow` | select, recognize, extract, normalize, relate |
| `forgejo-actions-workflow` | `automation-definition` | `configuration, usage` | `github-actions-workflow` | select, recognize, extract, normalize, relate |
| `gitea-actions-workflow` | `automation-definition` | `configuration, usage` | `github-actions-workflow` | select, recognize, extract, normalize, relate |
| `github-actions-lock` | `lockfile` | `resolution, integrity` | `github-actions-lock` | select, recognize, extract, normalize |
| `circleci` | `automation-definition` | `configuration, usage` | `circleci` | select, recognize, extract, normalize, relate |
| `gitlab-ci` | `automation-definition` | `configuration, usage` | `gitlab-ci` | select, recognize, extract, normalize, relate |
| `gitlab-ci-fragment` | `automation-definition` | `configuration, usage` | `gitlab-ci` | select, recognize, extract, normalize, relate |
| `gitlab-ci-components` | `automation-definition` | `configuration, usage` | `gitlab-ci` | select, recognize, extract, normalize, relate |
| `gitlab-ci-config` | `automation-definition` | `configuration, usage` | `gitlab-ci` | select, recognize, extract, normalize, relate |
| `gitlab-ci-directory` | `automation-definition` | `configuration, usage` | `gitlab-ci` | select, recognize, extract, normalize, relate |
| `gitlab-ci-hidden-directory` | `automation-definition` | `configuration, usage` | `gitlab-ci` | select, recognize, extract, normalize, relate |
| `gitlab-ci-parts` | `automation-definition` | `configuration, usage` | `gitlab-ci` | select, recognize, extract, normalize, relate |
| `makefile-go-install` | `automation-definition` | `configuration, usage` | `makefile-go-install` | select, recognize, extract, normalize, relate |
| `google-cloud-build` | `automation-definition` | `configuration, usage` | `google-cloud-build` | select, recognize, extract, normalize, relate |
| `woodpecker` | `automation-definition` | `configuration, usage` | `woodpecker` | select, recognize, extract, normalize, relate |
| `woodpecker-workflow` | `automation-definition` | `configuration, usage` | `woodpecker` | select, recognize, extract, normalize, relate |
| `droneci` | `automation-definition` | `configuration, usage` | `droneci` | select, recognize, extract, normalize, relate |
| `buildkite-pipeline` | `automation-definition` | `configuration, usage` | `buildkite-pipeline` | select, recognize, extract, normalize, relate |
| `jenkins-plugins` | `manifest` | `declaration, constraint` | `jenkins-plugins` | select, recognize, extract, normalize, relate |
| `renovate-config` | `tool-config` | `configuration, declaration` | `renovate-config` | select, recognize, extract, normalize, relate |
| `travis-ci` | `automation-definition` | `configuration, usage` | `travis-ci` | select, recognize, extract, normalize, relate |
| `bazel-workspace` | `workspace-definition` | `workspace, configuration` | `bazel-workspace` | select, recognize, extract, normalize, relate |
| `bazel-module` | `manifest` | `declaration, constraint` | `bazel-module` | select, recognize, extract, normalize, relate |
| `bazel-module-lock` | `lockfile` | `resolution, integrity` | none | select |
| `bazel-build-file` | `build-definition` | `declaration, constraint, configuration` | none | select |
| `bazel-archive-macro` | `build-definition` | `declaration, constraint, configuration` | `bazel-archive-macro` | select, recognize, extract, normalize, relate |
| `bazel-third-party-bzl` | `build-definition` | `declaration, constraint, configuration` | none | select |
| `js-nx` | `tool-config` | `configuration` | none | select |
| `js-lerna` | `tool-config` | `configuration` | none | select |
| `js-rush` | `tool-config` | `configuration` | none | select |
| `rush-common-versions` | `constraint-file` | `constraint` | none | select |
| `js-turbo` | `tool-config` | `configuration` | none | select |
| `pants-config` | `tool-config` | `configuration` | `pants-config` | select, recognize, extract, normalize, relate |
| `pants-jvm-build` | `build-definition` | `declaration, constraint, configuration` | none | select |
| `git-submodules` | `manifest` | `declaration, constraint` | `git-submodules` | select, recognize, extract, normalize, relate |
| `nix-default-shell` | `manifest` | `declaration, constraint` | `nix-default-shell` | select, recognize, extract, normalize, relate |
| `nix-flake` | `manifest` | `declaration, constraint` | `nix-flake` | select, recognize, extract, normalize, relate |
| `nix-flake-lock` | `lockfile` | `resolution, integrity` | `nix-flake-lock` | select, recognize, extract, normalize, relate |
| `gitops-sources` | `deployment-definition` | `declaration, configuration` | `gitops-sources` | select, recognize, extract, normalize, relate |
| `helm-chart-lock` | `lockfile` | `resolution, integrity` | `helm-chart-lock` | select, recognize, extract, normalize, relate |
| `homebrew-brewfile-lock` | `lockfile` | `resolution, integrity` | `homebrew-brewfile-lock` | select, recognize, extract, normalize, relate |
| `buf-lock` | `lockfile` | `resolution, integrity` | `buf-lock` | select, recognize, extract, normalize, relate |
| `puppet-puppetfile` | `manifest` | `declaration, constraint` | `puppet-puppetfile` | select, recognize, extract, normalize, relate |
| `chef-berksfile` | `manifest` | `declaration, constraint` | `chef-berksfile` | select, recognize, extract, normalize, relate |
| `chef-berksfile-lock` | `lockfile` | `resolution, integrity` | `chef-berksfile-lock` | select, recognize, extract, normalize, relate |
| `chef-metadata` | `manifest` | `declaration, constraint` | `chef-metadata` | select, recognize, extract, normalize, relate |
| `chef-policyfile` | `manifest` | `declaration, constraint` | `chef-policyfile` | select, recognize, extract, normalize, relate |
| `chef-policyfile-lock` | `lockfile` | `resolution, integrity` | `chef-policyfile-lock` | select, recognize, extract, normalize, relate |
| `jsonnet-lock` | `lockfile` | `resolution, integrity` | `jsonnet-lock` | select, recognize, extract, normalize, relate |
| `emacs-cask` | `manifest` | `declaration, constraint` | `emacs-cask` | select, recognize, extract, normalize, relate |
| `unreal-uproject` | `manifest` | `declaration, constraint` | none | select |
| `unreal-uplugin` | `manifest` | `declaration, constraint` | none | select |
| `godot-plugin-cfg` | `tool-config` | `configuration` | none | select |
| `foundry-toml` | `tool-config` | `configuration` | `foundry-toml` | select, recognize, extract, normalize, relate |
| `foundry-remappings` | `constraint-file` | `constraint` | none | select |
| `soldeer-lock` | `lockfile` | `resolution, integrity` | `soldeer-lock` | select, recognize, extract, normalize, relate |
| `js-banner-block-start` | `source-code` | `usage, inventory` | `banner-regex` | select, recognize, extract, normalize |
| `js-banner-plain-block-start` | `source-code` | `usage, inventory` | `banner-regex` | select, recognize, extract, normalize |
| `js-banner-multiline-preserved` | `source-code` | `usage, inventory` | `banner-regex` | select, recognize, extract, normalize |
| `js-banner-line-comment` | `source-code` | `usage, inventory` | `banner-regex` | select, recognize, extract, normalize |
| `js-banner-version-tagged` | `source-code` | `usage, inventory` | `banner-regex` | select, recognize, extract, normalize |
| `html-external-scripts` | `markup` | `usage` | `html` | select, recognize, extract, normalize |
| `terragrunt` | `manifest` | `declaration, constraint` | `terragrunt` | select, recognize, extract, normalize, relate |
| `terraform-providers` | `manifest` | `declaration, constraint` | `terraform-providers` | select, recognize, extract, normalize, relate |
| [`typst-imports`](dependency-reference.md#typst-imports-and-includes) | `source-code` | `usage, inventory` | `typst-imports` | extract literal package imports, local imports and includes |
| `terraform.aws_glue_job.python` | `source-code` | `usage, inventory` | `terraform-glue-python` | select, recognize, extract, normalize, relate |
| `databricks.bundle.task.python` | `manifest` | `declaration, usage, inventory` | `databricks-bundle` | select, recognize, extract, normalize, relate |
| `typescript.cdk.aws_glue_job.python` | `source-code` | `usage, inventory` | `typescript` | select, recognize, extract, normalize, relate |
| `python.cdk.aws_glue_job.python` | `source-code` | `usage, inventory` | `python` | select, recognize, extract, normalize, relate |

## Related topics

- [File formats](README.md#check-what-deplens-reads-from-your-files), for what deplens reads from each file
- [Lockfile version compatibility](lockfile-version-compatibility.md), for the lockfile versions deplens reads
- [Analysis states](json-output.md#analysis-states), for the labels in the report
- [Custom rules](custom-rules.md), to report a file that no detector matches
- [Coverage presets](coverage-presets.md), to hide the detectors that your scanner covers
