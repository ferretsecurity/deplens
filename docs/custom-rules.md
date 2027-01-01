# Custom rules

deplens decides what to report with rules.
[Detectors](../GLOSSARY.md#core-terms) find the files that declare dependencies, and [checks](../GLOSSARY.md#checks) report problems in them, such as a missing lockfile.
The built-in rules are in [`default_rules.yaml`](../internal/analyze/default_rules.yaml).
To change what deplens reports, write your own rules in a YAML file in the same format.
For where rules fit in a scan, see [How a scan works](how-a-scan-works.md#detect-dependency-sources).

## When to write your own rules

| Situation | What to do | Flag |
|-----------|------------|------|
| Your repositories have a file that deplens does not know, for example an in-house `deps.manifest`. deplens skips it, so the report does not show it. | [Report a file that deplens skips](#report-a-file-that-deplens-skips) | `--extend-rules` |
| You also want the report to list the dependencies inside that file. | [List the dependencies in your file](#list-the-dependencies-in-your-file) | `--extend-rules` |
| A built-in detector reports files that do not matter in your repositories. | [Turn off a detector](#turn-off-a-detector) | `--disable-rule` |
| A built-in check reports a problem that you do not track, for example missing code owners. | [Turn off a check](checks.md#turn-off-a-check) | `--disable-check` |
| You want the report to show only what your team defines. | [Replace the built-in rules](#replace-the-built-in-rules) | `--rules` |

## Report a file that deplens skips

deplens reports only files that a detector matches, and skips all other files without a message.
To report such a file, add a detector that has a selector and no analyzer.
`--extend-rules` keeps the built-in rules and adds yours.

Prerequisites:

- You know the file name, or its path from the scan root.

To report the file:

1. Create `vendored.yaml` with one detector:

   ```yaml
   rules:
     - id: vendored-deps-manifest
       form: vendored-file
       roles: [inventory]
       filename-regex: '^deps\.manifest$'
   ```

1. Run deplens with your file:

   ```shell
   deplens --extend-rules vendored.yaml .
   ```

   The output lists each `deps.manifest` file as a dependency source, next to the sources that the built-in detectors find:

   ```plaintext
   deps.manifest [vendored-file · identified only]

   other/deps.manifest [vendored-file · identified only]
   ```

`identified only` means that deplens matched the file but did not read it.

Checks also run on the new sources.
For example, `dependency-source-codeowners-missing` reports each new source that no `CODEOWNERS` rule covers.

To add more than one rule file, repeat the flag, for example `--extend-rules company.yaml --extend-rules team.yaml`.

## List the dependencies in your file

A detector without an analyzer reports the file but does not read it.
For a YAML, TOML, or INI file, add an [analyzer](../GLOSSARY.md#core-terms) with a query that selects the dependencies to list.

Prerequisites:

- Your file is YAML, TOML, or INI. For JSON and XML files, deplens can report only whether the file has dependencies.

For example, `tools.yaml` lists Python packages:

```yaml
dependencies:
  - requests==2.31.0
  - flask>=3.0
```

To list them:

1. Create `tools-rule.yaml` with a detector that has a `yaml` analyzer:

   ```yaml
   rules:
     - id: tools-yaml
       form: manifest
       roles: [declaration]
       filename-regex: '^tools\.yaml$'
       analyzer:
         type: yaml
         query: dependencies[]
   ```

1. Run deplens with your file:

   ```shell
   deplens --extend-rules tools-rule.yaml .
   ```

   Example output, trimmed:

   ```plaintext
   tools.yaml [manifest · 2 dependencies]
     - requests==2.31.0
     - flask>=3.0
   ```

When the query selects nothing in a file, the detector does not recognize the file.
Then a later detector can take the file. If none does, deplens does not report it.
For every analyzer type and its keys, see [Analyzer types](analyzer-types.md).

## Turn off a detector

Turn off a built-in detector when it reports files that do not matter to you.

Prerequisites:

- The detector ID. Find it in the `detector` field of a source in `--json` output, or in [Dependency coverage](dependency-coverage.md).

To turn off the detector:

1. Pass its ID to `--disable-rule`:

   ```shell
   deplens --disable-rule go-sum .
   ```

   deplens no longer uses this detector. A file that no other detector recognizes is no longer reported.
   When a check needs the detector, the check skips, and the output names the detector:

   ```plaintext
   . [skipped] go-sum-missing
     reason: detector-disabled
     detail: prerequisite detectors disabled: go-sum
   ```

   For when checks skip, see [Check runs](checks.md#check-runs).

The ID rules:

- Give one exact, case-sensitive ID per flag. To turn off more detectors, repeat the flag. Wildcards and comma lists do not work.
- The ID must exist in the rules of this scan. With `--rules`, a built-in ID that your file leaves out is unknown.
- deplens applies `--disable-rule` after it loads all rule files, wherever the flag is on the command line.
- Every rule file must still be valid. An invalid detector or a duplicate ID stops deplens, even when you turn that detector off.

To replace a built-in detector with your own, turn it off and give yours a new ID:

```shell
deplens --disable-rule js --extend-rules company-replacement.yaml .
```

Your detector runs after the built-in detectors, so it gets only the files that none of them recognizes. See [Rule order and IDs](#rule-order-and-ids).

## Replace the built-in rules

`--rules` replaces all built-in detectors and checks with the rules in your file.
Use it when deplens must report only what your file defines.

Prerequisites:

- A rule file with at least one detector.

To replace the built-in rules:

1. Run deplens with your file:

   ```shell
   deplens --rules vendored.yaml .
   ```

   The output lists only the sources that your detectors find:

   ```plaintext
   deps.manifest [vendored-file · identified only]

   other/deps.manifest [vendored-file · identified only]
   ```

When your file has no checks, deplens runs no checks.
To add rule files on top of your base, use `--extend-rules`, for example `deplens --rules company-base.yaml --extend-rules team.yaml .`.

## Rule order and IDs

Before the scan, deplens combines the base rules and every `--extend-rules` file into one [ruleset](../GLOSSARY.md#rulesets):

- The base is the built-in rules, or your `--rules` file.
- Detectors run in this order: the base, then each extension in flag order, each in file order.
- With the built-in base, the built-in `python-compiled-requirements-lock` detector runs after all extensions.
- When several detectors match a file, the first one that recognizes it takes the file. A detector without an analyzer recognizes every file it matches.
- Two pairs of analyzers can share a file. Kubernetes workloads and GitOps sources can share a YAML file. A Terraform Glue job can share a file with Terraform providers. Both rules must match the path.
- For other files, such as `package.json`, your detector has no effect when a built-in detector recognizes the file first.
- Checks run in ID order.
- Each detector ID must be unique across all rule files, and so must each check ID. A detector and a check can share an ID.
- One rule never overrides another. A duplicate ID stops deplens before the scan, and the error names both files.

## Rule file keys

A rule file is one YAML document with a `rules` list of detectors, a `checks` list of checks, or both:

- An `--extend-rules` file can hold only checks. An empty file is an error.
- A `--rules` file must hold at least one detector.
- deplens reads each file path relative to the current directory. A comma is part of the file name, not a separator.
- deplens rejects any key that the tables below do not list, and stops before the scan with [exit status](json-output.md#exit-status) `1`.

### Detector keys

| Key | Required | Value |
| --- | --- | --- |
| `id` | Yes | A unique detector ID, without leading or trailing spaces. |
| `form` | Yes | One [source form](../GLOSSARY.md#source-classification), for example `manifest` or `vendored-file`. |
| `roles` | Yes | A list of one or more [source roles](../GLOSSARY.md#source-classification), each used once. |
| `filename-regex` | At least one selector | A Go regular expression that deplens matches against the file name, without its directory. The pattern can match any part of the name, so start it with `^` and end it with `$`, for example `'^deps\.manifest$'`. |
| `path-glob` | At least one selector | A pattern that deplens matches against the path relative to the scan root, for example `other/*.manifest`. |
| `analyzer` | No | A mapping with a `type` key and the keys that this type accepts. See [Analyzer types](analyzer-types.md). Without it, deplens does not read the file and reports it as `identified only`. |
| `package-type` | No | The `package_type` value for each dependency reference that the analyzer returns without one. deplens logs a warning for an unknown value and keeps it. |
| `generate` | No | List of output formats. Use `[python-requirements, maven-pom]` for both formats or `[python-requirements]` for Python alone. A `yaml` analyzer with `groups` reads each entry as a Python requirement, so it supports only `python-requirements`. See [Dependency source generation](generation.md). |

When a detector has both selectors, a file must match both.

In `path-glob`, separate directories with `/`. A `**` segment matches zero or more directories. Other segments use the Go `path.Match` syntax: `*` matches any characters except `/`, and `?` matches one character.
When no detector reports a file, deplens also matches `path-glob` against its path through a [linked folder](dependency-coverage.md#linked-folders).

### Check keys

A custom check uses one of the [evaluator types](#evaluator-types) with your own `id`, `summary`, `severity`, and `remediation`.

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

## Related topics

- [Analyzer types](analyzer-types.md), for the keys of each analyzer
- [Checks](checks.md), for what each check reports and when it skips
- [Dependency coverage](dependency-coverage.md), for the built-in detectors and their IDs
- [Coverage presets](coverage-presets.md), to turn off the detectors that your software composition analysis (SCA) scanner covers
- [Dependency source generation](generation.md), for the `generate` key
- [Glossary](../GLOSSARY.md), for detector, check, source form, and source role

## Troubleshooting

### Error: `field <key> not found`

The rule file has a key that deplens does not accept, often a typo.
To fix it, compare the key with [Rule file keys](#rule-file-keys).

### Error: `unsupported value "<type>"`

The `analyzer` or `evaluator` type does not exist.
To fix it, use a type from [Analyzer types](analyzer-types.md) or [Evaluator types](#evaluator-types).

### Error: `invalid value "<value>"`

A `form`, `roles`, or `generate` value is not one that deplens accepts, often a typo such as `declares` for `declaration`.
To fix it, use a value from [Detector keys](#detector-keys).

### Error: `rules: must contain at least one rule`

The `--rules` file has checks but no detectors. It replaces the built-in rules, so it needs at least one detector.
To add only checks, pass the file with `--extend-rules`.

### Error: `duplicate detector ID "<id>"`

Two rule files define a detector with the same ID.
To fix it, rename your detector. To replace a built-in detector, see [Turn off a detector](#turn-off-a-detector).

### Error: `unknown detector ID "<id>"`

No detector in this scan has the ID that you passed to `--disable-rule`.
To fix it, check the spelling and case. With `--rules`, use only IDs from your file.

### Error: `expected at most one path argument`

A flag comes after the scan path.
To fix it, put all flags before the path.

### Error: `parse rules from <file>: EOF`

The `--extend-rules` file is empty.
To fix it, add a detector or a check, or remove the flag.

### Error: `extension must contain at least one rule or check`

The `--extend-rules` file has only empty lists, for example `rules: []`.
To fix it, add a detector or a check, or remove the flag.
