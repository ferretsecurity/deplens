# JavaScript and Node.js scan examples

The table maps 25 accepted experiments to scanner output.
The gains are historical counts of sources, references, and versions from panel v310 through experiment 285.
They measure incremental changes on the research branch, so they do not predict the gains on main.

I compared the CLI at `87ec8dd3` (main) and `9a52b4bd` with the same inputs.
For example, run each binary with `-json testdata/javascript/pnpm-overrides`.
Main identifies the file without extracting references.
The new scan reports three replacements, including `@demo/widget` with `version_constraint` of `2.3.4`.

| Experiment | Feature | Sources / references / versions | Input and scanner result |
| --- | --- | --- | --- |
| 6 | Engines and replacements | 0/18536/319 | [Manifest](../../testdata/javascript/constraints/package.json) adds Node.js `>= 20` and the replacement `bar` at `^4.0.0`. |
| 9 | pnpm workspace overrides | 0/5884/287 | [Workspace](../../testdata/javascript/pnpm-overrides/pnpm-workspace.yaml) reports `@scope/lib` at `^3.0.0`. Without overrides the file stays `identified only`. |
| 11 | Manager pins alongside catalog dependencies | 0/2122/988 | `packageManager` set to `pnpm@10.12.0` adds a build requirement alongside the declared packages. |
| 27 | Volta and devEngines | 0/146/95 | `volta.node` set to `22.14.0` adds Node.js with source group `volta`. |
| 28 | Plugin hosts and build tools | 0/715/2 | [Engines](../../testdata/javascript/constraints/package.json) report Atom as runtime and Parcel as build. |
| 29 | Ignore manager redirects | 0/0/0 | With `"engines":{"npm":"please-use-yarn","node":"22.x"}`, only Node.js appears. The redirect adds no npm reference or warning. |
| 30 | Yarn patch sources | 0/197/0 | [Patches](../../testdata/javascript/yarn-patches/package.json) give `widget` the range `^2.0.0` from its source, regardless of the patch filename. |
| 31 | Local Yarn and pnpm replacements | 0/270/0 | [Replacements](../../testdata/javascript/local-replacements/package.json) give `@team/widget` the portal path `../widget` and `child` the link path `./shim`. |
| 32 | Explicit pnpm and Yarn catalogs | 0/113/0 | [Workspace](../../testdata/javascript/catalog-replacements/pnpm-workspace.yaml) resolves `catalog:tools` to `@team/adapter` at `1.2.3`. |
| 33 | More plugin hosts and Git | 0/207/4 | `engines.git` set to `>=2.11.0` adds a Git build requirement. |
| 34 | More hosts and vlt pins | 0/22/2 | `vlt@1.9.0` adds a manager constraint of `1.9.0`. |
| 35 | npm protocol ranges | 0/5/0 | `"ui":"npm:^18.2.0"` changes the reported name from `^18.2.0` to `ui` and puts the range in `version_constraint`. |
| 36 | Legacy Corepack SHA-1 | 0/0/9 | `yarn@1.22.22+sha1.0123456789abcdef0123456789abcdef01234567` keeps the suffix in `raw` and yields `1.22.22`. |
| 37 | Nested patches and npm requirements | 0/5/0 | `patch:lib@patch%3Alib@npm%253A1.2.3%23inner#p` yields `lib` at `1.2.3`. |
| 38 | Yarn member settings | 0/8/0 | With only `nodeLinker: node-modules` in the member config, `react` at `catalog:` now inherits `^18.3.1` from the root catalog. |
| 39 | pnpm convergence selectors | 0/5/1 | [Selector](../../testdata/javascript/pnpm-overrides/pnpm-workspace.yaml) `@demo/widget@` yields `@demo/widget` at `2.3.4`. |
| 40 | Partial manager versions | 0/15/0 | `npm@11` yields the constraint `11` without a resolved version. |
| 41 | Development manager integrity | 0/0/1 | For Yarn `4.19.0` with a Corepack SHA-256 suffix in `devEngines.packageManager`, only `raw` keeps the suffix. |
| 42 | nub and aube | 0/3/2 | `nub@0.8.3` and `aube@1` yield manager constraints `0.8.3` and `1`. |
| 43 | Firefox extension versions | 0/2/0 | `engines.firefox` set to `>=38.0a1` adds a runtime requirement. |
| 44 | Yarn workspace paths | 0/1/0 | `workspace:packages/@team/widget` yields path `packages/@team/widget` without a version. |
| 45 | esy Git manifests | 0/2/0 | `team/pkg:custom.json#0123456789abcdef0123456789abcdef01234567` yields a Git source with manifest `custom.json` and the commit in `source_ref`. |
| 46 | Truncated manager suffixes | 0/4/0 | `pnpm@8.15.9+` yields `pnpm` with a warning and no version constraint. |
| 48 | Exact patch aliases | 0/1/0 | `"local":"patch:@team/lib@1.2.3#./lib.patch"` yields `@team/lib` with `declared_name` of `local`. |
| 215 | Meteor npm declarations | 61/146/97 | [Meteor package](../../testdata/meteor/package.js) changes from no source to two direct dependencies, `chalk` and `@example/tools`. |
