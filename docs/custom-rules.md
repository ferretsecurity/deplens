# Custom rules

`deplens` is driven by a YAML ruleset. Detectors, under `rules:`, describe which files are dependency sources and how to analyze them. Checks, under `checks:`, evaluate repository-wide policies after all sources have been found. Here is a small ruleset that extracts Go modules and checks that `go.sum` exists when needed:

```yaml
rules:
  - id: go-mod
    package-type: golang
    form: manifest
    roles: [declaration, constraint, resolution]
    filename-regex: '^go\.mod$'
    analyzer:
      type: go-mod

checks:
  - id: go-sum-missing
    summary: Go module has dependencies but no go.sum
    severity: medium
    evaluator:
      type: go-sum-missing
    remediation: Run `go mod tidy` and commit go.sum.
```

Pass a ruleset with `deplens --rules rules.yaml .`. A custom file replaces all built-in detectors and checks; it does not extend them. Rules use strict validation, so unknown fields and unsupported analyzer or evaluator types are rejected. For every key, see [Rule file keys](#rule-file-keys). See the [built-in rules](../internal/analyze/default_rules.yaml) for complete examples and the [glossary](../GLOSSARY.md) for terms such as forms, roles, presence, and extraction.

Use `--extend-rules` to keep the built-ins and append company or team definitions:

```shell
deplens --extend-rules company.yaml --extend-rules team.yaml .
deplens --rules company-base.yaml --extend-rules team.yaml .
```

Each occurrence takes one path relative to the current working directory. Put flags before the scan path. Commas are part of filenames, not separators.

An extension uses the same strict YAML schema and contains one document with `rules`, `checks`, or both. A check-only extension is valid; an empty extension is not. A replacement base still requires at least one detector. The base's detectors run first, followed by extensions in flag order and detectors in document order. The embedded `python-compiled-requirements-lock` fallback runs after the extensions. The first detector that recognizes a file wins. Checks run in stable ID order.

Detector IDs must be unique across the base and all extensions. Check IDs must also be unique, but a detector and a check may share an ID. Definitions never silently override one another. Invalid definitions and ID collisions fail before scanning, with the file origin and definition ID in the error.

Use exact, case-sensitive IDs to remove detectors or checks after composition:

```shell
deplens --disable-rule go-sum --disable-check dependency-source-codeowners-missing .
deplens --disable-rule js --extend-rules company-replacement.yaml .
```

Each exclusion takes one ID. Wildcards, comma lists, and analyzer names are not selectors. Repeated exclusions are harmless. IDs must exist in the combined base and extensions; a built-in ID omitted from a custom base is unknown. Exclusions apply last regardless of flag order. Invalid definitions and duplicate IDs still fail even if excluded. A replacement detector must use a different ID; surviving detectors keep their order and first-recognized behavior.

Disabled checks produce no runs or findings and do not change detection. Explicit detector exclusions can remove evidence required by a policy evaluator. Affected checks report a `detector-disabled` skip in human and JSON output. The skip names the removed prerequisite IDs and the project root, or the scan root when deplens cannot find a project root. This also applies to custom checks using the same evaluator.

Prerequisites include manifest discovery, accepted lockfile alternatives, package-manager evidence, and workspace ownership. Skips are conservative: removing an accepted alternative or competing manager detector skips the affected evaluator even if another lockfile or custom replacement survives. Unrelated evaluators continue. CODEOWNERS still checks surviving sources; when explicit exclusions leave no sources, it reports a skip. Missing detectors in a custom base alone do not cause exclusion skips.

Removing every detector or check is valid. JSON retains empty arrays and the existing schema. Configuration errors stop deplens before scanning; see [Exit status](json-output.md#exit-status).

## Report a file that no built-in detector matches

deplens reports only files that a detector matches, and it skips other files without notice. To report such a file, add a detector that has a selector and no analyzer.

Prerequisites:

- You know the file name or the path of the file.

1. Create `vendored.yaml` with one detector:

   ```yaml
   rules:
     - id: vendored-deps-manifest
       form: vendored-file
       roles: [inventory]
       filename-regex: '^deps\.manifest$'
   ```

1. Run deplens with the extension:

   ```shell
   deplens --extend-rules vendored.yaml .
   ```

   The output lists each `deps.manifest` file as a dependency source, next to the sources that the built-in detectors find:

   ```plaintext
   deps.manifest [vendored-file · identified only]

   other/deps.manifest [vendored-file · identified only]
   ```

`identified only` means that deplens matched the file but did not read its content. In JSON output, the source has presence `unknown` and extraction `unsupported`. Because the detector has no analyzer, deplens does not list the dependencies inside the file.

The checks also evaluate the new dependency sources. For example, `dependency-source-codeowners-missing` reports a finding for each new source that no `CODEOWNERS` rule covers.

## Rule file keys

A rule file is one YAML document with a `rules` list of detectors, a `checks` list of checks, or both. deplens rejects any key that the tables below do not list.

### Detector keys

| Key | Required | Value |
| --- | --- | --- |
| `id` | Yes | A unique detector ID, without leading or trailing spaces. |
| `form` | Yes | One [source form](../GLOSSARY.md#source-classification), for example `manifest` or `vendored-file`. |
| `roles` | Yes | A list of one or more [source roles](../GLOSSARY.md#source-classification), each used once. |
| `filename-regex` | At least one selector | A Go regular expression that deplens matches against the file name, without its directory. |
| `path-glob` | At least one selector | A pattern that deplens matches against the path relative to the scan root, for example `other/*.manifest`. |
| `analyzer` | No | A mapping with a `type` key and the keys that this type accepts. See [Analyzer types](analyzer-types.md). |
| `package-type` | No | The `package_type` value for each dependency reference that the analyzer returns without one. deplens logs a warning for an unknown value and keeps it. |
| `generate` | No | `python-requirements` or `maven-pom`. See [Generate dependency sources](generation.md). |

When a detector has both selectors, a file must match both.

In `path-glob`, separate directories with `/`. A `**` segment matches zero or more directories. Other segments use the Go `path.Match` syntax: `*` matches any characters except `/`, and `?` matches one character.

A detector without `analyzer` does not read file content. It reports each matched file with presence `unknown` and extraction `unsupported`.

### Check keys

| Key | Required | Value |
| --- | --- | --- |
| `id` | Yes | A unique check ID, without leading or trailing spaces. |
| `summary` | Yes | The one-line `summary` of each finding. |
| `severity` | Yes | `info`, `low`, `medium`, `high`, or `critical`. |
| `evaluator` | Yes | A mapping with a `type` key. See [Evaluator types](#evaluator-types). |
| `remediation` | Yes | The `remediation` text of each finding. |

### Evaluator types

| Type | Other keys |
| --- | --- |
| `npm-lockfile-missing` | None |
| `pnpm-lockfile-missing` | None |
| `yarn-lockfile-missing` | None |
| `javascript-conflicting-lockfiles` | None |
| `uv-lockfile-missing` | None |
| `cargo-application-lockfile-missing` | None |
| `go-sum-missing` | None |
| `composer-application-lockfile-missing` | None |
| `gemfile-application-lockfile-missing` | None |
| `dependency-source-codeowners` | `platform`: `auto` (default), `github`, or `gitlab` |

## Generation

A custom rule can turn on generation with `generate: python-requirements`; see [Generate dependency sources](generation.md).

## Vendor coverage presets

Use `deplens --extend-rules company.yaml --exclude-preset socket --disable-rule python-poetry-lock --disable-check javascript-npm-lockfile-missing .` to focus on source coverage gaps. Combine `--exclude-preset snyk --exclude-preset socket` for their union. Presets match IDs after composition; use new IDs for custom replacements. They skip affected checks and leave unrelated checks running.

The offline lists are the 2026-09-17 research snapshot, with 43 Snyk Open Source IDs and 41 Socket SCA IDs. Coverage may require vendor flags, restoration, builds, or documented adapters. A preset does not validate your actual vendor scan or its dependency reference coverage. See [membership, required setup, and full research evidence](coverage-presets.md).
