# deplens

`deplens` finds where a repository declares dependencies, including package manifests, Dockerfiles, and CI workflows. It scans local files, lists the dependencies it can extract, and reports problems such as a missing lockfile.

Use `deplens` alongside your software composition analysis (SCA) scanner to find potential gaps in its coverage. Use a Snyk, Socket, Syft, or Trivy preset to highlight dependency sources outside the tool's documented coverage. For example, `deplens` can turn Python dependencies declared in AWS Glue jobs into requirements files that your scanner can check for vulnerabilities.

## Example

This project builds on Ubuntu and declares npm as its package manager. Both files have a code owner, but the project is missing its npm lockfile.

```console
$ deplens .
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

You need Go 1.27.5 or newer and a C compiler for Tree-sitter.

```bash
go install github.com/ferretsecurity/deplens/cmd/deplens@latest
```

## Usage

Scan a directory or get the same inventory and findings as JSON.

```bash
deplens /path/to/repo
deplens --json /path/to/repo
```

The path defaults to the current directory. Run `deplens --help` for all options.

## Documentation

- [Which files can deplens detect?](DEPENDENCY_COVERAGE.md)
- [What do the JSON dependency fields mean?](docs/dependency-reference.md)
- [What can deplens extract from each format?](docs/extraction-notes.md)
- [How do I add my own rules?](docs/custom-rules.md)
- [How do I generate Python requirements for CI?](docs/generated-requirements-vendor-ci.md)
