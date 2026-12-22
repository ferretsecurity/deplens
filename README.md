# deplens

deplens shows where your repository declares dependencies, from package manifests to Dockerfiles, build workflows, and Terraform.
Compare its inventory with your software composition analysis scanner's package list to find gaps in coverage.

**Which AWS Glue job still depends on an older version of pandas?**
deplens reads the Python packages in [one Terraform file](testdata/terraform/glue-job-python/jobs.tf) and can [generate a requirements file](docs/generation.md) for each job.

Scans run locally without network access.
deplens reports [missing lockfiles and other policy findings](docs/checks.md). It does not check for vulnerabilities.

## Install

You need Go 1.27.5 or later and a C compiler for Tree-sitter.

```shell
go install github.com/ferretsecurity/deplens/cmd/deplens@latest
```

If your shell cannot find `deplens`, [add the Go binary directory to your path](docs/ci.md#deplens-command-not-found).

## Quick start

Scan the current directory. You can omit `.` or replace it with a path to another repository.

```shell
deplens .
```

In this excerpt from the AWS Glue example, `legacy` still declares pandas 0.25.3:

```plaintext
jobs.tf [source-code · 3 dependencies]
  daily:
    - pandas ==2.2.1
    - paramiko
  legacy:
    - pandas ==0.25.3
```

## Try the AWS Glue example

Save [jobs.tf](https://raw.githubusercontent.com/ferretsecurity/deplens/v0.12.0/testdata/terraform/glue-job-python/jobs.tf) in an empty directory.
You can run this example without an AWS account or Terraform.

From that directory, generate a Python requirements file for each job.

```shell
deplens --generate python-requirements .
```

deplens writes the files next to `jobs.tf` and lists them at the end of the report:

```plaintext
Generated 2 requirements files:
  jobs.tf (daily) -> jobs.tf-daily.generated-requirements.txt
  jobs.tf (legacy) -> jobs.tf-legacy.generated-requirements.txt
```

Point your scanner at each file separately, then check whether its inventory lists the expected version for each job.

## Check your scanner's coverage

**To check a specific dependency**, compare the full report with your scanner's package inventory for the same commit.
Use [JSON output](docs/json-output.md) to compare the reports in a script:

```shell
deplens --json .
```

**To find file types your scanner might skip**, use a [coverage preset](docs/coverage-presets.md) for Snyk, Socket, Syft, or Trivy.
This example filters out file types that the Snyk preset covers:

```shell
deplens --exclude-preset snyk .
```

Presets use documented support for each file type. They do not read your scanner's results.
Check each remaining file against the actual inventory before you report a gap.

## Documentation

| Goal | Guide |
| --- | --- |
| Understand the report | [How a scan works](docs/how-a-scan-works.md) |
| Check which files deplens reads | [Dependency coverage](docs/dependency-coverage.md) |
| Read an internal workflow format | [Custom rules](docs/custom-rules.md) and [example YAML rule](examples/vendor-ci/rules.yaml) |
| Check each change in continuous integration (CI) | [Run deplens in CI](docs/ci.md) |
| Look up a flag from `deplens --help` | [Command-line flags](docs/cli.md) |

See the [documentation index](docs/README.md) for all guides.

## Contributing

Does your repository declare a dependency that deplens misses?
[Open an issue](https://github.com/ferretsecurity/deplens/issues/new) with a small example and the package you expected to see.
Remove private details first.

To build, test, or add a detector, see [CONTRIBUTING.md](CONTRIBUTING.md).

## Security

Report vulnerabilities privately as described in [SECURITY.md](SECURITY.md).

## License

[Apache License 2.0](LICENSE).
