# CLAUDE.md

Guidance for coding agents working in this repository. `AGENTS.md` is a symlink to this file.

## What this project does

`deplens` is a Go CLI that walks a directory tree, identifies dependency sources across many ecosystems, analyzes dependency presence, extracts structured dependency references where supported, and prints results. It makes no network calls and does no vulnerability scanning.

## Before you change code

- To build, test, add a detector, or open a pull request, follow [CONTRIBUTING.md](CONTRIBUTING.md).
- For the scan flow, core types, and the analyzer contract, read [ARCHITECTURE.md](ARCHITECTURE.md).

## Before you change docs or open a pull request

- To change `README.md`, a page in `docs/`, or another root doc, use the `writing-docs` skill. To write a commit, use the `commit` skill from the `git-workflow` plugin. To write a pull request description, use the `pr` skill from the same plugin.
- Before you create a file for a plan, design, research, or other notes, find its place in [Document a change](CONTRIBUTING.md#document-a-change). Docs describe deplens as it works now, and plans go in an issue.
- To install the skills, see [Use the agent skills](CONTRIBUTING.md#use-the-agent-skills).
- If a skill is not installed, tell the user, and lint the docs as described in [Lint the docs](CONTRIBUTING.md#lint-the-docs) before you finish.

## Agent skills

### Issue tracker

Issues and specs are tracked in GitHub Issues using the `gh` CLI. See `docs/agents/issue-tracker.md`.

### Triage labels

Triage uses the canonical `needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`, and `wontfix` labels. See `docs/agents/triage-labels.md`.

### Domain docs

Domain documentation uses a single-context layout. See `docs/agents/domain.md`.
