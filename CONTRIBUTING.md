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
make test-single PKG=./internal/analyze/ TEST=TestGoModReplacementTargets
```

CI runs `go vet ./...`, `go test ./...`, and `govulncheck` on every pull request.
To run the vulnerability check locally:

```shell
go run golang.org/x/vuln/cmd/govulncheck@v1.11.0 ./...
```

## Add a detector

A detector selects dependency source files and can analyze their content.
Each detector is a rule in `internal/analyze/default_rules.yaml`.

Prerequisites:

- A sample of the file format, to use as a test fixture.

If the format is YAML, TOML, JSON, XML, or INI, you add a rule and no Go code:

1. In `internal/analyze/default_rules.yaml`, add a rule with `id`, `form`, `roles`, a selector such as `filename-regex`, and an `analyzer` whose `type` is `yaml`, `toml`, `json`, `xml`, or `ini`.
   The `python-setup-cfg` rule is an example of the `ini` type.

If the format needs its own extraction logic, write an analyzer:

1. In `internal/analyze/<name>.go`, add a configuration type with YAML tags, an analyzer type that implements `sourceAnalyzer`, and a constructor.
   The constructor validates the configuration before scanning starts.
   For what `Analyze` returns in each case, see [Scanner and analyzers](ARCHITECTURE.md#scanner-and-analyzers).
1. In `compileSourceAnalyzer` in `internal/analyze/parser_factory.go`, register the analyzer type.
1. In `internal/analyze/default_rules.yaml`, add a rule with `id`, `form`, `roles`, a selector, and the new `analyzer.type`.

For both kinds of detector:

1. In `default_rules.yaml`, put the rule before any broader rule that matches the same files.
   Detectors run in file order, and the first analyzer that recognizes a file, or fails on it, takes it.
   For example, `github-actions-workflow` comes first, so it takes `.github/workflows/package.yaml`.
   `haskell-package-yaml` takes every other `package.yaml`.
1. Add fixture files under `testdata/<ecosystem>/`.
1. Add unit tests in `internal/analyze/<name>_test.go` and scan tests in `internal/analyze/<name>_scan_test.go`.
1. In [`docs/dependency-coverage.md`](docs/dependency-coverage.md), add a row for the detector with its capabilities.
1. If [`docs/formats/`](docs/README.md#check-what-deplens-reads-from-your-files) has a page for the ecosystem, add a row there for each file the detector reads.
1. If the analyzer checks a lockfile format version, add a row to [Supported versions and upstream evidence](docs/lockfile-version-compatibility.md#supported-versions-and-upstream-evidence).
1. In [`docs/dependency-reference.md`](docs/dependency-reference.md), document any new or changed dependency fields.
1. Run `make test`.

For the full order of a scan, see [Scan flow](ARCHITECTURE.md#scan-flow).

## Document a change

Docs describe deplens as it works now.
User docs live directly in `docs/`, one page per feature, and file format pages live in `docs/formats/`.
Add each new user page to the index in [`docs/README.md`](docs/README.md).
Other material goes in these places:

| Content | Location |
| --- | --- |
| Plans, designs, and proposals for work that is not built yet | An issue in the [issue tracker](https://github.com/ferretsecurity/deplens/issues) |
| Decisions that are hard to reverse, and why | [`docs/adr/`](docs/adr/) |
| Research findings | [`docs/research/`](docs/research/) |
| Evidence that a change worked | [`docs/verification/`](docs/verification/) |

Keep a research or verification record only while the feature it is about still exists.
Research for work that is not built yet goes in the issue for that work.

Update `README.md` only when a change affects why someone would use deplens, how they install it, or how they run their first scan.

### Lint the docs

The docs lint configs live in the [ferretsecurity skills repository](https://github.com/ferretsecurity/skills).

Prerequisites:

- Vale 3.21.0 or later, and Node.js. For install steps, see the [writing-docs README](https://github.com/ferretsecurity/skills/blob/main/writing-docs/README.md).

To lint the docs you changed:

1. Clone the skills repository next to deplens:

   ```shell
   git clone https://github.com/ferretsecurity/skills.git ../skills
   ```

1. From the deplens root, run both linters on the changed files:

   ```shell
   vale --config ../skills/writing-docs/skills/writing-docs/lint/.vale.ini README.md
   npx --yes markdownlint-cli2@0.23.2 --config ../skills/writing-docs/skills/writing-docs/lint/.markdownlint-cli2.yaml README.md
   ```

   Both linters must report zero errors. Example output from Vale, trimmed:

   ```plaintext
   ✔ 0 errors, 0 warnings and 2 suggestions in 1 file.
   ```

## Use the agent skills

`AGENTS.md` tells coding agents to use the `writing-docs` skill for docs, and the `commit` and `pr` skills from the `git-workflow` plugin for commits and pull requests.
The skills come from the `ferretsecurity-skills` plugin marketplace.
For Claude Code, `.claude/settings.json` lists the marketplace and both plugins, and turns on auto-update for the marketplace.

Prerequisites:

- Claude Code

To install the skills for deplens:

1. Add the marketplace:

   ```shell
   claude plugin marketplace add ferretsecurity/skills
   ```

1. From the deplens root, install both plugins for this repository:

   ```shell
   claude plugin install writing-docs@ferretsecurity-skills --scope project
   claude plugin install git-workflow@ferretsecurity-skills --scope project
   ```

1. Check the install with `claude plugin list`. Example output, trimmed:

   ```plaintext
     ❯ writing-docs@ferretsecurity-skills
       Scope: project
       Status: ✔ enabled
   ```

With another agent, or without the plugins, lint the docs as described in [Lint the docs](#lint-the-docs).

## Commit messages and branches

Write commit messages as [Conventional Commits](https://www.conventionalcommits.org), for example `fix(parser): accept an empty file`.
Name branches `<type>/<short-topic>`, for example `fix/empty-file`.
The `git-workflow` plugin, described in [Use the agent skills](#use-the-agent-skills), does both for you.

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

## Make a release

The Git tag is the version, for example `v0.13.0`. No file in the repository holds the version.
Go reads the tag when it builds deplens, and `deplens --version` prints it.

Tags follow [Semantic Versioning](https://semver.org). Before `v1.0.0`, choose the next version from the changes since the last tag:

| Changes | Next version after `v0.13.0` |
| --- | --- |
| New behavior, or a breaking change | `v0.14.0` |
| Only fixes | `v0.13.1` |
| Only tests, CI, or contributor docs | No release |

Prerequisites:

- You are a maintainer listed in [MAINTAINERS.md](MAINTAINERS.md).
- The `test` workflow passed on the `main` commit that you release.

To make a release:

1. In a file outside the repository, for example `../notes.md`, write the release notes.
   Group the changes under `Added`, `Changed`, and `Fixed`, and end each line with its pull request number.
1. On that commit, create an annotated tag and push it:

   ```shell
   git tag -a v0.14.0 -m "Release v0.14.0"
   git push origin v0.14.0
   ```

   Do not move or delete a pushed tag, because `go install` can already serve it. To correct a bad release, make a new one.
1. Publish the GitHub release:

   ```shell
   gh release create v0.14.0 --verify-tag --title v0.14.0 --notes-file ../notes.md
   ```

The `release` skill from the `git-workflow` plugin, described in [Use the agent skills](#use-the-agent-skills), does these steps with you.

## Get help

- For questions and bug reports, open an issue: <https://github.com/ferretsecurity/deplens/issues>.
- For security vulnerabilities, follow [SECURITY.md](SECURITY.md).
