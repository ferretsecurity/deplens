# Run deplens in CI

In continuous integration (CI), deplens can scan every change, keep the JSON report, and fail the job when a check reports a finding.
deplens exits with `0` when it reports findings, so the job reads the findings from the JSON report. See [Exit status](json-output.md#exit-status).

## Add a GitHub Actions workflow

Prerequisites:

- A GitHub repository with Actions turned on.

To scan every pull request and every push to `main`:

1. In your repository, create `.github/workflows/deplens.yml`:

   ```yaml
   name: deplens

   on:
     pull_request:
     push:
       branches:
         - main

   permissions:
     contents: read

   jobs:
     deplens:
       runs-on: ubuntu-latest

       steps:
         - name: Check out repository
           uses: actions/checkout@v7

         - name: Set up Go
           uses: actions/setup-go@v7
           with:
             go-version: stable
             cache: false

         - name: Install deplens
           run: go install github.com/ferretsecurity/deplens/cmd/deplens@v0.9.0

         - name: Scan
           run: deplens --json . > deplens.json

         - name: Keep the report
           uses: actions/upload-artifact@v7
           with:
             name: deplens-report
             path: deplens.json

         - name: Fail on findings
           run: |
             jq -r '.findings[] | "\(.locations[0].path // .subject.project_root): \(.check_id)"' deplens.json
             jq -e '.findings | length == 0' deplens.json
   ```

1. Commit the file and open a pull request.

When the scan has findings, the `Fail on findings` step lists each finding with its file and check ID, and the job fails:

```plaintext
package.json: javascript-npm-lockfile-missing
false
```

The report is attached to the workflow run as the `deplens-report` artifact.
The `Keep the report` step runs before the `Fail on findings` step, so the report is kept when the job fails.

## Run deplens in another CI system

Prerequisites:

- Go 1.27.5 or later, a C compiler, and `jq` on the CI machine.

Run these commands in the job:

```shell
go install github.com/ferretsecurity/deplens/cmd/deplens@v0.9.0
deplens --json . > deplens.json
jq -r '.findings[] | "\(.locations[0].path // .subject.project_root): \(.check_id)"' deplens.json
jq -e '.findings | length == 0' deplens.json
```

The last command exits with `1` when the scan has findings. Save `deplens.json` as a build artifact before that command, if your CI system supports it.

## Choose what fails the job

- To stop a check from failing the job, turn it off with `--disable-check`, for example `--disable-check dependency-source-codeowners-missing` in a repository without a CODEOWNERS file. See [Turn off a check](checks.md#turn-off-a-check).
- To fix a finding, look up its check ID in [Built-in checks](checks.md#built-in-checks).
- To change the deplens version, change the tag in the `go install` command. Use a release tag, not `@latest`, so that a new release does not change your results without a commit.

To also write files for your software composition analysis (SCA) scanner in the same job, see [Dependency source generation](generation.md).

## Related topics

- [JSON output](json-output.md), for the fields of `deplens.json`
- [Checks](checks.md), for what each finding means
- [Command-line flags](cli.md), for every flag

## Troubleshooting

### `deplens: command not found`

`go install` puts deplens in `$(go env GOPATH)/bin`, or in `GOBIN` when it is set, and that folder is not in `PATH`.
To fix it, add that folder to `PATH`, or run deplens with its full path.
