# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## What this project does

`deplens` is a Go CLI that walks a directory tree, identifies dependency sources across many ecosystems, analyzes dependency presence, extracts structured dependency references where supported, and prints results. It makes no network calls and does no vulnerability scanning.

## Commands

```bash
go build ./cmd/deplens          # build binary
go run ./cmd/deplens <path>     # run against a directory
go run ./cmd/deplens --json <path>    # JSON output
go run ./cmd/deplens --rules custom.yaml <path>  # override default ruleset
go test ./...                   # all tests
go test ./internal/analyze/     # analyze package only
go test -run TestGoMod ./internal/analyze/       # single test
go vet ./...                    # lint
```

For architecture, data flow, core types, parser patterns, and testing conventions: see [ARCHITECTURE.md](ARCHITECTURE.md).

## Adding a new detector

1. If the format is TOML/YAML/JSON/XML/INI: add a rule to `default_rules.yaml` only (no Go needed)
2. For custom extraction logic:
   a. Create `internal/analyze/<name>.go` implementing `sourceAnalyzer`
   b. Add a configuration type, analyzer struct, and constructor
   c. Register its nested `analyzer.type` in `compileSourceAnalyzer`
   d. Add a rule with explicit `id`, `form`, and `roles` to `default_rules.yaml`
3. Add fixture files under `testdata/<ecosystem>/`
4. Add unit tests in `<name>_test.go` and scan integration tests in `<name>_scan_test.go`
5. Add the detector and its capabilities to [Dependency coverage](docs/dependency-coverage.md). Document new or changed dependency fields in the [dependency reference](docs/dependency-reference.md).

## PR requirements

- Update `README.md` only when a change affects why someone would use deplens or how they install it or run their first scan.
- New default rule: add example in `testdata/`
- User-visible behavior change: include before/after CLI output examples in the PR description

## Agent skills

### Issue tracker

Issues and specs are tracked in GitHub Issues using the `gh` CLI. See `docs/agents/issue-tracker.md`.

### Triage labels

Triage uses the canonical `needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`, and `wontfix` labels. See `docs/agents/triage-labels.md`.

### Domain docs

Domain documentation uses a single-context layout. See `docs/agents/domain.md`.
