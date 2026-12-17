# Coverage presets

Use `--exclude-preset` with `snyk`, `socket`, `syft`, or `trivy` to remove detectors for source formats the tool can analyze. Repeat the flag to combine presets.

A source coverage gap is a recognized dependency source that the target tool cannot analyze. Retained sources include unverified mappings, so they are candidates for investigation, not proven gaps. A reference coverage gap means a vendor scan misses particular dependencies within a supported format. Presets address source coverage only. They do not validate your actual vendor scan or promise complete reference coverage.

Coverage includes documented extra flags, installations, builds, restoration, native adapters, and concrete vendor-recommended SBOM recipes. Generic SBOM import alone does not prove arbitrary source support. Required setup and labeled native-build inferences are preserved below. Uncertain broad selectors and separate-product mappings remain enabled.

Presets apply after the base and all extensions are validated and composed. They match detector IDs, including custom definitions with different semantics. Use new IDs for custom replacements. Members absent from a custom base and its extensions do nothing. Individual detector exclusions still require a known ID. All exclusions win regardless of flag position, and repeats and overlaps are harmless. Flags must precede the positional path.

Presets remove detectors only. Remaining checks whose prerequisites were removed report `detector-disabled` skips. Unrelated checks still run. `--disable-check` removes a check and all its output independently.

```shell
deplens --exclude-preset syft --exclude-preset trivy .
deplens --extend-rules company.yaml --exclude-preset socket --disable-rule python-poetry-lock --disable-check javascript-npm-lockfile-missing .
deplens --rules company-base.yaml --extend-rules company.yaml --extend-rules team.yaml --exclude-preset snyk --exclude-preset socket .
```

Scans use embedded lists. They make no vendor calls and need no vendor credentials, accounts, or installations.

## Syft and Trivy

These presets cover package analysis in source directories. The snapshot uses [Syft v1.57.2 catalogers](https://github.com/anchore/syft/tree/v1.57.2/syft/pkg/cataloger) and [Trivy v0.77.0 language analyzers](https://github.com/aquasecurity/trivy/tree/v0.77.0/docs/guide/coverage/language). A tool can recognize an installed package or read a project's name without listing the dependencies declared by that project. For example, both presets leave the `package.json` detector enabled.

| Preset | Detector IDs |
| --- | --- |
| Both presets | `cpp-conan-lock`, `dart-pubspec-lock`, `dotnet-packages-lock`, `elixir-mix-lock`, `go-mod`, `ios-podfile-lock`, `java`, `java-gradle-lockfile`, `js-bun-lock`, `js-npm-lock`, `js-pnpm-lock`, `js-yarn`, `php-composer-lock`, `python-pipfile-lock`, `python-poetry-lock`, `python-uv`, `ruby-gemfile-lock`, `rust-cargo-lock`, `swift-package-resolved` |
| Syft only | `cpp-conanfile`, `cpp-vcpkg`, `deno-lock`, `erlang-rebar-lock`, `github-actions-workflow`, `haskell-cabal-project-freeze`, `haskell-stack`, `haskell-stack-lock`, `lua-rockspec`, `python-pdm-lock`, `python-setup-py`, `terraform-lock` |
| Trivy only | `dotnet-directory-packages-props`, `dotnet-packages-config`, `go-sum`, `js-npm-shrinkwrap`, `julia-manifest`, `python-conda-env-alt`, `python-conda-environment`, `python-constraints`, `python-requirements`, `python-requirements-dir` |

Syft records LuaRocks runtime dependencies in the package's metadata. Its `setup.py` parser looks for pinned dependencies, and its GitHub Actions catalogers identify action and reusable-workflow references. Composite actions can live outside Syft's file patterns, so `github-actions-action` stays enabled. Resolving vcpkg versions may require a local registry or Syft's `cpp.vcpkg-allow-git-clone` option. [LuaRocks parser](https://github.com/anchore/syft/blob/v1.57.2/syft/pkg/cataloger/lua/parse_rockspec.go) · [GitHub Actions selectors](https://github.com/anchore/syft/blob/v1.57.2/syft/pkg/cataloger/githubactions/cataloger.go) · [vcpkg capabilities](https://github.com/anchore/syft/blob/v1.57.2/syft/pkg/cataloger/cpp/capabilities.yaml)

Trivy reads indirect dependencies from `go.sum` beside `go.mod` in projects targeting Go 1.16 or earlier. For newer Go versions, it uses `go.sum` for checksums. For Julia, place `Project.toml` beside `Manifest.toml`. Trivy starts with the dependencies named in the project and reports the packages it can reach in the manifest. The preset keeps standalone project files visible. [Trivy Go coverage](https://github.com/aquasecurity/trivy/blob/v0.77.0/docs/guide/coverage/language/golang.md) · [Trivy Julia analyzer](https://github.com/aquasecurity/trivy/blob/v0.77.0/pkg/fanal/analyzer/language/julia/pkg/pkg.go)

### Trivy file patterns

Trivy needs additional filename patterns to cover the full range of names matched by some deplens detectors. To include those names in a filesystem SBOM, use these patterns.

```shell
trivy fs --format cyclonedx \
  --file-patterns 'pip:(^|/)([^/]*[^A-Za-z/])?requirements([^A-Za-z/][^/]*)?\.(txt|in)$' \
  --file-patterns 'pip:(^|/)requirements/[^/]+\.txt$' \
  --file-patterns 'pip:(^|/)constraints\.txt$' \
  --file-patterns 'npm:(^|/)npm-shrinkwrap\.json$' \
  --file-patterns 'conda-environment:(^|/)conda\.ya?ml$' .
```

Trivy treats matching constraints files as pip inputs. Its default pip parser reports exact pins. Syft's requirements selector matches `*requirements*.txt`, so both broader deplens requirements detectors stay enabled with the Syft preset. [Trivy file selection](https://trivy.dev/docs/latest/guide/configuration/skipping/#customizing-file-handling) · [Syft Python selectors](https://github.com/anchore/syft/blob/v1.57.2/syft/pkg/cataloger/python/cataloger.go)

## Snyk and Socket

The 2026-09-17 snapshot includes 43 Snyk Open Source detectors and 41 Socket SCA detectors. The research behind each list, with sources, is in [Snyk Open Source coverage](research/snyk-coverage.md) and [Socket SCA coverage](research/socket-coverage.md). The listed memberships are now shipped without expanding uncertain mappings. No authenticated vendor scans were performed.
