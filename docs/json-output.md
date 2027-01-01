# JSON output

With `--json`, deplens prints the whole scan as one JSON document: the dependency sources it found, their dependencies, the check runs, and the findings.
Use it when a script or another tool reads the result. To pick values out of it, see [Process the output](#process-the-output).
For where the report fits in a scan, see [How a scan works](how-a-scan-works.md#print-the-report).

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

The project declares one dependency, so the command prints one name:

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
| `check_runs` | array | One object per check and project root. See [Check runs](checks.md#check-runs). |
| `findings` | array | One object per problem a check found. See [Checks](checks.md#finding-fields). |
| `generation` | object | Present only with `--generate`. See [Generation fields](#generation-fields). |

`sources`, `check_runs`, and `findings` are always arrays: an empty scan prints `[]`, not `null`.

## Source fields

| Field | Type | Description |
|-------|------|-------------|
| `detector` | string | The ID of the detector that matched the file. |
| `path` | string | The file path, relative to `root`, with `/` separators. |
| `link_path` | string | The path through a [linked folder](dependency-coverage.md#linked-folders) that the detector matched, for example `.github/workflows/build.yml`. Omitted for other sources. |
| `lockfiles` | array or `null` | Paths of candidate lockfiles for this source in the same scan. |
| `form` | string | The source form, for example `manifest` or `lockfile`. |
| `roles` | array | The source roles, for example `declaration` or `resolution`. |
| `analysis` | object | `presence` and `extraction`. See [Analysis states](#analysis-states). |
| `projects` | array | The local projects that the source declares, for example an editable root in `uv.lock`. Omitted when empty. See [Project identities](dependency-reference.md#project-identities). |
| `dependencies` | array | The dependency references. Omitted when empty. See the [dependency reference](dependency-reference.md). |
| `diagnostics` | array | Problems found while reading the source. Omitted when empty. See [Diagnostics](#diagnostics). |

In `lockfiles`:

- `[]` means deplens maps lockfiles for this manifest, and found none.
- `null` means deplens does not map lockfiles for this source, for example a lockfile itself.
- A list can have more than one lockfile. For example, a `package.json` with both `package-lock.json` and `yarn.lock` beside it lists both. A workspace member lists the shared workspace lockfile.

The list does not say which package manager the build uses. It does not prove that a shared lockfile resolves every dependency of a member.

JSON lists every source, including sources with presence `absent`. Human output hides those, except sources with `projects`, unless you add `--show-without-dependencies`.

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
| `present`/`unsupported` | `references present, not extracted` | The analyzer found references but extracted none of them. The source has no `dependencies` list. When the analyzer tried and failed, a `warning` diagnostic says why. | Read the file to find its dependencies. |
| `absent`/`complete` | `no dependency references` | The analyzer read the source and found no references. | Nothing. The human output shows these sources only with `--show-without-dependencies`, or when they have `projects`. |
| `absent`/`unsupported` | `no dependency references` | The analyzer found no references. It does not extract references from this kind of source. | Nothing. The human output shows these sources only with `--show-without-dependencies`, or when they have `projects`. |
| `unknown`/`failed` | `analysis failed` | deplens could not read or parse the source, for example a malformed file. An `error` diagnostic gives the cause. Checks that use the source can report `failed` runs. | Fix the cause that the diagnostic names, then scan again. The exit status stays `0`. |
| `unknown`/`unsupported` | `identified only` | deplens extracted no references and cannot tell whether the file has dependencies. Usually the detector has no analyzer and did not read the file. | Do not treat the source as empty. Read the file, or check that another tool covers its format. |

Detectors with `none` in the Analyzer column of [Dependency coverage](dependency-coverage.md) give `unknown`/`unsupported` for every file that deplens can open. An analyzer can also give this pair with a `warning` diagnostic. For example, the Maven analyzer does so for a `pom.xml` that has no dependencies of its own and whose local parent POM is missing.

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
      "message": "could not read included requirements file \"missing.txt\": no such file or directory"
    }
  ]
}
```

## Diagnostics

Each diagnostic has these fields:

| Field | Description |
|-------|-------------|
| `severity` | `warning` when analysis was incomplete, or `error` when analysis failed. |
| `code` | A code for the problem. See [Diagnostic codes](#diagnostic-codes). |
| `message` | A description for people. |

### Diagnostic codes

Codes marked "warning or error" are `warning` when the analyzer extracted some references (extraction `partial`), and `error` when it extracted none (extraction `failed`).

| Code | Severity | Cause | What to do |
|------|----------|-------|------------|
| `source-read-failed` | error | deplens cannot open the file, for example because of a missing permission. A link to a missing file, outside the scanned folder, or into a skipped folder also gives this code. | Fix the permission or the link, then scan again. For skipped folders, see [Files that deplens does not read](dependency-coverage.md#files-that-deplens-does-not-read). |
| `source-analysis-failed` | error | The analyzer cannot parse the file, for example malformed JSON. | Fix the syntax error that the message names. |
| `dependency-extraction-incomplete` | warning | The analyzer skipped part of the file. Examples: a variable or unknown option in an install command, an unresolved Gradle catalog alias, a missing local parent POM. See the format page of the file in the [docs index](README.md#check-what-deplens-reads-from-your-files). | Read the part of the file that the message names. Add the missing file, if any. |
| `included-requirement-unreadable` | warning or error | deplens cannot read a file that a `-r` line includes. The file can be outside the scanned folder or in a skipped folder. A loop of includes also gives this code. | Add the included file, fix its path, scan a folder that holds it, change `--ignore`, or remove the loop. |
| `unsupported-python-requirement` | warning | A requirements line has a syntax that deplens cannot classify. The reference keeps only `raw`. | Read the `raw` text of the reference. |
| `unsupported-lockfile-version` | warning | A lockfile declares a format version that deplens does not support. See [Lockfile version compatibility](lockfile-version-compatibility.md). | Use a lockfile version from that page, or read the lockfile with another tool. |
| `unsupported-manifest-version` | warning | A `buf.yaml` declares a version other than `v1beta1`, `v1`, or `v2`. | Use one of those versions. |
| `python-pyproject-incomplete` | warning or error | `pyproject.toml` has a `project.dynamic` value that deplens cannot follow. | Read the file that the dynamic value points to. |
| `python-call-incomplete` | warning or error | A `setup()` call uses a value that is not a literal, for example `install_requires=requirements`. | Read the code that builds the value, or write the list as a literal. |
| `javascript-catalog-unresolved` | warning | deplens cannot resolve a `catalog:` reference in `package.json`, for example because no catalog configuration owns the manifest. | Check that the workspace catalog configuration is in the scan and defines the entry. |
| `python-cdk-incomplete` | warning or error | A Python CDK Glue job declares its Python modules with a value that deplens cannot read statically. | Read the code that builds the value, or write the modules as a literal. |
| `typescript-cdk-incomplete` | warning or error | A TypeScript CDK Glue job declares its Python modules with a value that deplens cannot read statically. | Read the code that builds the value, or write the modules as a literal. |
| `terraform-glue-incomplete` | warning or error | A Terraform Glue job declares its Python modules with a value that deplens cannot evaluate statically, for example a variable. | Read the variable value, or write the modules as a literal. |
| `databricks-bundle-incomplete` | warning or error | A Databricks bundle job, task, or library is malformed or unsupported, for example an empty `pypi.package`. | Fix the entry that the message names. |

## Generation fields

With `--generate`, the `generation` object reports what deplens wrote:

| Field | Description |
|-------|-------------|
| `format` | The requested format: `python-requirements` or `maven-pom`. |
| `paths` | The written files, relative to `root`. An empty array when nothing was written. |
| `outcomes` | Results for written files, skipped groups, and failures. Each result identifies the `source` and, when available, the `group` and `location`. |

| Outcome `status` | Meaning |
|------------------|---------|
| `ready` | deplens wrote the file at `path`. |
| `missing` | The group has no dependencies field. |
| `empty` | The group declares an empty list. |
| `failed` | Generation failed for the source or group. Read the messages in the `diagnostics` array to find the cause. |

If validation fails for a source, deplens omits its unwritten `ready` groups from `outcomes`.
For how generation works, see [Dependency source generation](generation.md).

## Exit status

| Status | Meaning |
|--------|---------|
| `0` | The scan finished. Findings and generation skips do not change the status. |
| `1` | An error stopped the scan, or generation failed for at least one source. Generation errors still produce a report. |

The exit status is the same with and without `--json`.

To fail a CI job when deplens reports a finding, test the `findings` array:

```shell
deplens --json . | jq -e '.findings | length == 0'
```

`jq -e` exits with status `1` when the scan has findings, and `0` when it has none.

## Schema stability

- `schema_version` governs the whole document, including the dependency objects.
- New values in open fields and new `attributes` keys can appear without a new schema version. Consumers should keep and tolerate values they do not recognize.
- An omitted field means deplens did not provide that fact. Consumers should not infer it.

## Related topics

- [Dependency reference](dependency-reference.md), for the fields of each dependency
- [Checks](checks.md), for check runs and findings
- [Dependency source generation](generation.md)

## Troubleshooting

### JSON lists more sources than the human output

Human output hides sources with presence `absent`, except sources with `projects`. To show them there too, add `--show-without-dependencies`.
