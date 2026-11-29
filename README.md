# deplens

`deplens` is a command-line tool that finds dependency sources in a directory tree. It recognizes manifests, lockfiles, build definitions, CI workflows, deployment files, tool configuration, vendored files, and other places where a project declares or uses dependencies.

It also runs policy checks, such as finding a missing lockfile, conflicting JavaScript lockfiles, or a dependency source without a CODEOWNER.

The scan is local and deterministic, self-contained, `deplens` makes no network calls and does not scan dependencies for vulnerabilities.

Scans skip named pipes, sockets, devices, and symlinks to these files before reading them or using them as project evidence. Symlinks to regular files keep their scan-relative paths, and broken matching symlinks retain read-failure diagnostics. Scans do not traverse symlink directories. CODEOWNERS policy inputs keep their separate rules and require a regular file, rejecting symlinks.

Dependencies are not always declared in one manifest. A repository can reference them from Dockerfiles, CI workflows, version catalogs, source code, and many ecosystem-specific files. `deplens` gives you one inventory across the whole repository and reports policy problems that can be checked without contacting an external service.

## Installation

Building from source requires Go 1.27.3 or newer and a C compiler for Tree-sitter.

Install the latest version with Go:

```bash
go install github.com/ferretsecurity/deplens/cmd/deplens@latest
```

Or build it from a local checkout:

```bash
go build ./cmd/deplens
```

## Usage

Scan the current directory:

```bash
deplens .
```

The path is optional and defaults to the current directory. Common options are:

```text
--json                         Emit machine-readable JSON
--rules rules.yaml             Replace the built-in ruleset
--extend-rules company.yaml    Append detectors and checks, repeatable
--exclude-preset NAME         Exclude snyk or socket source coverage, repeatable
--disable-rule ID              Exclude one detector ID, repeatable
--disable-check ID             Exclude one policy check ID, repeatable
--ignore dist,build,vendor     Replace the default ignored directories
--show-without-dependencies    Include sources confirmed to contain no dependencies
--generate python-requirements Generate requirements from eligible grouped sources
--overwrite-generated          Replace intended generated files after full preflight
```

Run `deplens --help` to see the complete command usage.

## Output

By default, `deplens` prints each dependency source, its type, and any dependencies it could extract. Policy findings appear after the inventory with a suggested remediation:

```text
Root: /work/example

Found 2 dependency sources:

Dockerfile [deployment-definition · 1 dependency]
  FROM:
    - ubuntu@22.04

package.json [manifest · 1 dependency]
  dependencies:
    - express@^5.1.0

Found 1 policy finding:

package.json [medium] npm project has dependencies but no npm lockfile
  check: javascript-npm-lockfile-missing
  expected: package-lock.json or npm-shrinkwrap.json
  remediation: Run `npm install` and commit the generated lockfile.
```

Use `--json` for machine-readable format. JSON output includes the detected sources, extracted dependency references, check runs, findings, and diagnostics. Findings do not change the successful exit status. See the [dependency reference specification](docs/dependency-reference.md) for the dependency object fields, values, and omission rules.

DepLens recognizes `Dockerfile`, `Dockerfile.*`, `Dockerfile_*`, `Dockerfile-*`, `*.Dockerfile`, `Containerfile`, and the same suffix variants for `Containerfile` in any directory, regardless of case. It skips `.dockerignore` sidecars.

In Dockerfiles, deplens extracts base images, external `COPY --from` images, and literal packages from `RUN apt install`, `apt-get install`, `apk add`, and `pip install`, including `python -m pip install`. It also extracts registry packages from `npm install`, `npx`, and Corepack `prepare`, `use`, and `install` commands. Unresolved npm arguments and unsupported npm options or specifiers produce partial extraction diagnostics. It reads shell commands and JSON argument arrays without running them. Package pins appear in `version_constraint`. Heredoc data is ignored. An unknown option or a shell expansion with ambiguous arguments ends extraction for that command.

Python requirements distinguish registry packages, local paths, direct URLs, and Git references through `origin_kind`. Local paths and bare URLs do not invent package names or version constraints. Editable installs retain `attributes.editable: "true"`. Unsupported requirement syntax remains in `raw` with a warning and partial extraction.

JSON sources also include `lockfiles`, the paths of corresponding candidate lockfiles in the same scan. An empty array means no candidate was found for a supported manifest. `null` means no mapping was established. The mapping includes competing lockfiles and supported workspace relationships. It does not identify the package manager used by a build or prove that a shared lockfile resolves every member dependency.

