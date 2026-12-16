# deplens

`deplens` finds where a repository declares dependencies, including package manifests, Dockerfiles, and CI workflows. It scans local files, lists the dependencies it can extract, and reports problems such as a missing lockfile.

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

- [Which files can deplens detect?](docs/dependency-coverage.md)
- [Which lockfile versions can deplens read?](docs/lockfile-version-compatibility.md)
- [What does the JSON output contain?](docs/json-output.md)
- [What do the JSON dependency fields mean?](docs/dependency-reference.md)
- [What can deplens extract from each format?](docs/extraction-notes.md)
- [What do checks and findings report?](docs/checks.md)
- [How do I add my own rules?](docs/custom-rules.md)
- [Which keys does each analyzer type take in a custom rule?](docs/analyzer-types.md)
- [How do I turn found dependencies into files my scanner can read?](docs/generation.md)
- [How do I generate Python requirements for CI?](docs/generated-requirements-vendor-ci.md)
- [How do I find gaps in my SCA scanner's coverage?](docs/coverage-presets.md)
- [How do I contribute?](CONTRIBUTING.md)
- [Who maintains deplens?](MAINTAINERS.md)
- [How do I report a security vulnerability?](SECURITY.md)
- [How is the code organized?](ARCHITECTURE.md)
- [What do the terms in these docs mean?](GLOSSARY.md)

## License

Apache License 2.0. See [LICENSE](LICENSE).
