# Human output

Without `--json`, deplens prints a report for people to read: the dependency sources it found, their dependencies, and the check results.
Use this page to read each line of the report. When a script reads the result, use [JSON output](json-output.md) instead.
For where the report fits in a scan, see [How a scan works](how-a-scan-works.md#print-the-report).

```shell
deplens .
```

Example output:

```plaintext
Root: /work/example

Found 3 dependency sources:

Dockerfile [deployment-definition · 1 dependency]
  FROM:
    - python@3.12

requirements.txt [requirements · 2 dependencies · partial]
  - requests ==2.31.0
  - flask >=3.0
  warning [included-requirement-unreadable]: could not read included requirements file "missing.txt": no such file or directory

web/package.json [manifest · 2 dependencies]
  dependencies:
    - react@^18.2.0
  devDependencies:
    - vitest@^1.0.0

Found 1 policy finding:

web/package.json [medium] npm project has dependencies but no npm lockfile
  check: javascript-npm-lockfile-missing
  expected: package-lock.json or npm-shrinkwrap.json
  remediation: Run `npm install` and commit the generated lockfile.
```

## Report parts

The report has these parts, in this order. deplens leaves out a part that has nothing to show.

1. `Root:` and the absolute path of the scanned folder.
1. `Found <N> dependency sources:` and one entry per source, sorted by path. See [Source entries](#source-entries).
1. `Found <N> failed policy checks:` and one entry per failed check run.
1. One entry per check that skipped because a detector is turned off.
1. `Found <N> policy findings:` and one entry per finding.
1. With `--generate`, the files that deplens wrote, the groups it skipped, and any failures. See [Dependency source generation](generation.md).

When deplens finds no sources and no findings, it prints `No dependency sources found.` after `Root:`.

## Source entries

Each source entry has these lines:

- `<path> [<form> · <label>]`. The label tells you how much deplens read from the file. For each label, see [Analysis states](json-output.md#analysis-states).
- `linked as: <path>`, when deplens found the source through a [linked folder](dependency-coverage.md#linked-folders). The first line then shows the real path.
- `project: <name>@<version>`, once for each [project](dependency-reference.md#project-identities) that the source declares.
- One `- <dependency>` line per dependency. When the file splits its dependencies into groups, for example `dependencies` and `devDependencies`, each group has a heading. A dependency without a group goes under `[default group]`.
- One `<severity> [<code>]: <message>` line per diagnostic. For each code, see [Diagnostic codes](json-output.md#diagnostic-codes).

For example, with the link `.github -> ci/github`:

```plaintext
ci/github/workflows/build.yml [automation-definition · 1 dependency]
  linked as: .github/workflows/build.yml
  jobs.a.steps:
    - actions/checkout@v4
```

The report hides sources with label `no dependency references`, unless they declare a project. To show them, add `--show-without-dependencies`.

### Dependency lines

deplens writes each dependency in the first form that fits:

| Dependency | Shown as | Example |
| --- | --- | --- |
| A Maven version from a property or another declaration | Resolved dependency and version | `example:processor:1.0` |
| A Docker image pinned by digest | Image name, optional tag, and full digest | `example/tools:3@sha256:0123…` (shortened) |
| Other Maven dependencies and special npm syntax such as aliases and workspaces | The original reference | `ui@workspace:^` |
| Has a name and an exact version | `<name>@<version>` | `python@3.12` |
| Has a comparison constraint | `<name> <operator><value>` | `node >=20` |
| Has any other selector | `<name>@<selector>` | `actions/setup-node@v4`, `react@^18.2.0`, `numpy@*` |
| Has only a name | `<name>` | `requests` |
| Has no name | The text from the file | |

Use `--json` to see extras, markers, and source details for named PyPI packages.

## Check results

A failed check run or a skipped check run looks like this:

```plaintext
api [failed] javascript-npm-lockfile-missing
  reason: source-analysis-failed
  detail: unexpected end of JSON input

lib [skipped] go-sum-missing
  reason: detector-disabled
  detail: prerequisite detectors disabled: go-sum
```

The first line names the project folder and the check. For each `reason`, see [Skip and fail reasons](checks.md#skip-and-fail-reasons).
The report shows only the skips with reason `detector-disabled`. The other skips are in JSON output.

A finding starts with `<path> [<severity>] <summary>`.
The path is the first file of the finding, or the project folder when the finding has no file.
The lines after it are:

- `check:` the check ID. To fix the finding, see [Built-in checks](checks.md#built-in-checks).
- `expected:` the lockfile that the project needs, for lockfile checks.
- `conflicting:` the lockfiles that conflict, for `javascript-conflicting-lockfiles`.
- `remediation:` what to do.

deplens sorts findings by project folder, then by check ID, then by path.

## Related topics

- [JSON output](json-output.md), for every field of the scan result
- [Checks](checks.md), for what each finding means
- [Dependency reference](dependency-reference.md), for the fields of each dependency
