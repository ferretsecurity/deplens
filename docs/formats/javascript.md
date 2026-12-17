# JavaScript

## JavaScript notes

The pnpm lockfile analyzer reads root importer declarations, older top-level declarations, and the `packages` store.
It reads lockfile schema v5 `/name/version`, v6 `/name@version`, and v9 and v13 `name@version` keys, and keeps scoped names intact.
In v5 and v6 it also normalizes registry-qualified keys using their matching package-store name and exact version.
Importer references retain the explicit registry host.
Deduplicated store references retain it when all keys agree.
It separates selected versions from peer context, normalizes npm alias target names while keeping declared names, and records `link:` and `file:` resolutions as local paths.
A `workspace:` declaration resolved through `link:` has workspace origin.
Matching store entries are omitted by normalized name and version, while separate importer declarations stay visible.
See [pnpm lockfile attributes](#pnpm-lockfile-attributes).

For pnpm v13, deplens reads direct dependencies from `projects["."]` and resolves catalog entries from `settings.catalogs`. It uses named workspace projects to resolve local links. A lockfile can contain a v9 document for pnpm itself and a v13 document for the application. deplens reads both.

The `js-bun-lock` analyzer extracts package tuples from Bun text lockfiles with an explicit `lockfileVersion` from 0 through 3. It reads names and selected versions from the first tuple value, including scoped names and nested package keys. Workspace and tarball references retain their locator in the version field. Root workspace declarations supply source groups. Binary `bun.lockb` files are matched by a detector without an analyzer; see [Analysis states](../json-output.md#analysis-states).

deplens reports npm `overrides` in the `package.json` that declares them. Each override has source group `overrides` and relationship `inconclusive`. npm applies these constraints when that manifest is the install project root. An override alone does not install a package or trigger a missing-lockfile finding. Lockfiles report resolved versions separately. For nested or version-qualified selectors, the `override_path` attribute stores the selector chain as a JSON array string. A `$name` replacement keeps the referenced dependency name in `spec_reference`.

JavaScript `package.json` references using `catalog:` resolve through the owning pnpm workspace's `pnpm-workspace.yaml` or `pnpm-workspace.yml`, the owning Yarn project's `.yarnrc.yml`, or the Bun project's root `package.json`. Catalog resolution, candidate lockfile mapping, and checks share the workspace membership rules, and nested project boundaries limit which configuration owns a manifest. A matching exclusion takes precedence over an inclusion regardless of order. Resolution runs even when policy checks are disabled. The scan emits only referenced catalog entries. The `js-pnpm-workspace` and `js-yarnrc` detectors have no analyzer, so these sources do not report catalog definitions as dependencies.

Resolved references keep the original `raw` declaration and add the catalog target's origin, version constraint, and VERS where supported. Their attributes include `catalog_name`, `catalog_source`, and `catalog_specifier`. Catalog path targets remain relative to the catalog configuration. Missing, ambiguous, malformed, or unsupported targets preserve the reference and produce partial extraction with a diagnostic. Bun requires a `workspaces` field. It uses `workspaces.catalog` and `workspaces.catalogs` when either is present, and otherwise reads the top-level catalog fields. Root overrides can also use these catalogs. Bun and pnpm treat `catalog:` and `catalog:default` as aliases. Yarn uses `catalog:` for `catalog` and `catalog:default` for the separate `catalogs.default` table.

For npm v2 and v3 lockfiles, `package-lock.json` and `npm-shrinkwrap.json` entries with an explicit package name use that name as the package identity. When it differs from the installation name, `raw` and `attributes.declared_name` preserve the installation alias. For v2 and v3 npm lockfiles, installed entries with `link: true` use the name and version from their `resolved` target in the same `packages` map. Missing targets retain the installed entry's fields. For an unnamed target, an in-scope, regular `package.json` read by the scan can supply the name when its exact version equals the lock version. Otherwise the install name is retained. Differing target names use the existing alias convention in `raw` and `attributes.declared_name`.

The npm v1 dependency tree extracts exact registry aliases as the target name and selected version. The original alias entry is preserved in `raw`, and `attributes.declared_name` records a differing install name.

The `js-npm-shrinkwrap` analyzer supports legacy `npm-shrinkwrap.json` files without `lockfileVersion`, as well as versions 1, 2, and 3. It also supports Meteor versions 4 and 5 for `npm-shrinkwrap.json` files inside a `.npm` directory with a nested `dependencies` tree and no `packages` map. Legacy files, v1 lockfiles, and these Meteor files include transitive dependencies from that tree, deduplicated by name and version. The `js-npm-lock` analyzer supports explicit versions 1, 2, and 3.

The npm v2 and v3 lockfile analyzers also extract non-root local package records outside `node_modules`. A record qualifies when it has an explicit `name` and is not the target of an installed link. This includes records marked `extraneous`. These references preserve recorded versions and have no root dependency group. They are lockfile evidence, not proof of installation or direct dependency status. Unnamed directory keys and root identity are excluded.

The `js-yarn` analyzer reads Classic numeric header versions 0 and 1, including zero-padded values, and Berry `__metadata.version` schemas 1 through 10. The numbers are lockfile schemas, not Yarn release versions. Other explicit versions produce an `unsupported-lockfile-version` warning. Recoverable references remain `present` with `partial` extraction; without references, presence is `unknown` and extraction is `unsupported`. Missing or null Berry versions retain their existing behavior. See [Yarn lockfile versions](#yarn-lockfile-versions) for upstream evidence and compatibility exceptions.

## Meteor npm shrinkwrap dependencies

For versions 4 and 5 of `npm-shrinkwrap.json` inside a `.npm` directory,
DepLens reads the nested `dependencies` tree when the file has no `packages`
map. Each entry supplies the dependency name and version. Repeated name
and version pairs appear once per file.

## npm local lockfile records

For npm lockfile versions 2 and 3, non-root local records outside `node_modules`
with an explicit `name` are included when no installed link targets that record.
Their `name` and optional `version` come from the record. Their `raw` is assembled
as `name@version`, or just `name` when no version is recorded. Directory keys
are not used as package names.

These references have no `source_group`, even when the name also occurs in a
root dependency map. Records marked `extraneous` remain lockfile evidence.
Their inclusion does not establish installation, reachability, or direct
dependency status. Different recorded versions remain separate references.

## npm v1 lockfile aliases

A v1 tree entry such as `loader` with `version: "npm:vue-loader@15.11.1"`
emits `name: "vue-loader"` and `version: "15.11.1"`. Its `raw` is
`loader@npm:vue-loader@15.11.1` and `attributes.declared_name` is `loader`.
This applies to exact versions of scoped and unscoped targets in root and
nested entries. Ranges, tags, and other specs keep the install name and the
recorded version string.

## npm lockfile links

In v2 and v3 npm lockfiles, an installed `link: true` entry reads `name` and
`version` from its `resolved` target in the same `packages` map. When neither
record supplies a name, DepLens can use the `name` in the target directory's
`package.json`. The scan must read the regular file with the `js` detector's
`package-json` analyzer. Its `version` must exactly match the complete version
in the lock record. Targets outside the scan root, in skipped directories, or
reached through a symlink keep the install name, as do missing or invalid
manifests. If the target name differs, `raw` uses the install name and selected
version, and `attributes.declared_name` retains the install name.
The source group still comes from the root declaration under the install name.
Missing targets or empty `resolved` paths retain the installed entry's fields.
The recovered name describes the local package. Registry provenance requires
separate evidence.

## Yarn Classic lockfile entries

Yarn Classic (`yarn.lock` v1) reads the selected version from the entry's
`version` field, including when the field name is quoted. A package selector
can contain a range or tag, so its value is never used as `version`.

An `npm:<target>@<constraint>` alias with a registry version, range, or tag
uses the target package as `name` and keeps the alias in
`attributes.declared_name`. A selector of
`react-17@npm:react@^17` with version `17.0.2` produces `name: react`,
`raw: react-17@17.0.2`, and `attributes.declared_name: react-17`.
When the entry has no version, `raw` contains just the alias. A shorthand
selector such as `react-17@npm:react` keeps `react-17` as its name.

## Yarn lockfile versions

Classic recognizes a complete numeric `# yarn lockfile v<N>` header.
Its [upstream parser](https://github.com/yarnpkg/yarn/blob/v1.22.22/src/lockfile/parse.js#L169-L183)
accepts numeric versions up to 1, although its
[writer version](https://github.com/yarnpkg/yarn/blob/v1.22.22/src/constants.js#L29-L30)
is 1. deplens therefore also accepts 0 and zero-padded 0 or 1 for compatibility.
A header such as `v10` is a distinct unsupported version, not a `v1` prefix.
Missing or nonnumeric Classic headers do not identify a source.

Berry supports the following upstream schemas, including historical prerelease
schemas. Each keeps package selectors, `resolution`, and `version` fields readable
by the analyzer. The supported set follows the format history, not Yarn release
numbers or an assumed future-version limit.

| Schema | Upstream source |
| --- | --- |
| 1 | [Historical writer](https://github.com/yarnpkg/berry/blob/dc874ffe063a9470e4ecd96b6750295e98f55a04/packages/berry-core/sources/Project.ts) |
| 2 | [Historical writer](https://github.com/yarnpkg/berry/blob/70f175291a4d95dbb44d25d2fb4a4e8dc6554f90/packages/berry-core/sources/Project.ts) |
| 3 | [Historical writer](https://github.com/yarnpkg/berry/blob/694e03756b7017a5718d5cbe5ae49bd6e6d8c27e/packages/yarnpkg-core/sources/Project.ts) |
| 4 | [Yarn 2.4](https://github.com/yarnpkg/berry/blob/%40yarnpkg/cli/2.4.0/packages/yarnpkg-core/sources/Project.ts) |
| 5 | [Yarn 3.1](https://github.com/yarnpkg/berry/blob/%40yarnpkg/cli/3.1.0/packages/yarnpkg-core/sources/Project.ts) |
| 6 | [Yarn 3.2](https://github.com/yarnpkg/berry/blob/%40yarnpkg/cli/3.2.0/packages/yarnpkg-core/sources/Project.ts) |
| 7 | [Historical writer](https://github.com/yarnpkg/berry/blob/ec7f37a8ca118a6f73f848e993272db957f286d6/packages/yarnpkg-core/sources/Project.ts) |
| 8 | [Yarn 4.0](https://github.com/yarnpkg/berry/blob/%40yarnpkg/cli/4.0.0/packages/yarnpkg-core/sources/Project.ts) |
| 9 | [Upstream writer](https://github.com/yarnpkg/berry/blob/487d1e62824d37624857002a753f4a27d9e90b7d/packages/yarnpkg-core/sources/Project.ts) |
| 10 | [Upstream writer](https://github.com/yarnpkg/berry/blob/8528669b223106f212fa953795e338f5bf7ff147/packages/yarnpkg-core/sources/Project.ts) |

An explicit unsupported Classic or Berry version produces a warning with code
`unsupported-lockfile-version`. For these versions, deplens skips bare section
names such as `settings`. It recovers packages from selectors such as `foo@^1`
or Berry resolutions such as `foo@npm:1.0.0`. Readable references remain available with
`present` presence and `partial` extraction. With no references, the source has
`unknown` presence and `unsupported` extraction, even for an empty lockfile.
Berry metadata with a missing, null, or empty version retains its existing
extraction behavior. Invalid YAML and invalid entry structures still fail parsing.

## pnpm lockfile attributes

In pnpm v5, v6, and v9, root importer and top-level declarations retain their
source-facing resolution in `raw`. Their normalized `version` excludes peer
context. The `peer_context` attribute retains the exact suffix, including its
leading `(` or `_`, such as `(typescript@5.2.2)` or `_react@18.2.0`. Nested
parenthesized contexts remain intact.

In v13, the root project is `projects["."]`. A scalar declaration supplies
the specifier. A mapping can also supply a selected version. For example,
`{specifier: ^4.0.0, version: 4.0.0}` gives `attributes.specifier` of
`^4.0.0` and `version` of `4.0.0`. Catalog references keep the original
`catalog:` or `catalog:<name>` specifier and use the target from
`settings.catalogs`. The attributes `catalog_name` and `catalog_specifier`
identify the catalog and its target specifier.

For v13 declarations, `peer_context` stores the `with` mapping as a JSON
string, including nested peer selections. A declaration with `optional: true`
keeps its source group and sets `attributes.optional` to `"true"`.

Aliases use the target package's `name` and selected `version`. When the name
differs from the declaration, `declared_name` retains the declaration name.
Aliases support modern `name@version` and scoped coordinates, older
`/name/version` and `/name@version` package IDs, and an `npm:` specifier with a
bare selected version. The original `specifier` remains an attribute when a
resolution is present.

Registry-qualified package keys in v5 (`host/name/version`) and v6
(`host/name@version`) use the package's recorded name and exact version when
both match the key. A root dependency that references that key keeps the full
locator in `raw` and reports `origin_kind: "registry"` with the literal host
and optional port in `attributes.registry`. Package-store references keep
`name@version` in `raw` and carry the same registry fields when all store
keys deduplicated into the reference agree on the host. A duplicate with a
different host or an unqualified key leaves those registry fields unset.

`link:` and `file:` resolutions omit `version` and use `origin_kind: "path"`.
Their `protocol` and `path` attributes retain the protocol without the colon
and the path after it. A `workspace:` specifier resolved through `link:` uses
`origin_kind: "workspace"` with the same attributes. In v13, a unique
project name supplies the link path. An injected workspace package uses
the path from its `name@file:<path>` store entry and keeps workspace origin.

Entries from the `packages` store are deduplicated by normalized name and
version against importer references and other store entries. Separate importer
declarations retain their own `raw`, `source_group`, and attributes even when
their normalized names and versions match. deplens reads declarations only
from the root importer or project. The store can include packages used by
other projects.
