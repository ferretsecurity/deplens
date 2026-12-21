# Checks

Besides listing dependencies, deplens runs checks.
A check looks at each project as a whole.
A single file cannot show some problems, for example a project with dependencies but no lockfile.
Each problem a check reports is a finding.
For where checks fit in a scan, see [How a scan works](how-a-scan-works.md#run-checks).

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

To fix a finding, look up its `check:` ID in [Built-in checks](#built-in-checks).
To silence a check that does not apply to your repository, see [Turn off a check](#turn-off-a-check).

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

The npm, pnpm, and Yarn lockfile checks run only for a JavaScript project that has dependencies and shows which package manager it uses:

- `packageManager` in `package.json`, for example `"packageManager": "npm@10.8.0"`
- a `pnpm-workspace.yaml` file, for pnpm
- a `.yarnrc.yml` file, for Yarn
- a lockfile of that package manager

A project without any of these signs gets no check run and no finding.
With signs of more than one package manager, the check is skipped with `ambiguous-package-manager`.

The Composer check counts packages such as `lib-example/client` and `ext-vendor/widget`.
It skips platform requirements such as `lib-curl` and `ext-json`.

The Cargo check counts `dev_dependencies` and `build_dependencies` unless the package sets `edition = "2024"`.
For that edition, deplens warns about these spellings and reads the tables with hyphens.

A member of an npm, pnpm, Yarn, uv, or Cargo workspace uses the lockfile at the workspace root.
Cargo also includes path dependencies inside the workspace unless the workspace excludes them.
A project in a subfolder of another project needs its own lockfile, unless it is a workspace member.

The CODEOWNERS check reads `.github/CODEOWNERS`, `.gitlab/CODEOWNERS`, `CODEOWNERS`, or `docs/CODEOWNERS`, and detects whether the repository uses GitHub or GitLab rules.
Without a CODEOWNERS file, every dependency source gets a finding. To turn this check off, see [Turn off a check](#turn-off-a-check).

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

## Check runs

deplens runs each check once for each project root, the directory of one project relative to the scan root.
Each run is a check run, with one of these statuses:

| Status | Meaning |
|--------|---------|
| `completed` | The check ran. It reports a finding for each problem it found. |
| `skipped` | The check did not apply. `reason_code` and `detail` say why. |
| `failed` | The check could not read its input, for example a malformed file. |

A skipped or failed run produces no finding.
JSON output lists every check run in `check_runs`.
Human output shows findings, and only the skips with reason `detector-disabled`.
So when a check reports nothing for your project, look for its run in `--json` output.

### Skip and fail reasons

| `reason_code` | Status | When | What to do |
|---------------|--------|------|------------|
| `ambiguous-package-manager` | `skipped` | The JavaScript package manager is unclear, for example `packageManager` names pnpm but the project has a `yarn.lock`. | Choose one package manager, and remove the other lockfiles. |
| `project-role-unknown` | `skipped` | deplens cannot tell whether a Cargo or Composer project is an application. A Cargo project is an application when it has `[[bin]]`, `package.default-run`, or `src/main.rs`. A Composer project needs `"type": "project"`. | Nothing for a library. For an application, add what the previous column names. |
| `not-application` | `skipped` | The project is a library: its Composer type is not `project`, or its `Gemfile` declares `gemspec`. | Nothing. These checks apply only to applications. |
| `local-dependencies-only` | `skipped` | Every Go module that `go.mod` requires is replaced by a local path. | Nothing. |
| `lockfile-disabled` | `skipped` | `composer.json` sets `config.lock` to `false`. | Nothing, unless you want a lockfile. Then remove the setting. |
| `detector-disabled` | `skipped` | A detector that the check needs is turned off. `detail` names the detectors. | Turn the detector back on, or turn off the check too. See the list after this table. |
| `source-analysis-failed` | `failed` | deplens could not read a file that the check needs. `detail` gives the cause. | Fix the file, then scan again. |
| `codeowners-platform-ambiguous` | `failed` | The CODEOWNERS check cannot tell whether to use GitHub or GitLab rules: both `.github/CODEOWNERS` and `.gitlab/CODEOWNERS` exist, or the two rule sets disagree about a source. | Write a custom check with the `dependency-source-codeowners` evaluator and `platform: github` or `platform: gitlab`, and turn off the built-in check. See [Evaluator types](custom-rules.md#evaluator-types). |
| `codeowners-read-failed` | `failed` | deplens could not read the CODEOWNERS file. `detail` gives the cause. | Fix the file permissions, then scan again. |
| `codeowners-analysis-failed` | `failed` | deplens could not apply the CODEOWNERS rules. `detail` gives the cause. | Fix the CODEOWNERS file that `detail` names, then scan again. |

More about `detector-disabled`:

- Turning off one accepted lockfile detector skips the check, even when another lockfile detector still runs.
- The CODEOWNERS check still checks the remaining sources, and skips only when no sources remain.
- A detector that a `--rules` file leaves out does not cause this skip.
- Custom checks with the same evaluator skip the same way.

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

- [Custom rules](custom-rules.md), to write your own checks
- [JSON output](json-output.md), for the whole JSON document and the exit status
- [Glossary](../GLOSSARY.md), for check, check run, finding, and project root

## Troubleshooting

### `error: unknown check ID "<id>"`

The ID passed to `--disable-check` does not match any check. To fix it, copy the ID from [Built-in checks](#built-in-checks) or from the `check:` line of a finding.
