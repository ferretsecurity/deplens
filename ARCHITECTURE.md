# Architecture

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

## Repository layout

```plaintext
cmd/deplens/main.go                 CLI entry point
internal/analyze/scan.go            directory walker and public result types
internal/analyze/rules.go           strict rule schema, validation, and dispatch
internal/analyze/parser_factory.go  nested analyzer configuration factory
internal/analyze/default_rules.yaml embedded built-in detectors
internal/analyze/findings.go        project ownership and check evaluators
internal/analyze/checks.go          evaluator registration and check execution
internal/analyze/generate.go        generation planning, preflight, and writes
internal/analyze/*.go               analyzer implementations
internal/render/render.go            human and JSON renderers
testdata/                            integration fixtures
```

## Scan flow

For each regular file under the scan root:

1. Normalize its root-relative path to `/` separators.
1. Evaluate detectors in configured order.
1. Apply `filename-regex`, `path-glob`, or both; both must match when both exist.
1. If the detector has no analyzer, return an identified source with `unknown` presence and `unsupported` extraction.
1. Otherwise, read the file once and call `sourceAnalyzer.Analyze`.
1. Continue to later detectors when an analyzer does not recognize the content.
1. On recognition, apply the rule's default package type, derive VERS where supported, and return the first result.
1. Convert file-read or total analyzer errors to `unknown` + `failed` with an error diagnostic.
1. Sort source results by path, then detector ID.
1. Build ecosystem-specific project and workspace ownership from the immutable source set and normalized paths.
   Resolve used JavaScript catalog references through their owning workspace or project configuration before policy evaluation, including scans without checks.
1. Parse evaluator-specific policy inputs into repository facts.
1. Evaluate configured checks in stable check-ID order, then sort check runs and findings by project root and check ID.
1. When the caller requests generation, plan and validate every selected group before writing any output.

Ignored directory names are skipped during traversal. Scanning does not access the network.

## Core result model

```go
type DependencySourceResult struct {
    Detector     DetectorID
    Path         string
    Lockfiles    []string
    Form         SourceForm
    Roles        []SourceRole
    Analysis     SourceAnalysis
    Dependencies []DependencyReference
    Diagnostics  []Diagnostic
    Groups       []DependencyGroup
    Generate     GenerationFormat
}

type DependencyGroup struct {
    Name         string
    Location     string
    Dependencies []DependencyReference
    State        DependencyGroupState // missing, empty, or ready
    Format       GenerationFormat
    Diagnostics  []Diagnostic
}

type SourceAnalysis struct {
    Presence   DependencyPresence
    Extraction ExtractionState
}

type ScanResult struct {
    SchemaVersion int
    Root          string
    Sources       []DependencySourceResult
    CheckRuns     []CheckRun
    Findings      []Finding
    Generation    *GenerationResult
}
```

`Groups` and `Generate`, and a group's `Format` and `Diagnostics`, are internal scan-to-generation contracts and are not serialized. A group represents one independently writable unit, such as a Glue job or one selected YAML node. `Location` is stable source context, not a result index. `missing` means the selected group has no dependency declaration, `empty` means it declares no dependencies, and `ready` means every dependency was parsed and can be written. An analyzer reports unreadable or malformed declarations through its normal partial or failed extraction result instead of a group state.

All result collections are initialized as empty slices so JSON emits `[]`, not `null`, for an empty scan.

Dependency references preserve `Raw` and may add normalized fields:

```go
type DependencyReference struct {
    PackageType       PackageType
    Raw               string
    Name              string
    Version           string
    ResolutionMarkers []string
    VersionConstraint string
    VERS              string
    SourceGroup       string
    OriginKind        OriginKind
    Relationship      Relationship
    Scope             DependencyScope
    Attributes        map[string]string
    MavenExclusions   []MavenExclusion
}
```

`Version` is the selected version. The model has no `ResolvedVersion` field.

## Analyzer contract

```go
type sourceAnalyzer interface {
    Analyze(path string, content []byte) (sourceAnalyzerResult, error)
}

type sourceAnalyzerResult struct {
    Recognized   bool
    Analysis     SourceAnalysis
    Dependencies []DependencyReference
    Diagnostics  []Diagnostic
}
```

`Recognized` distinguishes selector matching from semantic recognition. An unrecognized analyzer result allows a later detector to inspect the same file. A recognized result must use one of the valid analysis pairs defined in the glossary.

Dedicated extractors normally return present/complete or absent/complete. Presence-only analyzers return present/unsupported or absent/unsupported. Recoverable extraction problems with usable references return present/partial plus warning diagnostics. Total failures become unknown/failed plus an error diagnostic.

Constructors validate analyzer-specific configuration before scanning starts. Runtime syntax errors identify the selected source and appear as structured diagnostics; they do not abort the entire directory walk.

## Rule schema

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

Validation requires:

