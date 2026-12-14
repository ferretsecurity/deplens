# JSON output

With `--json`, deplens prints the whole scan as one JSON document: the dependency sources it found, their dependencies, the check runs, and the findings.
Use it when a script or another tool reads the result. To pick values out of it, see [Process the output](#process-the-output).

```shell
deplens --json testdata/findings/npm-missing
```

Example output, trimmed:

```json
{
  "schema_version": 1,
  "root": "/home/user/deplens/testdata/findings/npm-missing",
  "sources": [
    {
      "detector": "js",
      "path": "package.json",
      "lockfiles": [],
      "form": "manifest",
      "roles": ["declaration", "constraint"],
      "analysis": {"presence": "present", "extraction": "complete"},
      "dependencies": [
        {"package_type": "npm", "raw": "express@^5.1.0", "name": "express", "version_constraint": "^5.1.0"}
      ]
    }
  ],
  "check_runs": [
    {"check_id": "javascript-npm-lockfile-missing", "subject": {"project_root": "."}, "status": "completed"}
  ],
  "findings": [
    {"check_id": "javascript-npm-lockfile-missing", "severity": "medium", "locations": [{"path": "package.json"}]}
  ]
}
```

## Process the output

Prerequisites:

- `jq`, or another JSON tool.

To list the name of every dependency:

1. Save the scan to a file:

   ```shell
   deplens --json testdata/findings/npm-missing > scan.json
   ```

1. Select the names:

   ```shell
   jq -r '.sources[].dependencies[]?.name' scan.json
   ```

Example output:

```plaintext
express
```

To list the dependencies of one ecosystem with their versions, select by `package_type`. For example, for the Go fixture `testdata/go/mod-direct-only`:

```shell
deplens --json testdata/go/mod-direct-only > scan.json
jq -r '.sources[].dependencies[]? | select(.package_type == "golang") | "\(.name) \(.version)"' scan.json
```

Example output:

```plaintext
github.com/google/uuid v1.6.0
golang.org/x/text v0.25.0
```

The `package_type` values are listed in [Package types](dependency-reference.md#package-types).

## Top-level fields

| Field | Type | Description |
|-------|------|-------------|
| `schema_version` | number | The version of this format. It is `1`. |
| `root` | string | The absolute path of the scanned directory. |
| `sources` | array | One object per dependency source. See [Source fields](#source-fields). |
| `check_runs` | array | One object per check and project root. See [Checks](checks.md#finding-fields). |
| `findings` | array | One object per problem a check found. See [Checks](checks.md#finding-fields). |
| `generation` | object | Present only with `--generate`. See [Generation fields](#generation-fields). |

`sources`, `check_runs`, and `findings` are always arrays: an empty scan prints `[]`, not `null`.

## Source fields

| Field | Type | Description |
|-------|------|-------------|
| `detector` | string | The ID of the detector that matched the file. |
| `path` | string | The file path, relative to `root`, with `/` separators. |
| `lockfiles` | array or `null` | Paths of candidate lockfiles for this source in the same scan. |
| `form` | string | The source form, for example `manifest` or `lockfile`. |
| `roles` | array | The source roles, for example `declaration` or `resolution`. |
| `analysis` | object | `presence` and `extraction`. See [Analysis states](#analysis-states). |
| `dependencies` | array | The dependency references. Omitted when empty. See the [dependency reference](dependency-reference.md). |
| `diagnostics` | array | Problems found while reading the source. Omitted when empty. See [Diagnostics](#diagnostics). |

In `lockfiles`, an empty array means deplens found no candidate lockfile for a supported manifest. `null` means deplens established no mapping for this source. The mapping includes competing lockfiles and supported workspace relationships. It does not identify the package manager a build uses, or prove that a shared lockfile resolves every member dependency.

JSON lists every source, including sources with presence `absent`. Human output hides those unless you add `--show-without-dependencies`.

## Analysis states

`presence` says whether the source has dependency references:

| Value | Meaning |
|-------|---------|
| `present` | References exist. |
| `absent` | The analyzer determined that no references exist. |
| `unknown` | The analyzer cannot determine whether references exist. |

`extraction` says how far the analyzer extracted them:

| Value | Meaning |
|-------|---------|
| `complete` | Extraction finished for the scope the analyzer defines. |
| `partial` | Some references were returned, but analysis was incomplete. |
| `unsupported` | Extraction was not attempted or is not implemented. |
| `failed` | Analysis failed and returned no usable references. |

Only the pairs in the table below occur. The human output shows a label for each pair after the source form, for example `requirements.txt [requirements · 1 dependency · partial]`.

| Pair | Human label | Meaning | What to do |
|------|-------------|---------|------------|
| `present`/`complete` | `<n> dependencies` | The analyzer extracted all references in its scope. | Use the `dependencies` list. |
| `present`/`partial` | `<n> dependencies · partial` | The analyzer extracted some references but could not read part of the source, so the list can miss references. A `warning` diagnostic says what it skipped. | Use the list, but do not treat it as complete. Read the diagnostics and check the skipped parts of the file. |
| `present`/`unsupported` | `references present, not extracted` | The analyzer found references but does not extract them. The source has no `dependencies` list. | Read the file to find its dependencies. |
| `absent`/`complete` | `no dependency references` | The analyzer read the source and found no references. | Nothing. The human output shows these sources only with `--show-without-dependencies`. |
| `absent`/`unsupported` | `no dependency references` | The analyzer found no references. It does not extract references from this kind of source. | Nothing. The human output shows these sources only with `--show-without-dependencies`. |
| `unknown`/`failed` | `analysis failed` | The analyzer could not read the source, for example a malformed file. An `error` diagnostic gives the cause. Checks that use the source can report `failed` runs. | Fix the cause that the diagnostic names, then scan again. The exit status stays `0`. |
| `unknown`/`unsupported` | `identified only` | The detector has no analyzer. deplens matched the file by its name or path and did not read it, so it cannot tell whether the file has dependencies. | Do not treat the source as empty. Read the file, or check that another tool covers its format. |

Detectors with `none` in the Analyzer column of [Dependency coverage](dependency-coverage.md) give `unknown`/`unsupported` for every file that deplens can open.

For example, a `requirements.txt` that includes a missing file gives `present`/`partial`:

```json
{
  "detector": "python-requirements",
  "path": "requirements.txt",
  "lockfiles": null,
  "form": "requirements",
  "roles": ["declaration", "constraint"],
  "analysis": {"presence": "present", "extraction": "partial"},
  "dependencies": [
    {
      "package_type": "pypi",
      "raw": "requests==2.32.3",
      "name": "requests",
      "version_constraint": "==2.32.3",
      "vers": "vers:pypi/2.32.3",
      "origin_kind": "registry"
    }
  ],
  "diagnostics": [
    {
      "severity": "warning",
      "code": "included-requirement-unreadable",
      "message": "could not read included requirements file \"missing.txt\": open /home/user/project/missing.txt: no such file or directory"
    }
  ]
}
```

## Diagnostics

Each diagnostic has these fields:

| Field | Description |
|-------|-------------|
| `severity` | `warning` when references are still usable, or `error` when analysis failed. |
| `code` | A code for the problem, for example `included-requirement-unreadable`. |
| `message` | A description for people. |

## Generation fields

With `--generate`, the `generation` object reports what deplens wrote:

| Field | Description |
|-------|-------------|
| `format` | The requested format: `python-requirements` or `maven-pom`. |
| `paths` | The written files, relative to `root`. An empty array when nothing was written. |
| `outcomes` | One object per selected dependency group, with `source`, `group`, `location`, `status`, and `path`. |

`status` is `ready` when deplens wrote a file for the group, `missing` when the group declares no dependencies field, and `empty` when the group declares an empty list. Only `ready` outcomes have a `path`. For how generation works, see [Generate dependency sources](generation.md).

## Exit status

| Status | Meaning |
|--------|---------|
| `0` | The scan finished. Findings and generation skips do not change the status. |
| `1` | An error stopped deplens, for example an invalid flag, an invalid rule file, an unknown detector or check ID, a directory that cannot be scanned, or a generation error. |

The exit status is the same with and without `--json`.

## Schema stability

- `schema_version` governs the whole document, including the dependency objects.
- New values in open fields and new `attributes` keys can appear without a new schema version. Consumers should keep and tolerate values they do not recognize.
- An omitted field means deplens did not provide that fact. Consumers should not infer it.

## Related topics

- [Dependency reference](dependency-reference.md), for the fields of each dependency
- [Checks](checks.md), for check runs and findings
- [Generate dependency sources](generation.md)

## Troubleshooting

### JSON lists more sources than the human output

Human output hides sources with presence `absent`. To show them there too, add `--show-without-dependencies`.
