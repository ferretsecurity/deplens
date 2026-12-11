# Custom rules

`deplens` is driven by a YAML ruleset. Detector rules describe which files are dependency sources and how to analyze them. Check rules evaluate repository-wide policies after all sources have been found. Here is a small ruleset that extracts Go modules and checks that `go.sum` exists when needed:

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

Pass a ruleset with `deplens --rules rules.yaml .`. A custom file replaces all built-in detectors and checks; it does not extend them. Rules use strict validation, so unknown fields and unsupported analyzer or evaluator types are rejected. See the [built-in rules](../internal/analyze/default_rules.yaml) for complete examples and the [glossary](../GLOSSARY.md) for terms such as forms, roles, presence, and extraction.

Use `--extend-rules` to keep the built-ins and append company or team definitions:

```shell
deplens --extend-rules company.yaml --extend-rules team.yaml .
deplens --rules company-base.yaml --extend-rules team.yaml .
```

Each occurrence takes one path relative to the current working directory. Put flags before the scan path. Commas are part of filenames, not separators.

An extension uses the same strict YAML schema and contains one document with `rules`, `checks`, or both. A check-only extension is valid; an empty extension is not. A replacement base still requires at least one detector. The base's detectors run first, followed by extensions in flag order and detectors in document order. The first detector that recognizes a file wins. Checks run in stable ID order.

Detector IDs must be unique across the base and all extensions. Check IDs must also be unique, but a detector and a check may share an ID. Definitions never silently override one another. Invalid definitions and ID collisions fail before scanning, with the file origin and definition ID in the error.

Use exact, case-sensitive IDs to remove detectors or checks after composition:

```shell
deplens --disable-rule go-sum --disable-check dependency-source-codeowners-missing .
deplens --disable-rule js --extend-rules company-replacement.yaml .
```

Each exclusion takes one ID. Wildcards, comma lists, and analyzer names are not selectors. Repeated exclusions are harmless. IDs must exist in the combined base and extensions; a built-in ID omitted from a custom base is unknown. Exclusions apply last regardless of flag order. Invalid definitions and duplicate IDs still fail even if excluded. A replacement detector must use a different ID; surviving detectors keep their order and first-recognized behavior.

Disabled checks produce no runs or findings and do not change detection. Explicit detector exclusions can remove evidence required by a policy evaluator. Affected checks report a `detector-disabled` skip in human and JSON output. The skip names the removed prerequisite IDs and the project root, or the scan root when deplens cannot find a project root. This also applies to custom checks using the same evaluator.

Prerequisites include manifest discovery, accepted lockfile alternatives, package-manager evidence, and workspace ownership. Skips are conservative: removing an accepted alternative or competing manager detector skips the affected evaluator even if another lockfile or custom replacement survives. Unrelated evaluators continue. CODEOWNERS still checks surviving sources; when explicit exclusions leave no sources, it reports a skip. Missing detectors in a custom base alone do not cause exclusion skips.

Removing every detector or check is valid. JSON retains empty arrays and the existing schema. Findings and skips keep a successful exit status; configuration errors fail before scanning.

## Generate dependency sources

Generation is opt-in and works without a vendor preset. The built-in `python-setup-cfg`, native Terraform, Python CDK, and TypeScript CDK Glue detectors are eligible. Custom YAML rules can opt in with `generate: python-requirements` and grouped extraction:

```yaml
rules:
  - id: company-workflows
    package-type: pypi
    form: automation-definition
    roles: [declaration, constraint]
    filename-regex: '^workflow\.yaml$'
    generate: python-requirements
    analyzer:
      type: yaml
      groups:
        query: '.workflows[]'
        name-query: '.name // $key'
        dependencies-query: '.configuration.python.dependencies'
```

The group query uses embedded jq and may select a root or nested list or mapping, including quoted keys and filters. It must select existing nodes from the source document; construction, merging, and reshaping are rejected. The name and dependency queries run relative to each selected group. For mapping values, `$key` contains the selected mapping key, so `name-query: '$key'` can name groups without a separate field.

Unique safe names are used unchanged. Unsafe filename characters are converted to `-`. Missing names, duplicate names, and names that collide after conversion receive a deterministic source-location suffix. Reports retain the original name. Generated files stay beside their source, and groups selected through filters keep their original source locations rather than their result positions.

Run generation with:

```shell
deplens --extend-rules company.yaml --generate python-requirements .
```

In CI, add `--overwrite-generated` when the workspace may contain output from an earlier run:

```shell
deplens --extend-rules company.yaml --generate python-requirements --overwrite-generated .
```

Without the overwrite flag, a rerun refuses the existing destination:

```shell
deplens --extend-rules company.yaml --generate python-requirements .
```

Example output, with exit status 1:

