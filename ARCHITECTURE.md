# Architecture

Contributors use this map to find where things live in the deplens code and what must stay true.
Update it when the code map, an invariant, or a boundary changes.

## Bird's eye view

`deplens` is a local Go CLI with three layers:

```plaintext
cmd/deplens
    argument parsing and output selection
        |
internal/analyze
    strict rules -> selection -> analysis -> repository relations -> checks
        |
internal/render
    human and JSON presentation
```

### Scan flow

For each regular file under the scan root, outside ignored directories:

1. Normalize its root-relative path to `/` separators.
1. Evaluate detectors in configured order.
1. Apply `filename-regex`, `path-glob`, or both; both must match when both exist.
1. If the detector has no analyzer, return an identified source with `unknown` presence and `unsupported` extraction.
1. Otherwise, read the file once and call `sourceAnalyzer.Analyze`.
1. Continue to later detectors when an analyzer does not recognize the content.
1. On recognition, apply the rule's default package type, derive the [`vers`](docs/dependency-reference.md#vers-normalization) field where supported, and return the first result.
1. Convert file read errors and analyzer errors to `unknown` + `failed` with an error diagnostic.

For two pairs of analyzers, the scanner reuses the same bytes to look for a second source.
After a Glue job, it checks for Terraform providers.
After Kubernetes workloads, it checks for GitOps sources, and vice versa.
The second detector must be enabled and match the path.
The CODEOWNERS check counts each path once.

The walk does not enter links to directories.
It records each link that leads to a directory inside the root, and each file that gave no source.

After the walk:

1. For each recorded file, match the `path-glob` detectors against its paths through one recorded link.
   `linked_folders.go` first drops the links that cannot change a result.
1. Sort source results by path, then detector ID.
1. Build ecosystem-specific project and workspace ownership from the sorted sources and their paths.
   Resolve used JavaScript catalog references through their owning workspace or project configuration before policy evaluation, including scans without checks.
1. Parse evaluator-specific policy inputs into repository facts.
1. Evaluate configured checks in stable check-ID order, then sort check runs and findings by project root and check ID.
1. When the caller requests generation, validate each source before writing its files.

## Code map

### `cmd/deplens`

`main.go` is the CLI entry point. Its `run` function parses arguments, builds the ruleset with `analyze.ComposeRules` and `Ruleset.Exclude`, and calls `analyze.Scan`. When `--generate` is set, it calls `analyze.Generate`. It then prints the result with `render.Human` or `render.JSON`. The default ignored directory names are in `defaultIgnoreDirs`.

### `internal/analyze`

```plaintext
scan.go              directory walker and public result types
rules.go             strict rule schema, validation, and dispatch
parser_factory.go    nested analyzer configuration factory
default_rules.yaml   embedded built-in detectors and checks
compose.go           base ruleset plus extension files
exclusions.go        disabled detectors, disabled checks, and presets
presets.go           coverage preset lists
findings.go          project ownership and check evaluators
checks.go            evaluator registration and check execution
generate.go          generation planning, preflight, and writes
*.go                 analyzer implementations
```

