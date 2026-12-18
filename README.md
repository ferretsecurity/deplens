# deplens

`deplens` finds where a repository declares dependencies, including package manifests, Dockerfiles, and CI workflows. It scans local files, lists the dependencies it can extract, and reports problems such as a missing lockfile. It makes no network calls and does not check dependencies for vulnerabilities.

Use `deplens` alongside your software composition analysis (SCA) scanner to find potential gaps in its coverage. Use a Snyk, Socket, Syft, or Trivy preset to highlight dependency sources outside the tool's documented coverage. For example, `deplens` can turn Python dependencies declared in AWS Glue jobs into requirements files that your scanner can check for vulnerabilities.

## Example

This project builds on Ubuntu and declares npm as its package manager. Both files have a code owner, but the project is missing its npm lockfile.

```shell
deplens .
```

Example output:

```plaintext
Root: /work/example

Found 2 dependency sources:

Dockerfile [deployment-definition · 1 dependency]
  FROM:
    - ubuntu@22.04

package.json [manifest · 1 dependency]
  dependencies:
    - express@^5.1.0

Found 1 policy finding:

package.json [medium] npm project has dependencies but no npm lockfile
  check: javascript-npm-lockfile-missing
  expected: package-lock.json or npm-shrinkwrap.json
  remediation: Run `npm install` and commit the generated lockfile.
```

## Install

Prerequisites:

- Go 1.27.5 or later
- A C compiler, for Tree-sitter

```shell
go install github.com/ferretsecurity/deplens/cmd/deplens@latest
```

## Usage

Scan a directory or get the same inventory and findings as JSON.

```shell
deplens /path/to/repo
deplens --json /path/to/repo
```

The path defaults to the current directory. Run `deplens --help` for all options.

## Documentation

<!-- Add this line only when the repository has an overview page:
Start here: [How <name> works](docs/<overview>.md). -->
For every doc, see the [documentation index](docs/README.md).

## Contributing

To build, test, and submit changes, see [CONTRIBUTING.md](CONTRIBUTING.md).

## Security

Report vulnerabilities privately, as described in [SECURITY.md](SECURITY.md).

## License

Apache License 2.0. See [LICENSE](LICENSE).