```plaintext
error: generated destination already exists: workflow.yaml-daily.generated-requirements.txt
```

The explicit rerun replaces that planned file and reports the result:

```shell
deplens --extend-rules company.yaml --generate python-requirements --overwrite-generated .
```

Example output, trimmed to the generation report:

```plaintext
Generated 1 requirements file:
  workflow.yaml (daily) -> workflow.yaml-daily.generated-requirements.txt
```

Without `--generate`, the same command only scans. With generation enabled, a `daily` group in `workflow.yaml` produces `workflow.yaml-daily.generated-requirements.txt` beside the source. Each group gets a separate file. Names, version constraints, extras, and environment markers retain their declaration text. Local paths, URLs, Git requirements, pip options, included files, and malformed requirements fail generation.

Generation validates every selected source and destination before it writes. Missing dependency fields and empty lists are reported as separate successful skips. Existing destinations cause an error and remain unchanged unless `--overwrite-generated` is set. Overwrite replaces only the files planned by the current run. It does not follow destination symlinks, delete stale outputs, or provide a cross-file transaction if a filesystem write fails after writing starts. Generated paths in JSON are relative to the absolute scan `root`, so CI can resolve them with `root + path`. Poetry, uv, built-in detectors without explicit eligibility, disabled rules, and previously generated requirements files do not generate output.

For per-group Socket and Snyk CI jobs that use those JSON paths, see [Scan generated Python requirements in CI](generated-requirements-vendor-ci.md). That page also covers zero-output handling, separate Python environments, live vendor acceptance status, and exact fixtures.

### Generate from setup.cfg

Run `deplens --generate python-requirements .` before scanning the generated requirements with your dependency tool. The built-in `python-setup-cfg` rule exports each declaration key separately:

| Declaration | Group and filename suffix |
| --- | --- |
| `[options] install_requires` | `options.install_requires` |
| `[options] setup_requires` | `options.setup_requires` |
| `[options.extras_require] dev` | `options.extras_require.dev` |

For example, runtime requirements produce `setup.cfg-options.install_requires.generated-requirements.txt`. Build requirements and every optional extra get independent files. An extra contains only its own declarations. It does not include runtime dependencies or activate the extra for installation. These files describe declaration sets, not complete install environments. Scan each set separately so incompatible constraints are not silently combined.

Declaration text, constraints, requirement extras, and multiline environment markers are preserved. Inline semicolons separate requirements according to the existing setup.cfg extraction rules. Use multiline values for environment markers. Missing keys and empty values produce structured `missing` and `empty` outcomes without files. The extras section itself gets a zero-output outcome when missing or empty.

Generation validates the complete selected declaration text, including entries that ordinary extraction skips. Unresolved `file:` directives, interpolation, malformed requirements, URL/path requirements, and unsupported extra-key conditions block the whole export before writes. deplens does not read included requirements, execute setup code, install packages, resolve versions, or access the network. Ordinary scans do not write files.

### Generate from Glue and Databricks

The built-in `terraform.aws_glue_job.python` detector reads native `.tf` files and creates one group per `aws_glue_job` resource. It reads `--additional-python-modules` from `default_arguments` and `non_overridable_arguments`; a non-overridable value wins when both maps declare it. An omitted `--job-language` means Python, while a literal `scala` value excludes the job. Variables and other expressions are not evaluated. A dynamic language, modules value, relevant argument map, or installer option blocks generation before any files are written. Dynamic unrelated arguments do not block literal module extraction.

Git, URL, wheel, path, requirements-file, and custom-repository declarations are unsupported. Missing and empty module lists remain successful skips. Generated files describe the Terraform declarations, not the complete packages installed in a deployed Glue runtime.

For example, an ordinary scan of two Terraform Glue jobs reports their dependencies without writing files:

```plaintext
jobs.tf [source-code · 3 dependencies]
```

Explicit generation writes each job separately:

```plaintext
Generated 2 requirements files:
  jobs.tf (daily) -> jobs.tf-daily.generated-requirements.txt
  jobs.tf (legacy) -> jobs.tf-legacy.generated-requirements.txt
```

The built-in `typescript.cdk.aws_glue_job.python` detector is also eligible. Every statically readable Glue `CfnJob` is exported separately, using its construct ID when available. Duplicate or unreadable IDs use the same location-based disambiguation as YAML groups. If deplens cannot statically evaluate the properties or Python module declaration of a selected job, generation fails before it writes any planned file. deplens never executes CDK code.

