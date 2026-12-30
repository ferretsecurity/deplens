# Coverage presets

Your software composition analysis (SCA) scanner, such as Snyk, reads only some kinds of dependency files.
deplens recognizes more.
A coverage preset is the list of file types that one scanner already reads.
With `--exclude-preset`, deplens hides those file types, so the report shows only the files that your scanner might miss.

For example, a directory has a `package.json`, a `requirements.txt`, and a Terraform `jobs.tf` with two AWS Glue jobs.
Without a preset, deplens reports all three files. With the Snyk preset:

```shell
deplens --exclude-preset snyk .
```

Example output, trimmed:

```plaintext
Found 2 dependency sources:

jobs.tf [manifest · 1 dependency]
  implied_providers:
    - hashicorp/aws

jobs.tf [source-code · 3 dependencies]
  daily:
    - pandas==2.2.1
    - paramiko
  legacy:
    - pandas==0.25.3
```

Snyk reads `package.json` and `requirements.txt`, so deplens hides them.
Snyk does not read the Terraform provider or the Python modules of the Glue jobs, so `jobs.tf` stays.

To check your own repository, see [Find the files your scanner misses](#find-the-files-your-scanner-misses).

## Find the files your scanner misses

Prerequisites:

- The preset of your scanner: `snyk`, `socket`, `syft`, or `trivy`.

To find the files:

1. Run deplens with the preset:

   ```shell
   deplens --exclude-preset snyk .
   ```

   For more than one scanner, repeat the flag, for example `--exclude-preset syft --exclude-preset trivy`.
   deplens then hides each file type that any of them reads.

1. For each file in the report, check whether your scanner reads it.

A file in the report is a candidate, not a proven gap.
When it is unclear whether a scanner reads a file type, the preset keeps that type in the report.
A hidden file type can still need setup in your scanner, for example a flag or a build step. See [Scanner notes](#scanner-notes).

To close a gap for Python dependencies in `setup.cfg`, AWS Glue jobs, or Databricks bundles, see [Dependency source generation](generation.md).

A preset also turns off detectors that checks need.
Those checks skip, and the report lists each skip with reason `detector-disabled`.
To remove a skip from the report, turn off the check with `--disable-check`. See [Check runs](checks.md#check-runs).

deplens uses lists built into the binary. It does not contact the scanner, and needs no account.

## Preset contents

Each preset is a list of detector IDs. To see which files a detector matches, see [Dependency coverage](dependency-coverage.md).

### Snyk and Socket

The lists follow the Snyk Open Source and Socket documentation as of 2026-09-17.
For the sources behind each ID, see [Snyk Open Source coverage](research/snyk-coverage.md) and [Socket SCA coverage](research/socket-coverage.md).

| Preset | Detector IDs |
| --- | --- |
| Both presets | `dotnet-csproj`, `dotnet-packages-config`, `go-mod`, `java`, `java-gradle`, `java-gradle-kts`, `java-gradle-lockfile`, `java-gradle-settings`, `java-gradle-settings-kts`, `java-gradle-version-catalog`, `js`, `js-npm-lock`, `js-npm-shrinkwrap`, `js-pnpm-lock`, `js-yarn`, `php-composer`, `php-composer-lock`, `python-pipfile`, `python-pipfile-lock`, `python-poetry-lock`, `python-requirements-dir`, `python-setup-py`, `python-uv`, `ruby-gemfile`, `ruby-gemfile-lock`, `scala-sbt-build`, `scala-sbt-dependencies` |
| Snyk only | `dart-pubspec`, `dart-pubspec-lock`, `dotnet-directory-build`, `dotnet-directory-packages-props`, `dotnet-paket-dependencies`, `dotnet-paket-lock`, `elixir-mix`, `elixir-mix-lock`, `go-gopkg-lock`, `go-gopkg-toml`, `ios-podfile`, `ios-podfile-lock`, `python-constraints`, `python-requirements`, `swift-package`, `swift-package-resolved` |
| Socket only | `dotnet-fsproj`, `dotnet-packages-lock`, `dotnet-vbproj`, `github-actions-action`, `github-actions-workflow`, `go-sum`, `js-bun-lock`, `js-bun-lockb`, `js-pnpm-workspace`, `js-rush`, `python-pyproject`, `ruby-gemspec`, `rust-cargo`, `rust-cargo-lock` |

### Syft and Trivy

The lists follow [Syft v1.57.2 catalogers](https://github.com/anchore/syft/tree/v1.57.2/syft/pkg/cataloger) and [Trivy v0.77.0 language analyzers](https://github.com/aquasecurity/trivy/tree/v0.77.0/docs/guide/coverage/language).

| Preset | Detector IDs |
| --- | --- |
| Both presets | `cpp-conan-lock`, `dart-pubspec-lock`, `dotnet-packages-lock`, `elixir-mix-lock`, `go-mod`, `ios-podfile-lock`, `java`, `java-gradle-lockfile`, `js-bun-lock`, `js-npm-lock`, `js-pnpm-lock`, `js-yarn`, `php-composer-lock`, `python-pipfile-lock`, `python-poetry-lock`, `python-uv`, `ruby-gemfile-lock`, `rust-cargo-lock`, `swift-package-resolved` |
| Syft only | `cpp-conanfile`, `cpp-vcpkg`, `deno-lock`, `erlang-rebar-lock`, `github-actions-workflow`, `haskell-cabal-project-freeze`, `haskell-stack`, `haskell-stack-lock`, `lua-rockspec`, `python-pdm-lock`, `python-setup-py`, `terraform-lock` |
| Trivy only | `dotnet-directory-packages-props`, `dotnet-packages-config`, `go-sum`, `js-npm-shrinkwrap`, `julia-manifest`, `python-conda-env-alt`, `python-conda-environment`, `python-constraints`, `python-requirements`, `python-requirements-dir` |

## Scanner notes

Syft and Trivy can read a project file for the project's own name without reading its dependencies.
So both presets keep `package.json` and other project files in the report.

Syft:

- Syft reads only files named `*requirements*.txt`. The deplens requirements detectors match more names, so the Syft preset keeps them. See [Syft Python selectors](https://github.com/anchore/syft/blob/v1.57.2/syft/pkg/cataloger/python/cataloger.go).
- Composite GitHub Actions can live outside the Syft file patterns, so the Syft preset keeps `github-actions-action`.
- To resolve vcpkg versions, Syft can need a local registry or its `cpp.vcpkg-allow-git-clone` option. See [vcpkg capabilities](https://github.com/anchore/syft/blob/v1.57.2/syft/pkg/cataloger/cpp/capabilities.yaml).

Trivy:

- For Julia, Trivy needs `Project.toml` beside `Manifest.toml`.
- The Trivy pip parser reports only exact pins.
- By default, Trivy reads fewer file names than some deplens detectors match. To include the other names in a filesystem SBOM, add file patterns. See [Trivy file selection](https://trivy.dev/docs/latest/guide/configuration/skipping/#customizing-file-handling).

  ```shell
  trivy fs --format cyclonedx \
    --file-patterns 'pip:(^|/)([^/]*[^A-Za-z/])?requirements([^A-Za-z/][^/]*)?\.(txt|in)$' \
    --file-patterns 'pip:(^|/)requirements/[^/]+\.txt$' \
    --file-patterns 'pip:(^|/)constraints\.txt$' \
    --file-patterns 'npm:(^|/)npm-shrinkwrap\.json$' \
    --file-patterns 'conda-environment:(^|/)conda\.ya?ml$' .
  ```

## Related topics

- [Dependency coverage](dependency-coverage.md), for the files that each detector matches
- [Dependency source generation](generation.md), to close gaps for Python dependencies
- [Check runs](checks.md#check-runs), for the `detector-disabled` skips
- [Custom rules](custom-rules.md), to turn off more detectors with `--disable-rule`

## Troubleshooting

### `error: unknown coverage preset "<name>" (expected snyk, socket, syft, or trivy)`

Preset names are exact and lowercase. To fix it, use one of the four names, for example `--exclude-preset snyk`.
