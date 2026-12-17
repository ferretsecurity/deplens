# Checks

Besides listing dependencies, deplens runs checks, which look at each project as a whole, such as a project with dependencies but no lockfile.
Each problem a check reports is a finding. To skip a check you do not need, see [Turn off a check](#turn-off-a-check).

For example, `testdata/findings/npm-missing` has a `package.json` with one dependency and no lockfile:

```shell
deplens testdata/findings/npm-missing
```

Example output, trimmed:

```plaintext
Found 2 policy findings:

package.json [medium] Dependency source has no code owner
  check: dependency-source-codeowners-missing
  remediation: Create or update CODEOWNERS so the dependency source matches at least one valid owner.

package.json [medium] npm project has dependencies but no npm lockfile
  check: javascript-npm-lockfile-missing
  expected: package-lock.json or npm-shrinkwrap.json
  remediation: Run `npm install` and commit the generated lockfile.
```

Findings do not change the [exit status](json-output.md#exit-status).

## How checks work

deplens runs checks after it finds all dependency sources, because a single file cannot show whether a project is missing a lockfile.
Each check runs once for each project root, the directory of one project relative to the scan root.
The record of one run is a check run, with one of these statuses:

| Status | Meaning |
|--------|---------|
| `completed` | The check ran. It reports a finding for each problem it found. |
| `skipped` | The check did not apply. `reason_code` and `detail` say why. |
| `failed` | The check could not read its input, for example a malformed file. |

A skipped or failed check run produces no finding.
For example, when `package.json` declares pnpm in `packageManager` but the project has a `yarn.lock`, the pnpm and Yarn checks skip with `reason_code` `ambiguous-package-manager`.
The three checks that end in `-for-application` run only when deplens can tell that the project is an application. Otherwise they skip with `project-role-unknown` or `not-application`.

When you turn off a detector that a check needs, the check skips with `reason_code` `detector-disabled`.
`detail` names the turned-off detectors, and the subject is the project root, or the scan root when deplens finds no project root.
A check needs the detectors that find its manifests, the lockfiles it accepts, the package manager evidence, and workspace ownership.
The skip is conservative: turning off one accepted lockfile detector skips the check, even when another lockfile detector still runs.
Other checks keep running. The CODEOWNERS check still checks the remaining sources, and skips only when no sources remain.
A detector that a `--rules` file leaves out does not cause this skip.
Custom checks with the same evaluator skip the same way.

Turning off a check with `--disable-check` removes all its check runs and findings, and does not change which sources deplens reports.

JSON output lists every check run in `check_runs` and every finding in `findings`. Human output shows findings, and check runs that skip with `detector-disabled`.

## Turn off a check

Turn off a check when its policy does not apply to your repository.

Prerequisites:

- The check ID, from the `check:` line of a finding or from [Built-in checks](#built-in-checks).

To turn off a check:

1. Add `--disable-check` with the check ID. Repeat the flag for more checks.

   ```shell
   deplens --disable-check dependency-source-codeowners-missing testdata/findings/npm-missing
   ```

Example output, trimmed:

```plaintext
Found 1 policy finding:

package.json [medium] npm project has dependencies but no npm lockfile
  check: javascript-npm-lockfile-missing
  expected: package-lock.json or npm-shrinkwrap.json
  remediation: Run `npm install` and commit the generated lockfile.
```

A turned-off check produces no check runs and no findings, and it does not change which dependency sources deplens finds.

## Built-in checks

All built-in checks have severity `medium`.

| Check ID | Reports | Remediation |
|----------|---------|-------------|
| `javascript-npm-lockfile-missing` | An npm project has dependencies but no npm lockfile. | Run `npm install` and commit the generated lockfile. |
| `javascript-pnpm-lockfile-missing` | A pnpm project has dependencies but no pnpm lockfile. | Run `pnpm install` at the workspace root and commit `pnpm-lock.yaml`. |
| `javascript-yarn-lockfile-missing` | A Yarn project has dependencies but no Yarn lockfile. | Run `yarn install` at the workspace root and commit `yarn.lock`. |
| `javascript-conflicting-lockfiles` | A JavaScript project has lockfiles from more than one package manager. | Choose one package manager, remove the other lockfiles, and declare `packageManager` in `package.json`. |
| `python-uv-lockfile-missing` | A uv-managed project has dependencies but no `uv.lock`. | Run `uv lock` and commit `uv.lock`. |
| `rust-cargo-lockfile-missing-for-application` | A Cargo application has dependencies but no `Cargo.lock`. | Run `cargo generate-lockfile` and commit `Cargo.lock`. |
| `go-sum-missing` | A Go module has external dependencies but no `go.sum`. | Run `go mod tidy` or `go mod download` and commit `go.sum`. |
| `php-composer-lockfile-missing-for-application` | A Composer application has dependencies but no `composer.lock`. | Run `composer update` and commit `composer.lock`. |
| `ruby-gemfile-lockfile-missing-for-application` | A Ruby application has dependencies but no `Gemfile.lock`. | Run `bundle install` and commit `Gemfile.lock`. |
| `dependency-source-codeowners-missing` | A dependency source has no code owner in a CODEOWNERS file. | Create or update CODEOWNERS so the dependency source matches at least one valid owner. |

The CODEOWNERS check reads `.github/CODEOWNERS`, `.gitlab/CODEOWNERS`, `CODEOWNERS`, or `docs/CODEOWNERS`, and detects whether the repository uses GitHub or GitLab rules.

## Finding fields

Each object in the JSON `findings` array has these fields:

| Field | Description |
|-------|-------------|
| `check_id` | The check that reported the finding. |
| `severity` | One of `info`, `low`, `medium`, `high`, or `critical`. |
| `summary` | One line describing the problem. |
| `subject.project_root` | The project the finding is about. `.` is the scan root. |
| `locations` | The files involved, each as `{"path": "..."}`. |
| `evidence` | Check-specific facts, for example `expected_lockfile`. Omitted when empty. |
| `remediation` | How to fix the problem. |
| `fingerprint` | A stable ID for the finding. |

The fingerprint does not change with the JSON schema version, the wording, the severity, or moved source locations. Use it to track a finding across scans.

Each object in `check_runs` has `check_id`, `subject`, `status`, and, for skipped and failed runs, `reason_code` and `detail`.

## Related topics

- [Custom rules](custom-rules.md), to write your own detectors and checks
- [Glossary](../GLOSSARY.md), for check, check run, finding, and project root

## Troubleshooting

### `error: unknown check ID "<id>"`

The ID passed to `--disable-check` does not match any check. To fix it, copy the ID from [Built-in checks](#built-in-checks) or from the `check:` line of a finding.
