# Dependency visibility

deplens describes dependency sources in a source tree and gaps in how another tool analyzes them.
This glossary defines the terms that rules, Go APIs, JSON, CLI text, tests, and documentation use.

## Language

### Core terms

**Dependency source**:
A file that can identify, declare, constrain, resolve, configure, use, or inventory dependencies.
A manifest and a lockfile are **source forms** of a dependency source, not synonyms for it.
_Avoid_: Dependency file, manifest

**Detector**:
A rule that selects candidate files with **selectors** and can analyze their content with an **analyzer**.
Each detector has a stable `id`, exactly one **source form**, and one or more **source roles**.

**Selector**:
A path-based test, `filename-regex` or `path-glob`, that picks candidate files for a **detector**.
When a detector has both selectors, a file must match both, and a match does not mean that the content is recognized.

**Analyzer**:
The content-aware logic of a **detector** that recognizes a source, sets its **presence** and **extraction**, extracts **dependency references**, and emits **diagnostics**.
_Avoid_: Parser

**Dependency reference**:
One dependency value obtained from a **dependency source**.
Its `raw` field keeps a source-facing representation for display and traceability, and the [dependency reference specification](docs/dependency-reference.md) defines the other fields.

**Project identity**:
A local project that a **dependency source** declares, with its name, version, and kind, for example an editable root in `uv.lock`.
deplens reports it in the `projects` array, separately from **dependency references**. The [dependency reference specification](docs/dependency-reference.md#project-identities) lists the fields.

**Diagnostic**:
A structured warning or error with a `severity`, a stable kebab-case `code`, and a human-readable `message`.

### Rulesets

**Ruleset**:
The **detectors** and **checks** that one scan uses: the built-in definitions or a replacement file, plus any **extensions**, minus any exclusions.

**Extension**:
A YAML file that appends **detectors**, **checks**, or both to a **ruleset**.
It cannot replace or override a definition that the ruleset already has.

### Checks

**Check**:
A definition that evaluates a repository-wide policy, such as a missing lockfile, after all **dependency sources** are found.
Each check has a stable `id`, a severity, a remediation, and an **evaluator**.

**Evaluator**:
The logic of a **check** that reads repository evidence and produces **check runs** and **findings**.

**Project root**:
The directory of one project in the scanned tree, relative to the scan root, where `.` is the scan root itself.
Each **check run** and **finding** is about one project root.

**Check run**:
The record that a **check** ran for one **project root**, with the status `completed`, `skipped`, or `failed`.

**Finding**:
A policy problem that a **check** reports for one **project root**, with a severity from `info` to `critical` and a remediation.
The human output calls findings *policy findings*, for example `Found 1 policy finding:`.

### Coverage

**Target SCA tool**:
The software composition analysis tool whose dependency coverage is being assessed.

**Coverage preset**:
A named list of **detectors** for source formats that one **target SCA tool** can analyze: `snyk`, `socket`, `syft`, or `trivy`.
Excluding a preset leaves the detectors that can find **source coverage gaps** for that tool.

**Source coverage gap**:
A **dependency source** that deplens recognizes but the **target SCA tool** cannot analyze.
_Avoid_: Unsupported dependency

**Reference coverage gap**:
A **dependency reference** that deplens finds but an actual scan by the **target SCA tool** omits.
_Avoid_: Unsupported dependency source

**Generated dependency source**:
A **dependency source** that deplens produces from declarations or other **dependency references** in an original source.
Dependency tools, including a **target SCA tool**, can consume it, but generation does not mean that dependency versions are resolved.

**Independent dependency group**:
A set of dependency declarations within a source that belongs to its own environment.
Different groups can have incompatible requirements, such as jobs that use different versions of the same package.

**Repository inventory**:
The **dependency sources** and **dependency references** that deplens observes in one repository revision, within the scope of the scan configuration and supported analysis.

### Source classification

**Source form**:
The physical or syntactic form of a **dependency source**.
Each source has exactly one form, independent of its **source roles**:

- `manifest`
- `requirements`
- `lockfile`
- `constraint-file`
- `checksum-file`
- `version-catalog`
- `workspace-definition`
- `build-definition`
- `automation-definition`
- `deployment-definition`
- `tool-config`
- `source-code`
- `markup`
- `vendored-file`
- `other`

**Source role**:
A semantic purpose of a **dependency source**.
Each source has one or more roles, for example `go.mod` is a `manifest` with the `declaration`, `constraint`, and `resolution` roles:

- `declaration`: declares **dependency references**.
- `constraint`: limits acceptable versions or origins.
- `resolution`: records selected dependency versions or revisions.
- `integrity`: records hashes, checksums, or integrity metadata.
- `configuration`: configures dependency tooling or behavior.
- `workspace`: defines project or package membership.
- `usage`: refers to a dependency in code, markup, automation, or deployment content.
- `inventory`: records observed, installed, or vendored dependencies.

### Analysis state

**Presence**:
Whether the **analyzer** determined that a **dependency source** has **dependency references**:

- `unknown`: the analyzer cannot determine whether references exist.
- `absent`: the analyzer determined that no references exist.
- `present`: references are known to exist.

**Extraction**:
How far the **analyzer** extracted the **dependency references** of a source:

- `unsupported`: extraction was not attempted or is not implemented.
- `complete`: extraction completed for the scope that the analyzer defines.
- `partial`: some references were returned, but analysis was incomplete.
- `failed`: analysis failed and no usable references were returned.

Only these **presence** and **extraction** pairs are valid: `unknown`/`unsupported`, `unknown`/`failed`, `absent`/`unsupported`, `absent`/`complete`, `present`/`unsupported`, `present`/`complete`, and `present`/`partial`.

### Dependency fields

The [dependency reference specification](docs/dependency-reference.md) is the complete reference for these fields.

**`version`**:
The selected version or revision of a **dependency reference**, usually from a lockfile.
_Avoid_: `resolved_version`

**`version_constraint`**:
A declaration range or exact declaration specifier from the source.

**`source_group`**:
The logical section or group of the source, such as `dependencies`, `devDependencies`, or `project.optional-dependencies.dev`.

**`origin_kind`**:
How a dependency is obtained: `registry`, `git`, `path`, `url`, or `workspace`.

**`relationship`**:
Whether a **dependency reference** is `direct`, `transitive`, or `inconclusive`.

**`scope`**:
The dependency scope, when known: `runtime`, `development`, `test`, `build`, or `optional`.

### CLI

**`--show-without-dependencies`**:
The CLI flag that adds **dependency sources** whose **presence** is `absent` to the detailed human-readable output.
It does not change the scan or the JSON output.
**Dependency sources** with **project identities** appear in that output without the flag.