To add a detector or analyzer, follow [CONTRIBUTING.md](CONTRIBUTING.md#add-a-detector).

#### Repository relationships and checks

Checks run after the walk, because one analyzer sees only one file.

`checkEvaluators` in `checks.go` maps each evaluator type to its constructor. An evaluator names the detectors it needs and the project roots it checks. When one of those detectors is turned off, the evaluator returns `skipped` runs instead of checking.

JavaScript, pnpm, uv, and Cargo workspaces attach their member manifests to the project that owns them. A lockfile satisfies a check only for a compatible project that owns it. A lockfile in a parent directory is not enough.

The scanner also collects inputs for checks that detectors do not need. It keeps the content of every `pyproject.toml` from its single read, and `findings.go` parses uv projects from it, even when no detector recognized the file. The CODEOWNERS evaluator reads regular CODEOWNERS files from their standard locations, so ignored directories do not hide them. It reads them only when the scan found dependency sources.

#### Generation

Generation is an optional phase after scanning and checks. A source is eligible when its rule lists the requested format in `generate`.
The Databricks bundle rule lists both `python-requirements` and `maven-pom`.
The analyzer marks each group with its format so the generator validates only the selected groups.
If parsing fails before the analyzer returns groups, generation fails for either format.
For which sources can generate and what each file holds, see [Dependency source generation](docs/generation.md).

The generator checks each source independently before writing any of its files.
If validation fails, it reports the errors in `generation.outcomes` and continues with other sources.
The generator rejects the following inputs and destinations.

- partial or failed extraction
- malformed Python requirements
- destination collisions
- paths outside the scan root
- existing destinations, unless overwrite is enabled
- non-regular overwrite targets

Without overwrite, files are created with exclusive create semantics. With overwrite, each planned regular file is written to a temporary file in the destination directory and renamed over the old file. Writes are atomic per file, not across the whole generation set. The generator does not remove stale output and does not follow destination symlinks.

### `internal/render`

`render.go` holds the human and JSON renderers.

Human rendering reads `SourceAnalysis` directly. It does not infer state from dependency count. For which sources the human output hides, see [Source fields](docs/json-output.md#source-fields).

Human output renders findings after dependency sources and prints a generation report only when generation was requested.

### `testdata/`

Integration fixtures, one folder per ecosystem. `testdata/findings/` holds the fixtures for checks.

## Invariants

- `internal/analyze` imports neither `internal/render` nor `cmd/deplens`. `internal/render` imports only `internal/analyze` from this module.
- Every read of a scanned file goes through the scan root and requires a regular file.
- The scanner does not read a file whose real location is in an ignored directory, even when another file leads to it. CODEOWNERS files are the exception.
- Scanning does not access the network. Code outside tests imports no network package and no `os/exec`; `net/url` only parses URLs. The evaluator layer remains offline and does not invoke package managers.
- All result collections are initialized as empty slices so JSON emits `[]`, not `null`, for an empty scan.
- All selected groups in a source must pass validation before the generator writes any of its files. See [Generation](#generation).
- Findings and generation skips do not alter the CLI's successful exit status.
- Fingerprints use a dedicated fingerprint-format version plus the check ID, project root, and stable evidence. They are independent of the JSON output schema version, human wording, severity, and source location movement.

## Boundaries

### Rule files and Go code

```yaml
rules:
  - id: go-mod
    package-type: golang
    form: manifest
    roles: [declaration, constraint, resolution]
    filename-regex: '^go\.mod$'
    analyzer:
      type: go-mod
```

`loadRulesDocument` in `rules.go` rejects unknown keys and validates each rule before scanning starts. For the keys and their values, see [Rule file keys](docs/custom-rules.md#rule-file-keys).

Checks are compiled from the same strict document:

```yaml
checks:
  - id: javascript-npm-lockfile-missing
    summary: npm project has dependencies but no npm lockfile
    severity: medium
    evaluator:
      type: npm-lockfile-missing
    remediation: Run `npm install` and commit the generated lockfile.
```

For each evaluator type and its keys, see [Evaluator types](docs/custom-rules.md#evaluator-types). Evaluator invariants are implemented in Go, not configured in YAML:

- manager evidence
- dependency gating
- workspace ownership
- application-role requirements
- conflicting JavaScript lockfile families
- local Go replacements
- ownership matching
- ambiguity handling

For when a check run is skipped or failed, see [Check runs](docs/checks.md#check-runs).

### Scanner and analyzers

```go
type sourceAnalyzer interface {
    Analyze(path string, content []byte) (sourceAnalyzerResult, error)
}
```

`Analyze` returns a `sourceAnalyzerResult`, defined in `rules.go`. What it must return depends on the file:

| Case | `Analyze` returns |
| --- | --- |
| The file is not in the analyzer's format | `Recognized: false` and no error. The next detector whose selector matches tries the file. With none, deplens does not report the file. |
| The analyzer extracted every reference in its scope | `present`/`complete` and the references |
| The analyzer extracted some references but could not read part of the file | `present`/`partial`, the references, and a `warning` diagnostic |
| The file has references, but the analyzer does not extract them | `present`/`unsupported` |
| The file has no references | `absent`/`complete`, or `absent`/`unsupported` if the analyzer only checks presence |
| The analyzer cannot tell whether the file has references | `unknown`/`unsupported` |
| The analyzer cannot read or parse the file | An error, or `unknown`/`failed` with an `error` diagnostic. The scanner turns an error into `unknown`/`failed` with a `source-analysis-failed` diagnostic. |

If a result breaks these rules, for example `absent` with references, the scan stops with an error. For the human label of each pair, see [Analysis states](docs/json-output.md#analysis-states).

Constructors validate the analyzer configuration before scanning starts.

### Scan results and their consumers

The result types are in `scan.go`:

- `ScanResult`: the whole scan, which the [JSON output](docs/json-output.md) prints.
- `DependencySourceResult`: one dependency source.
- `SourceAnalysis`: the presence and extraction pair of a source.
- `DependencyGroup`: one independent dependency group, with its `State`.
- `DependencyReference`: one dependency reference. It keeps `Raw` and can add normalized fields.

The `Groups` and `Generate` fields of a source, and the `Format` and `Diagnostics` fields of a group, are internal scan-to-generation contracts and are not serialized. A group represents one independently writable unit, such as a Glue job or one selected YAML node. `Location` is stable source context, not a result index. For the group states, see [Generation fields](docs/json-output.md#generation-fields). An analyzer reports unreadable or malformed declarations through its normal partial or failed extraction result instead of a group state.

## Cross-cutting concerns

### Testing

Unit tests sit next to the code as `<name>_test.go`, scan tests as `<name>_scan_test.go`, and CLI tests in `cmd/deplens/*_test.go`.
To run them, see [Run tests and lint](CONTRIBUTING.md#run-tests-and-lint).

Rule-schema tests verify:

- strict legacy-field rejection
- analyzer and evaluator field rejection
- unique IDs
- complete metadata for every built-in detector and check
- successful loading of the embedded rules

Finding tests cover positive, clean, dependency-free, conflicting-lockfile, CODEOWNERS coverage, ambiguous, library, workspace, nested-project, and fingerprint-stability cases.

### Errors

`run` in `cmd/deplens/main.go` stops at the first error from `parseArgs`, `ComposeRules`, `Ruleset.Exclude`, or `Scan`.
It prints `error: <message>` and returns exit status `1` without a report.
If `Generate` returns errors, `run` prints the errors and the report before returning exit status `1`. For the exit status values, see [Exit status](docs/json-output.md#exit-status).

A file read error or an analyzer error does not stop a scan. See [Scanner and analyzers](#scanner-and-analyzers).

### Configuration

The built-in rules are `internal/analyze/default_rules.yaml`, embedded with `go:embed` in `rules.go`. `ComposeRules` starts from the built-in rules, or from the `--rules` file instead, and appends each `--extend-rules` file. `Ruleset.Exclude` then removes the detectors and checks named by `--disable-rule`, `--disable-check`, and `--exclude-preset`.