The pnpm lockfile analyzer reads root importer declarations, older top-level declarations, and the `packages` store. It separates selected versions from peer context, normalizes npm alias names, and records `link:` and `file:` resolutions as local paths. A `workspace:` declaration resolved through `link:` has workspace origin. Matching store entries are omitted by normalized name and version, while separate importer declarations stay visible. See [pnpm lockfile attributes](docs/dependency-reference.md#pnpm-lockfile-attributes).

DepLens reports npm `overrides` in the `package.json` that declares them. Each override has source group `overrides` and relationship `inconclusive`. npm applies these constraints when that manifest is the install project root. An override alone does not install a package or trigger a missing-lockfile finding. Lockfiles report resolved versions separately. For nested or version-qualified selectors, the `override_path` attribute stores the selector chain as a JSON array string. A `$name` replacement keeps the referenced dependency name in `spec_reference`.

JavaScript `package.json` references using `catalog:` resolve through the owning pnpm workspace's `pnpm-workspace.yaml` or `pnpm-workspace.yml`, the owning Yarn project's `.yarnrc.yml`, or the Bun project's root `package.json`. Catalog resolution, candidate lockfile mapping, and checks share the workspace membership rules. A matching exclusion takes precedence over an inclusion regardless of order. Resolution runs even when policy checks are disabled. The scan emits only referenced catalog entries.

Resolved references keep the original `raw` declaration and add the catalog target's origin, version constraint, and VERS where supported. Their attributes include `catalog_name`, `catalog_source`, and `catalog_specifier`. Catalog path targets remain relative to the catalog configuration. Missing, ambiguous, malformed, or unsupported targets preserve the reference and produce partial extraction with a diagnostic. Bun requires a `workspaces` field. It uses `workspaces.catalog` and `workspaces.catalogs` when either is present, and otherwise reads the top-level catalog fields. Root overrides can also use these catalogs. Bun and pnpm treat `catalog:` and `catalog:default` as aliases. Yarn uses `catalog:` for `catalog` and `catalog:default` for the separate `catalogs.default` table.

Maven `pom.xml` extraction includes root and profile `dependencies` and `dependencyManagement` sections. Profile source groups include the profile ID, such as `profiles.benchmark.dependencies`. Profile references carry `profile` and `conditional` attributes, plus activation XML when declared. Deplens records every profile without deciding which profiles are active. Profile properties override root properties only within that profile. See [Maven profile references](docs/dependency-reference.md#maven-profiles) for the attribute format.

## Python declarations

The built-in `python-pyproject` detector reads static project, optional, build-system, dependency-group, and Poetry dependencies. It also recognizes `project.dynamic` declarations for `dependencies` and `optional-dependencies`. Setuptools `tool.setuptools.dynamic` file declarations accept a path or a list of paths, including separate files for optional groups. Paths resolve from the manifest directory and must stay within the scan root. Referenced files must be regular files. Symlinks cannot escape the root.

These files support package names, extras, version constraints, environment markers, comments, and blank lines. Pip options, recursive includes, direct URLs, unsupported backend declarations, missing files, and malformed declarations produce diagnostics. Usable references remain in the result with partial extraction. If none can be extracted, the source reports unknown presence and failed extraction. See the [dynamic pyproject fixture](testdata/python/pyproject-dynamic-files/pyproject.toml) for an example.

The `python-setup-py` detector reads literal dependency lists and extra dictionaries. Variables, calls, comprehensions, and other expressions remain unresolved, even when a variable has a nearby literal assignment. Literal references remain available, and unresolved keywords produce diagnostics and partial or failed extraction. Empty literal declarations report absent presence and complete extraction. Deplens never executes Python, imports a package, or runs a build backend.

## Rules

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

Pass a ruleset with `deplens --rules rules.yaml .`. A custom file replaces all built-in detectors and checks; it does not extend them. Rules use strict validation, so unknown fields and unsupported analyzer or evaluator types are rejected. See the [built-in rules](internal/analyze/default_rules.yaml) for complete examples and the [glossary](docs/glossary.md) for terms such as forms, roles, presence, and extraction.

Use `--extend-rules` to keep the built-ins and append company or team definitions:

```bash
deplens --extend-rules company.yaml --extend-rules team.yaml .
deplens --rules company-base.yaml --extend-rules team.yaml .
```

Each occurrence takes one path relative to the current working directory. Put flags before the scan path. Commas are part of filenames, not separators.

An extension uses the same strict YAML schema and contains one document with `rules`, `checks`, or both. A check-only extension is valid; an empty extension is not. A replacement base still requires at least one detector. The base's detectors run first, followed by extensions in flag order and detectors in document order. The first detector that recognizes a file wins. Checks run in stable ID order.

Detector IDs must be unique across the base and all extensions. Check IDs must also be unique, but a detector and a check may share an ID. Definitions never silently override one another. Invalid definitions and ID collisions fail before scanning, with the file origin and definition ID in the error.

Use exact, case-sensitive IDs to remove detectors or checks after composition:

```bash
deplens --disable-rule go-sum --disable-check dependency-source-codeowners-missing .
deplens --disable-rule js --extend-rules company-replacement.yaml .
```

Each exclusion takes one ID. Wildcards, comma lists, and analyzer names are not selectors. Repeated exclusions are harmless. IDs must exist in the combined base and extensions; a built-in ID omitted from a custom base is unknown. Exclusions apply last regardless of flag order. Invalid definitions and duplicate IDs still fail even if excluded. A replacement detector must use a different ID; surviving detectors keep their order and first-recognized behavior.

Disabled checks produce no runs or findings and do not change detection. Explicit detector exclusions can remove evidence required by a policy evaluator. Affected checks report a `detector-disabled` skip in human and JSON output, naming the removed prerequisite IDs and an identifiable project root, or the scan root when discovery is unavailable. This also applies to custom checks using the same evaluator.

Prerequisites include manifest discovery, accepted lockfile alternatives, package-manager evidence, and workspace ownership. Skips are conservative: removing an accepted alternative or competing manager detector skips the affected evaluator even if another lockfile or custom replacement survives. Unrelated evaluators continue. CODEOWNERS still checks surviving sources; when explicit exclusions leave no sources, it reports a skip. Missing detectors in a custom base alone do not cause exclusion skips.

Removing every detector or check is valid. JSON retains empty arrays and the existing schema. Findings and skips keep a successful exit status; configuration errors fail before scanning.

### Generate dependency manifests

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

```bash
deplens --extend-rules company.yaml --generate python-requirements .
```

In CI, add `--overwrite-generated` when the workspace may contain output from an earlier run:

```bash
deplens --extend-rules company.yaml --generate python-requirements --overwrite-generated .
```

Without the overwrite flag, a rerun refuses the existing destination:

```text
$ deplens --extend-rules company.yaml --generate python-requirements .
error: generated destination already exists: workflow.yaml-daily.generated-requirements.txt
```

The explicit rerun replaces that planned file and reports the result:

```text
$ deplens --extend-rules company.yaml --generate python-requirements --overwrite-generated .
Generated 1 requirements file:
  workflow.yaml (daily) -> workflow.yaml-daily.generated-requirements.txt
```

Without `--generate`, the same command only scans. With generation enabled, a `daily` group in `workflow.yaml` produces `workflow.yaml-daily.generated-requirements.txt` beside the source. Each group gets a separate file. Names, version constraints, extras, and environment markers retain their declaration text. Local paths, URLs, Git requirements, pip options, included files, and malformed requirements fail generation.

Generation validates every selected source and destination before it writes. Missing dependency fields and empty lists are reported as separate successful skips. Existing destinations cause an error and remain unchanged unless `--overwrite-generated` is set. Overwrite replaces only the files planned by the current run. It does not follow destination symlinks, delete stale outputs, or provide a cross-file transaction if a filesystem write fails after writing starts. Generated paths in JSON are relative to the absolute scan `root`, so CI can resolve them with `root + path`. Poetry, uv, built-in detectors without explicit eligibility, disabled rules, and previously generated requirements files do not generate output.

For per-group Socket and Snyk jobs driven by those JSON paths, including zero-output handling and separate Python environments, see [Scan generated Python requirements in CI](docs/generated-requirements-vendor-ci.md). Live vendor acceptance status and exact fixtures are recorded there too.

### Generate from setup.cfg

Run `deplens --generate python-requirements .` before scanning the generated requirements with your dependency tool. The built-in `python-setup-cfg` rule exports each declaration key separately:

| Declaration | Group and filename suffix |
| --- | --- |
| `[options] install_requires` | `options.install_requires` |
| `[options] setup_requires` | `options.setup_requires` |
| `[options.extras_require] dev` | `options.extras_require.dev` |

For example, runtime requirements produce `setup.cfg-options.install_requires.generated-requirements.txt`. Build requirements and every optional extra get independent files. An extra contains only its own declarations. It does not include runtime dependencies or activate the extra for installation. These files describe declaration sets, not complete install environments. Scan each set separately so incompatible constraints are not silently combined.

Declaration text, constraints, requirement extras, and multiline environment markers are preserved. Inline semicolons separate requirements according to the existing setup.cfg extraction rules. Use multiline values for environment markers. Missing keys and empty values produce structured `missing` and `empty` outcomes without files. The extras section itself gets a zero-output outcome when missing or empty.

Generation validates the complete selected declaration text, including entries that ordinary extraction skips. Unresolved `file:` directives, interpolation, malformed requirements, URL/path requirements, and unsupported extra-key conditions block the whole export before writes. Deplens does not read included requirements, execute setup code, install packages, resolve versions, or access the network. Ordinary scans do not write files.

### Generate from Glue and Databricks

The built-in `terraform.aws_glue_job.python` detector reads native `.tf` files and creates one group per `aws_glue_job` resource. It reads `--additional-python-modules` from `default_arguments` and `non_overridable_arguments`; a non-overridable value wins when both maps declare it. An omitted `--job-language` means Python, while a literal `scala` value excludes the job. Variables and other expressions are not evaluated. A dynamic language, modules value, relevant argument map, or installer option blocks generation before any files are written. Dynamic unrelated arguments do not block literal module extraction.

Git, URL, wheel, path, requirements-file, and custom-repository declarations are unsupported. Missing and empty module lists remain successful skips. Generated files describe the Terraform declarations, not the complete packages installed in a deployed Glue runtime.

For example, an ordinary scan of two Terraform Glue jobs reports their dependencies without writing files:

```text
jobs.tf [source-code · 3 dependencies]
```

Explicit generation writes each job separately:

```text
Generated 2 requirements files:
  jobs.tf (daily) -> jobs.tf-daily.generated-requirements.txt
  jobs.tf (legacy) -> jobs.tf-legacy.generated-requirements.txt
```

The built-in `typescript.cdk.aws_glue_job.python` detector is also eligible. Every statically readable Glue `CfnJob` is exported separately, using its construct ID when available. Duplicate or unreadable IDs use the same location-based disambiguation as YAML groups. If a selected job's properties or Python module declaration cannot be evaluated statically, generation fails before writing any planned file; deplens never executes CDK code.

Databricks bundle `.yaml` and `.yml` files are detected by their `resources.jobs.*.tasks` content, regardless of the filename or directory. A YAML file that cannot be parsed is reported as a failed source only when it contains `resources:`, `jobs:`, and `tasks:` keys; other unparseable YAML, such as Helm templates, is not reported. Each base or target-specific task is a separate group. Generated names include the base or target scope, job key, and task key. Deplens reads literal `libraries[].pypi.package` and `libraries[].maven.coordinates` values. Select one output format per command with `--generate python-requirements` or `--generate maven-pom`. Maven outputs are independent sibling directories ending in `.generated-maven`, each containing a standard `pom.xml`; supported `groupId:artifactId` exclusions are preserved. There is no aggregator POM.

Invalid Python declarations block only Python generation, and invalid Maven declarations block only Maven generation. Git, wheel, URL or path, custom repository, variable, requirements-file, JAR/path, and malformed declarations are reported. The scanner does not follow bundle includes, resolve variables, or merge base and target settings. Each output describes only the declarations in that source, task, and scope, not a complete deployed environment.

```text
$ deplens bundle-root
Root: /workspace/bundle-root

Found 1 dependency source:

config/anything.yaml [manifest · 2 dependencies]
  ingest:
    - requests>=2.32
    - urllib3<3

$ deplens --generate python-requirements bundle-root
Generated 2 requirements files:
  config/anything.yaml (base-analytics-ingest) -> config/anything.yaml-base-analytics-ingest.generated-requirements.txt
  config/anything.yaml (target-production-analytics-ingest) -> config/anything.yaml-target-production-analytics-ingest.generated-requirements.txt

$ deplens --generate maven-pom bundle-root
Generated 2 Maven POM files:
  config/anything.yaml (base-analytics-ingest) -> config/anything.yaml-base-analytics-ingest.generated-maven/pom.xml
  config/anything.yaml (target-production-analytics-ingest) -> config/anything.yaml-target-production-analytics-ingest.generated-maven/pom.xml
```

For example, an ordinary scan of two TypeScript Glue jobs reports one source:

```text
jobs.ts [source-code · 3 dependencies]
```

Explicit generation adds one file per job without a vendor preset:

```text
Generated 2 requirements files:
  jobs.ts (daily) -> jobs.ts-daily.generated-requirements.txt
  jobs.ts (legacy) -> jobs.ts-legacy.generated-requirements.txt
```

Python CDK sources also produce one file per matching `aws_glue.CfnJob`. Deplens uses the construct ID as the group name when it is a static string and falls back to the call location when it is not. Aliases, multiline calls, reused argument dictionaries, duplicate IDs, and incompatible requirements remain separate. If any selected job cannot be read completely, generation fails before writing files. Deplens parses source text only. It does not import or execute Python code.

For example, two constructs named `daily` and `legacy` in `jobs.py` change the output from a normal scan with no file writes:

```text
jobs.py [source-code · 2 dependencies]
```

to an explicit generation report:

```text
Generated 2 requirements files:
  jobs.py (daily) -> jobs.py-daily.generated-requirements.txt
  jobs.py (legacy) -> jobs.py-legacy.generated-requirements.txt
```

Example output changes from an ordinary scan:

```text
workflow.yaml [automation-definition · 2 dependencies]
```

to an explicit generation report:

```text
Generated 2 requirements files:
  workflow.yaml (daily) -> workflow.yaml-daily.generated-requirements.txt
  workflow.yaml (legacy) -> workflow.yaml-legacy.generated-requirements.txt
```

### Vendor coverage presets

Use `deplens --extend-rules company.yaml --exclude-preset socket --disable-rule python-poetry-lock --disable-check javascript-npm-lockfile-missing .` to focus on source coverage gaps. Combine `--exclude-preset snyk --exclude-preset socket` for their union. Presets match IDs after composition; use new IDs for custom replacements. They skip affected checks and leave unrelated checks running.

The offline lists are the 2026-09-17 research snapshot, with 43 Snyk Open Source IDs and 41 Socket SCA IDs. Coverage may require vendor flags, restoration, builds, or documented adapters. A preset does not validate your actual vendor scan or its dependency reference coverage. See [membership, required setup, and full research evidence](docs/coverage-presets.md).


## Supported dependency sources

The 188 built-in detectors cover common package managers and languages as well as containers, CI systems, deployment tools, build systems, and infrastructure configuration. Some sources support full dependency extraction, while others can only be identified or checked for the presence of dependency references.

GitHub Actions workflows in `.github/workflows/*.yml` and `*.yaml` report external step actions, reusable workflows, and Docker images declared in steps, job containers, and services. Job and service image references identify the declaring field and preserve the image tag and digest when present. Images that depend on expressions produce a diagnostic.

DepLens reports external Go packages installed by literal `go install` commands in tab-prefixed recipes in `Makefile`, `makefile`, `GNUmakefile`, and `*.mk` files. It also checks GitLab CI's `script`, `before_script`, and `after_script` commands. Each direct build dependency preserves the package path and any literal version or query, including `latest`. DepLens reads each file independently and skips local paths and computed package arguments.

GitLab CI files named `.gitlab-ci.yml`, `.gitlab-ci.yaml`, `*.gitlab-ci.yml`, or `*.gitlab-ci.yaml` (including suffixed names such as `gitlab-ci-windows.yml`), and YAML files under `.gitlab/`, report job and hidden-template images, `default` images and services, and legacy top-level images and services. Images accept a string or a mapping with `name`; service lists accept both forms. Each reference identifies its declaring field and preserves tags and digests. Unresolved variables and unsupported image declarations produce diagnostics, while usable literal images remain in the result.

GitLab files are scanned independently, including local configuration fragments at these paths. DepLens does not fetch includes, expand variables or matrices, evaluate `extends`, or compute the effective pipeline. Custom include locations outside these patterns require a custom rule using `analyzer.type: gitlab-ci`. In job and template scripts, DepLens reports literal PyPI requirements from `pip install`, `pip3 install`, and `python -m pip install` as direct build dependencies. This includes `before_script` and `after_script` in jobs, defaults, and the legacy top-level fields. Each reference identifies its script field or array entry. The scanner skips computed package names and does not follow requirement files or commands inside other scripts.

GitHub references preserve the repository, any subpath, and the exact ref. Local references are omitted.

For npm v2 and v3 lockfiles, `package-lock.json` and `npm-shrinkwrap.json` entries with an explicit package name use that name as the package identity. When it differs from the installation name, `raw` and `attributes.declared_name` preserve the installation alias.

See [Dependency coverage](DEPENDENCY_COVERAGE.md) for the complete list of detectors and the capabilities available for each source.

Gradle Groovy and Kotlin builds retain literal `group:artifact` declarations, including dependencies whose versions come from a BOM. These references keep their configuration and scope, with no version or version constraint. Deplens does not resolve BOM versions.

Rich `version { ... }` closures are not interpreted, including literal or dynamic `strictly`, `require`, `prefer`, and `reject` declarations. Known dependency coordinates remain in the result, and a warning marks extraction as partial. Strings inside these closures do not become dependency references.

Gradle build definitions preserve dependency constraints separately from direct declarations. References inside `dependencies { constraints { ... } }` have `relationship: "inconclusive"` and a `source_group` such as `constraints.implementation`. A constraint does not establish that the project uses the module. Scope comes from the original configuration, so `constraints.api` retains runtime scope. A matching direct declaration remains a separate reference.

Gradle build files resolve library uses such as `implementation(libs.google.android.material)` through the owning build's default `gradle/libs.versions.toml`. The build file reports the Maven reference with its configuration, scope, and requested version. Versionless entries stay versionless, including when the build imports a BOM. The catalog also reports the declaration. Missing or ambiguous aliases produce an extraction diagnostic.

Gradle version catalogs report each `[plugins]` alias as a build-scoped `generic` reference. The plugin ID is the name. A literal version or a shared `version.ref` supplies the requested constraint. The relationship is `inconclusive` because the catalog can contain unused aliases.

Gradle version catalogs retain rich version tables in `raw` and `attributes` and report partial extraction. Rich versions leave `version`, `version_constraint`, and `vers` unset because their semantics cannot be represented as one shared constraint. Simple version strings keep their existing constraint normalization.

For Python `setup.cfg`, deplens extracts `install_requires`, `setup_requires`, and all `options.extras_require` entries. It supports inline semicolon-separated lists and indented continuation lines, including an initial inline requirement. Multiline requirements retain PEP 508 environment markers. Supported requirements include normalized names, version constraints, and extras while keeping the original requirement text. Commas stay inside version constraints. Use multiline values for environment markers, following [setuptools configuration syntax](https://setuptools.pypa.io/en/latest/userguide/declarative_config.html#specifying-values). `file:` directives and interpolation are not expanded, and comma-separated package lists are not supported.

Python requirements scans separate pip options from version constraints and resolve local `-r` includes, including lines with trailing comments. Repeated `--hash` values are preserved in the comma-separated `hashes` attribute. Editable requirements retain `editable: "true"`; Git, URL, and local path requirements retain their origin and source attributes. Named direct references in `pyproject.toml` also retain their source rather than becoming version constraints. Declarations that cannot be normalized remain available in `raw` without a guessed name or version constraint.

## Security scanning

We use [Snyk](https://snyk.io/) and [Socket](https://socket.dev/) to scan this repository's dependencies for security risks. We also use GitHub's [CodeQL](https://codeql.github.com/) to scan Go code and GitHub Actions workflows for security issues, and [Dependabot](https://docs.github.com/en/code-security/dependabot) to alert us to vulnerable dependencies and open pull requests for security and version updates.

CI job commands in GitLab, Travis, and GitHub Actions report npm registry packages from `npm install` (also `i` and `add`), `npx`, and `corepack prepare`, `use`, and `install`. Travis selects lifecycle commands and `jobs.include` or `matrix.include` entries in `.travis.yml` and `.travis.yaml`. GitHub selects workflow and composite-action `run` steps. References preserve package specifiers, npm alias targets, version constraints, and the declaring script field or array entry, and use direct build scope. For example, `npm install -g eslint@"<9.0"` reports `eslint` with constraint `<9.0`; `corepack prepare pnpm@8.15.9 --activate` reports `pnpm` with constraint `8.15.9`.

Extraction is static. DepLens does not execute commands, resolve variables, follow other scripts, or infer packages from `npm ci` and package-free `npm install`. Nonliteral arguments, unknown options, unsupported package specifiers, and shell syntax errors produce incomplete-extraction diagnostics. Literal packages already extracted remain available. GitHub supports the default shell and explicit `sh` or `bash`; other shell declarations produce diagnostics for npm commands. Versions remain constraints rather than resolved versions. Bare `npx` executables are treated as npm package names without looking up a package's binary aliases.