Databricks bundle `.yaml` and `.yml` files are detected by their `resources.jobs.*.tasks` content, regardless of the filename or directory.
deplens reports a YAML file that it cannot parse as a failed source only when the file contains `resources:`, `jobs:`, and `tasks:` keys.
It does not report other unparseable YAML, such as Helm templates.
Each base or target-specific task is a separate group.
Generated names include the base or target scope, job key, and task key.
deplens reads literal `libraries[].pypi.package` and `libraries[].maven.coordinates` values.
Select one output format per command with `--generate python-requirements` or `--generate maven-pom`.
Maven outputs are independent sibling directories ending in `.generated-maven`, each containing a standard `pom.xml`; supported `groupId:artifactId` exclusions are preserved.
deplens does not generate an aggregator POM.

Invalid Python declarations block only Python generation, and invalid Maven declarations block only Maven generation. Git, wheel, URL, path, custom repository, variable, requirements-file, JAR, and malformed declarations are reported. The scanner does not follow bundle includes, resolve variables, or merge base and target settings. Each output describes only the declarations in that source, task, and scope, not a complete deployed environment.

For example, a copy of the `testdata/databricks/bundle-renamed` fixture in `bundle-root` scans as one source with two task groups:

```shell
deplens bundle-root
```

Example output, trimmed:

```plaintext
Root: /workspace/bundle-root

Found 1 dependency source:

config/anything.yaml [manifest · 4 dependencies]
  base-analytics-ingest:
    - requests>=2.32
    - org.example:metrics:1.0.0
  target-production-analytics-ingest:
    - urllib3<3
    - org.example:warehouse:2.0.0
```

Generate Python requirements:

```shell
deplens --generate python-requirements bundle-root
```

Example output, trimmed to the generation report:

```plaintext
Generated 2 requirements files:
  config/anything.yaml (base-analytics-ingest) -> config/anything.yaml-base-analytics-ingest.generated-requirements.txt
  config/anything.yaml (base-analytics-no-libraries) skipped: missing dependencies
  config/anything.yaml (target-production-analytics-ingest) -> config/anything.yaml-target-production-analytics-ingest.generated-requirements.txt
```

Generate Maven POM files:

```shell
deplens --generate maven-pom bundle-root
```

Example output, trimmed to the generation report:

```plaintext
Generated 2 Maven POM files:
  config/anything.yaml (base-analytics-ingest) -> config/anything.yaml-base-analytics-ingest.generated-maven/pom.xml
  config/anything.yaml (base-analytics-no-libraries) skipped: missing dependencies
  config/anything.yaml (target-production-analytics-ingest) -> config/anything.yaml-target-production-analytics-ingest.generated-maven/pom.xml
```

For example, an ordinary scan of two TypeScript Glue jobs reports one source:

```plaintext
jobs.ts [source-code · 3 dependencies]
```

Explicit generation adds one file per job without a vendor preset:

```plaintext
Generated 2 requirements files:
  jobs.ts (legacy) -> jobs.ts-legacy.generated-requirements.txt
  jobs.ts (daily) -> jobs.ts-daily.generated-requirements.txt
```

Python CDK sources also produce one file per matching `aws_glue.CfnJob`. When the construct ID is a static string, deplens uses it as the group name. Otherwise, it uses the call location. Aliases, multiline calls, reused argument dictionaries, duplicate IDs, and incompatible requirements remain separate. If any selected job cannot be read completely, generation fails before writing files. deplens parses source text only. It does not import or execute Python code.

For example, two constructs named `daily` and `legacy` in `jobs.py` change the output from a normal scan with no file writes:

```plaintext
jobs.py [source-code · 2 dependencies]
```

to an explicit generation report:

```plaintext
Generated 2 requirements files:
  jobs.py (legacy) -> jobs.py-legacy.generated-requirements.txt
  jobs.py (daily) -> jobs.py-daily.generated-requirements.txt
```

Example output changes from an ordinary scan:

```plaintext
workflow.yaml [automation-definition · 2 dependencies]
```

to an explicit generation report:

```plaintext
Generated 2 requirements files:
  workflow.yaml (daily) -> workflow.yaml-daily.generated-requirements.txt
  workflow.yaml (legacy) -> workflow.yaml-legacy.generated-requirements.txt
```

## Vendor coverage presets

Use `deplens --extend-rules company.yaml --exclude-preset socket --disable-rule python-poetry-lock --disable-check javascript-npm-lockfile-missing .` to focus on source coverage gaps. Combine `--exclude-preset snyk --exclude-preset socket` for their union. Presets match IDs after composition; use new IDs for custom replacements. They skip affected checks and leave unrelated checks running.

The offline lists are the 2026-09-17 research snapshot, with 43 Snyk Open Source IDs and 41 Socket SCA IDs. Coverage may require vendor flags, restoration, builds, or documented adapters. A preset does not validate your actual vendor scan or its dependency reference coverage. See [membership, required setup, and full research evidence](coverage-presets.md).
