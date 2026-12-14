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

Only these pairs occur: `present`/`complete`, `present`/`partial`, `present`/`unsupported`, `absent`/`complete`, `absent`/`unsupported`, `unknown`/`unsupported`, and `unknown`/`failed`.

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