- a non-empty, unique `id`;
- a recognized `form`;
- at least one unique, recognized role;
- at least one selector;
- valid regular expression and glob syntax;
- one supported analyzer type when `analyzer` is present;
- only fields known to the selected analyzer.

The YAML decoder uses strict known-field checking. Legacy `name`, `dependency-type`, and top-level analyzer keys are rejected. Production code has no compatibility adapter.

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

Nine dependency-policy evaluator types have empty configurations. The CODEOWNERS evaluator additionally accepts `platform: auto|github|gitlab`. Evaluator invariants are implemented in Go, not configured in YAML:

- manager evidence
- dependency gating
- workspace ownership
- application-role requirements
- conflicting JavaScript lockfile families
- local Go replacements
- ownership matching
- ambiguity handling

JavaScript package publishability does not affect missing-lockfile eligibility. Ambiguous inputs produce skipped or failed check runs as appropriate; parsing failures produce failed runs; neither produces a policy finding.

## Repository relationships and checks

Each evaluator registration connects configuration, prerequisite detectors, affected project roots, and check execution. The compiled evaluator handles disabled-detector skips before it evaluates repository evidence. The runner collects and sorts the results.

Missing-file and ownership checks run after traversal because a file-local analyzer cannot observe repository-wide policy. JavaScript package workspaces, pnpm workspaces, uv workspaces, and Cargo workspaces attach member manifests to explicit owners. A lockfile only satisfies the compatible owning project; directory ancestry by itself is insufficient.

Generic source recognition remains separate from policy input collection. When the uv evaluator is configured, the scanner keeps `pyproject.toml` content from its single read. The evaluator parses it into uv facts, even if dependency queries did not recognize it as a dependency source. When dependency sources exist, the evaluator reads regular-file CODEOWNERS candidates directly from their standard root-relative locations. Directory-ignore settings then affect source discovery without disabling repository ownership policy.

The evaluator layer remains offline and does not invoke package managers. A finding subject contains only its normalized `project_root`; concrete manifest anchors live in `locations`. Fingerprints use a dedicated fingerprint-format version plus the check ID, project root, and stable evidence. They are independent of the JSON output schema version, human wording, severity, and source location movement.

## Adding an analyzer

To add a detector or analyzer, follow [CONTRIBUTING.md](CONTRIBUTING.md#add-a-detector).

## Generation

Generation is an optional phase after scanning and checks. The CLI accepts the `python-requirements` and `maven-pom` formats. A source is eligible when its rule opts in with `generate: python-requirements`, or when its analyzer marks groups with the requested format. The Databricks bundle analyzer marks its Maven groups this way. Generation ignores other sources and turns each `ready` group into one requirements file or one `pom.xml`. `missing` and `empty` groups remain successful structured outcomes without paths.

The INI analyzer supplies one independent group per configured key. The built-in `python-setup-cfg` rule selects runtime `options.install_requires`, build `options.setup_requires`, and one `options.extras_require.<key>` group per optional extra. Groups preserve only that key's declarations, without merging runtime into extras. Exact keys and an absent or empty wildcard section provide zero-output outcomes. Group diagnostics validate all selected text for export, including unsupported entries omitted by ordinary INI extraction. This keeps generation strict without changing ordinary extraction semantics.

The generator performs a full preflight before its first write. It rejects:

- partial or failed extraction
- malformed Python requirements
- destination collisions
- paths outside the scan root
- existing destinations, unless overwrite is enabled
- non-regular overwrite targets

This means a validation error cannot leave files from earlier plans behind.

Without overwrite, files are created with exclusive create semantics. With overwrite, each planned regular file is written to a temporary file in the destination directory and renamed over the old file. Writes are atomic per file, not across the whole generation set. The generator does not remove stale output and does not follow destination symlinks.

## Rendering

Human rendering reads `SourceAnalysis` directly. It does not infer state from dependency count. Sources with absent presence are hidden by default and shown with `--show-without-dependencies`.

JSON schema version 1 includes sources, check runs, findings, and an optional `generation` object. Required source fields are detector, path, form, roles, and analysis. Empty dependencies and diagnostics are omitted. `generation.format` identifies the requested format, `paths` contains root-relative written paths, and `outcomes` records every selected group with its source, name, location, status, and optional path. Both generation collections are empty arrays when no groups produce output. Human output renders findings after dependency sources and prints a generation report only when generation was requested. Findings and generation skips do not alter the CLI's successful exit status.

## Verification

The main checks are:

```shell
go test ./...
go vet ./...
```

Rule-schema tests verify:

- strict legacy-field rejection
- analyzer and evaluator field rejection
- unique IDs
- complete metadata for every built-in detector and check
- successful loading of the embedded rules

Finding tests cover positive, clean, dependency-free, conflicting-lockfile, CODEOWNERS coverage, ambiguous, library, workspace, nested-project, and fingerprint-stability cases.
