# Contributing

Bug reports, fixes, and new detectors are welcome.
Set up the code, run the tests, add a detector, and get a pull request merged with the steps below.

## Set up the development environment

Prerequisites:

- Go 1.27.5 or later
- A C compiler, for Tree-sitter
- `make`

To set up the environment:

1. Clone the repository:

   ```shell
   git clone https://github.com/ferretsecurity/deplens.git
   cd deplens
   ```

1. Build the binary:

   ```shell
   make build
   ```

   The build writes `./deplens` in the repository root. Run `make help` to list every target.

## Run tests and lint

```shell
make test
make vet
```

To run one test, give its package and name:

```shell
make test-single PKG=./internal/analyze/ TEST=TestGoMod
```

CI runs `go vet ./...`, `go test ./...`, and `govulncheck` on every pull request.
To run the vulnerability check locally:

```shell
go run golang.org/x/vuln/cmd/govulncheck@v1.10.0 ./...
```

## Add a detector

A detector selects dependency source files and can analyze their content.
Each detector is a rule in `internal/analyze/default_rules.yaml`.

Prerequisites:

- A sample of the file format, to use as a test fixture.

If the format is YAML, TOML, JSON, XML, or INI, you add a rule and no Go code:

1. In `internal/analyze/default_rules.yaml`, add a rule with `id`, `form`, `roles`, a selector such as `filename-regex`, and an `analyzer` whose `type` is `yaml`, `toml`, `json`, `xml`, or `ini`.
   The `python-pipfile` rule is an example of the `toml` type.

If the format needs its own extraction logic, write an analyzer:

1. In `internal/analyze/<name>.go`, add a configuration type with YAML tags, an analyzer type that implements `sourceAnalyzer`, and a constructor.
   The constructor validates the configuration before scanning starts.
1. In `compileSourceAnalyzer` in `internal/analyze/parser_factory.go`, register the analyzer type.
1. In `internal/analyze/default_rules.yaml`, add a rule with `id`, `form`, `roles`, a selector, and the new `analyzer.type`.

For both kinds of detector:

1. Add fixture files under `testdata/<ecosystem>/`.
1. Add unit tests in `internal/analyze/<name>_test.go` and scan tests in `internal/analyze/<name>_scan_test.go`.
1. In [`docs/dependency-coverage.md`](docs/dependency-coverage.md), add a row for the detector with its capabilities.
1. In [`docs/dependency-reference.md`](docs/dependency-reference.md), document any new or changed dependency fields.
1. Run `make test`.

For how a scan calls analyzers, see [ARCHITECTURE.md](ARCHITECTURE.md).

## Document a change

User docs live directly in `docs/`, one page per feature. Other material goes in a subfolder by kind:

| Content | Location |
| --- | --- |
| Designs that are not implemented yet | `docs/design/` |
| Research, such as vendor coverage reports | `docs/research/` |
| Evidence that a change works on real repositories | `docs/verification/` |
| Performance measurements | `docs/benchmarks/` |

Update `README.md` only when a change affects why someone would use deplens, how they install it, or how they run their first scan.

## Pull request checklist

Write the description in the sections of the [ferretsecurity pull request template](https://github.com/ferretsecurity/.github/blob/main/pull_request_template.md).
GitHub fills in the template when you open a pull request in the web UI.
With the GitHub CLI, download the template, fill it in, and pass the file:

```shell
curl -sfL "https://raw.githubusercontent.com/ferretsecurity/.github/main/pull_request_template.md" > pr-body.md
gh pr create --body-file pr-body.md
```

- [ ] Tests are added or updated, and `make test` passes.
- [ ] Docs are updated in the same pull request.
- [ ] For user-visible changes, the description shows CLI output before and after the change.
- [ ] Each new default rule has an example under `testdata/`.

## Review and approval

Each pull request must be approved by one maintainer listed in [MAINTAINERS.md](MAINTAINERS.md).
After approval, the author can merge the pull request.
The `test` workflow must pass before merge.

## Get help

- For questions and bug reports, open an issue: <https://github.com/ferretsecurity/deplens/issues>.
- For security vulnerabilities, follow [SECURITY.md](SECURITY.md).
