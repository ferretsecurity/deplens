# JavaScript

deplens reads these JavaScript files.
For the fields of each dependency, see [Dependency reference](../dependency-reference.md).

| File | Detector | What deplens reports |
|------|----------|----------------------|
| `.node-version` | `tool-version-file` | The Node.js [version constraint](../dependency-reference.md#tool-version-files). |
| `.nvmrc` | `tool-version-file` | The Node.js [version constraint](../dependency-reference.md#tool-version-files). |
| `.bun-version` | `tool-version-file` | The Bun [version constraint](../dependency-reference.md#tool-version-files). |
| Meteor `package.js` | `meteor-package` | Literal npm dependencies in top-level `Npm.depends` calls when the file also calls `Package.describe` at the top level. |
| `package.json` | `js` | Each entry in `dependencies`, `devDependencies`, `peerDependencies`, `optionalDependencies`, and `overrides`, with its version constraint. Also tool requirements and replacement packages. See [package.json](#packagejson). |
| `package-lock.json` | `js-npm-lock` | Each package, with its locked version. See [npm lockfiles](#npm-lockfiles). |
| `npm-shrinkwrap.json` | `js-npm-shrinkwrap` | Each package, with its locked version. See [npm lockfiles](#npm-lockfiles). |
| `yarn.lock` | `js-yarn` | Each package, with its locked version. See [yarn.lock](#yarnlock). |
| `pnpm-lock.yaml` | `js-pnpm-lock` | Each package, with its locked version. See [pnpm-lock.yaml](#pnpm-lockyaml). |
| `bun.lock` | `js-bun-lock` | Each package, with its locked version. See [bun.lock](#bunlock). |
| `bun.lockb` | `js-bun-lockb` | The file only, as `identified only`. |
| `bower.json` | `js-bower` | Each entry in `dependencies` and `devDependencies`, with its version constraint. |
| `importmap.json` | `js-importmap` | Each entry in `imports` and `scopes`. |
| `deno.json`, `deno.jsonc` | `deno-json`, `deno-jsonc` | Each entry in `imports`, with its version constraint. |
| `deno.lock` | `deno-lock` | Each `jsr`, `npm`, and `remote` entry. |
| `*.js` | `js-banner-block-start`, `js-banner-plain-block-start`, `js-banner-multiline-preserved`, `js-banner-line-comment`, `js-banner-version-tagged` | The library name and version in a banner comment, such as `/*! jQuery v3.7.1 */`, in `raw` only. |
| `pnpm-workspace.yaml`, `pnpm-workspace.yml` | `js-pnpm-workspace` | Each `overrides` entry. Without overrides, the file is `identified only`. See [Catalogs](#catalogs). |
| `.yarnrc.yml` | `js-yarnrc` | The file only, as `identified only`. deplens uses its catalogs. |
| `.npmrc` | `js-npmrc` | The file only, as `identified only`. |
| `.pnp.cjs`, `.pnp.loader.mjs` | `js-pnp` | The file only, as `identified only`. |
| `nx.json`, `lerna.json`, `rush.json`, `turbo.json` | `js-nx`, `js-lerna`, `js-rush`, `js-turbo` | The file only, as `identified only`. |

`identified only` means that deplens found the file but does not read it.

## package.json

An empty npm version string allows any version.
For example, `"left-pad": ""` gives `version_constraint: "*"` and keeps `left-pad@` in `raw`.

deplens reads runtime and build requirements from `engines`, `volta`, `devEngines`, and `packageManager`.
For example, `"packageManager": "pnpm@9.12"` gives a build requirement of `9.12`.
The original declaration in `raw` keeps any Corepack integrity hash.
Tool requirements and replacements alone do not trigger a missing-lockfile finding.

### Overrides

deplens reads replacement targets from Yarn and esy `resolutions`, `pnpm.overrides`, and pnpm workspace `overrides`.
For example, `"parent>child": "link:./shim"` in `pnpm.overrides` gives a path dependency named `child`.

deplens reports each npm `overrides` entry in the `package.json` that declares it.
An override has `source_group: "overrides"` and `relationship: "inconclusive"`.
npm uses the override only when that `package.json` is the root of the install.

An override does not install a package.
It does not cause a missing-lockfile finding.

For a nested selector, `attributes.override_path` holds the selector chain as a JSON array string.
For example, `"overrides": {"baz@1": {"qux": "3.0.0"}}` gives `qux` with `override_path` of `["baz@1","qux"]`.
For a `$name` value, such as `"zed": "$foo"`, `attributes.spec_reference` holds `foo`.

### Catalogs

A `catalog:` version takes its value from a catalog in one of these files:

| Package manager | Catalog file |
|-----------------|--------------|
| pnpm | `pnpm-workspace.yaml` or `pnpm-workspace.yml` of the workspace |
| Yarn | `.yarnrc.yml` of the project |
| Bun | The root `package.json` of the project |

A Yarn workspace member can use the root catalog even if its own `.yarnrc.yml` contains only settings such as `nodeLinker`.
A nested project has its own catalog file.
When a workspace pattern both includes and excludes a project, the exclusion wins, in any order.
deplens resolves catalogs also when checks are off.

The dependency keeps the `catalog:` value in `raw`.
It takes `origin_kind`, `version_constraint`, and `vers`, if any, from the catalog entry.
`attributes.catalog_name`, `attributes.catalog_source`, and `attributes.catalog_specifier` name the catalog, its file, and the entry.
A path in a catalog entry stays relative to the catalog file.

A catalog or entry that is missing, ambiguous, malformed, or unsupported gives a `javascript-catalog-unresolved` diagnostic.
The dependency stays, and the source shows `partial`.

deplens reports only the catalog entries that a manifest or workspace override uses.

#### Catalog names

- pnpm and Bun: `catalog:` and `catalog:default` are the same catalog.
- Yarn: `catalog:` uses the `catalog` table, and `catalog:default` uses the `catalogs.default` table.
- Bun needs a `workspaces` field. deplens reads `workspaces.catalog` and `workspaces.catalogs` when one of them is present. Otherwise, it reads the top-level `catalog` and `catalogs`.
- Root `overrides` can also use catalogs.

## npm lockfiles

| File | Versions |
|------|----------|
| `package-lock.json` | `lockfileVersion` 1, 2, and 3 |
| `npm-shrinkwrap.json` | No `lockfileVersion`, and 1, 2, and 3 |
| `npm-shrinkwrap.json` in a `.npm` directory | Also Meteor versions 4 and 5, with a nested `dependencies` tree and no `packages` map |

For files without `lockfileVersion`, version 1, and Meteor, deplens reads the nested `dependencies` tree.
It reports transitive dependencies too, each name and version once per file.

### Package names in versions 2 and 3

An entry with a `name` uses it as the package name.
When it differs from the install name, `raw` and `attributes.declared_name` keep the install name.
For example, `"node_modules/alias": {"name": "real", "version": "1.0.0"}` gives `name: "real"`, `raw: "alias@1.0.0"`, and `declared_name: "alias"`.

### Aliases in version 1

An entry such as `"loader": {"version": "npm:vue-loader@15.11.1"}` gives:

- `name`: `vue-loader`
- `version`: `15.11.1`
- `raw`: `loader@npm:vue-loader@15.11.1`
- `attributes.declared_name`: `loader`

This works for scoped and unscoped targets, at any depth.
It works only for an exact version.
For a range, a tag, or another spec, the entry keeps the install name and the version string, such as `npm:vue-loader@^15.0.0`.

### Links in versions 2 and 3

An entry with `link: true` takes `name` and `version` from its `resolved` target in the same `packages` map.
If the target has no entry, or `resolved` is empty, the entry keeps its own fields.

If neither entry has a name, deplens can use the `name` in the `package.json` of the target directory.
That `package.json` must be:

- read by the scan with the `js` detector,
- a regular file inside the scan root, not reached through a symbolic link or a skipped directory,
- valid, with a `version` equal to the version in the lockfile.

Otherwise, the entry keeps the install name.

When the name differs from the install name, `raw` uses the install name and version, and `attributes.declared_name` keeps the install name.
The `source_group` comes from the root declaration of the install name.
The name tells which local package it is, not which registry it comes from.

### Local package records in versions 2 and 3

deplens also reports a record outside `node_modules` that has a `name`, unless an installed link points to it.
This includes records marked `extraneous`.
deplens does not report records without a `name`, or the root record.

- `name` and `version` come from the record.
- `raw` is `name@version`, or `name` when the record has no version.
- The dependency has no `source_group`, even when the name is also in a root dependency group.
- Each recorded version is a separate dependency.

Such a record shows what the lockfile lists.
It does not show that the package is installed, used, or direct.

## yarn.lock

deplens reads Yarn Classic (`yarn.lock` v1) and Yarn Berry lockfiles.
In Classic, `version` comes from the `version` field of the entry, also when the field name is quoted.
A selector, such as `foo@^1`, can hold a range or a tag, so deplens never uses it as the version.

### Aliases in Yarn Classic

An `npm:<target>@<constraint>` selector uses the target as `name` and keeps the alias in `attributes.declared_name`.
For example, the selector `react-17@npm:react@^17` with version `17.0.2` gives:

- `name`: `react`
- `raw`: `react-17@17.0.2`
- `attributes.declared_name`: `react-17`

When the entry has no version, `raw` is only the alias.
A selector without a constraint, such as `react-17@npm:react`, keeps `react-17` as the name.

### Yarn lockfile versions

| Format | Header | Supported versions |
|--------|--------|--------------------|
| Classic | `# yarn lockfile v<N>` | 0 and 1, also zero-padded, such as `v01` |
| Berry | `__metadata.version` | 1 to 10 |

The numbers are lockfile format versions, not Yarn release numbers.

A Classic file without a numeric header is not a source.
A header such as `v10` is version 10, not `v1`.
The [Yarn Classic parser](https://github.com/yarnpkg/yarn/blob/v1.22.22/src/lockfile/parse.js#L169-L183) accepts numeric versions up to 1, and its [writer](https://github.com/yarnpkg/yarn/blob/v1.22.22/src/constants.js#L29-L30) writes 1.
deplens also accepts 0 and zero-padded values.

The Berry versions follow the format history, including old prerelease versions.
Each version keeps package selectors, `resolution`, and `version` fields that deplens can read:

| Version | Upstream source |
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

Another version gives an `unsupported-lockfile-version` warning.
deplens then skips section names such as `settings`, and reads packages from selectors such as `foo@^1` and resolutions such as `foo@npm:1.0.0`.
If it finds packages, the source shows `partial`.
If not, the source shows `identified only`, also for an empty lockfile.

A Berry file with a missing, null, or empty `__metadata.version` is read as usual.
Invalid YAML or an invalid entry fails.

## pnpm-lock.yaml

deplens reads the declarations of the root importer, or the root project in v13, and the older top-level declarations.
It also reads the `packages` store.
The store can include packages that other projects of the workspace use.

| `lockfileVersion` | Package key |
|-------------------|-------------|
| 5 | `/name/version` |
| 6 | `/name@version` |
| 9 and 13 | `name@version` |

Scoped names, such as `@scope/name`, stay whole.

### Peer context

In v5, v6, and v9, a root or top-level declaration keeps its resolution in `raw`.
`version` has no peer context.
`attributes.peer_context` keeps the exact suffix, with its leading `(` or `_`, such as `(typescript@5.2.2)` or `_react@18.2.0`.
Nested parentheses stay whole.

In v13, `attributes.peer_context` holds the `with` mapping as a JSON string, such as `{"react":"18.3.1"}`, with nested peer selections.

### Aliases

An alias uses the target package as `name`, with its version.
When the name differs from the declaration, `attributes.declared_name` keeps the declaration name.
deplens reads `name@version` and scoped coordinates, the older `/name/version` and `/name@version` IDs, and an `npm:` specifier with a bare version.
When a resolution is present, `attributes.specifier` keeps the original specifier.

### Registry hosts in v5 and v6

A key can start with a registry host, such as `host/name/version` in v5 or `host/name@version` in v6.
deplens uses the name and the version of the package entry when both match the key.

A root dependency that points to such a key:

- keeps the full key in `raw`,
- has `origin_kind: "registry"`,
- has the host, and the port if any, in `attributes.registry`.

A store dependency keeps `name@version` in `raw`.
It has the same registry fields only when all the keys that it combines have the same host.
A key with a different host, or without a host, leaves these fields unset.

### Local and workspace links

A `link:` or `file:` resolution has no `version`, and has `origin_kind: "path"`.
`attributes.protocol` holds the protocol without the colon, and `attributes.path` holds the path.

A `workspace:` specifier that resolves to `link:` has `origin_kind: "workspace"`, with the same attributes.
In v13, a project with a unique name gives the link path.
An injected workspace package takes the path from its `name@file:<path>` store entry, and keeps workspace origin.

### pnpm v13

The root project is `projects["."]`.
A scalar declaration gives the specifier.
A mapping can also give the version.
For example, `{specifier: ^4.0.0, version: 4.0.0}` gives `attributes.specifier` of `^4.0.0` and `version` of `4.0.0`.

A catalog declaration keeps its `catalog:` or `catalog:<name>` specifier and takes its target from `settings.catalogs`.
`attributes.catalog_name` and `attributes.catalog_specifier` name the catalog and the target.

A declaration with `optional: true` keeps its source group and has `attributes.optional: "true"`.
deplens uses named workspace projects to resolve local links.

A lockfile can hold two YAML documents: a v9 document for pnpm itself and a v13 document for the application.
deplens reads both.

### Store entries

deplens removes a store entry when an importer declaration or another store entry has the same name and version.
Two importer declarations with the same name and version stay separate, each with its own `raw`, `source_group`, and attributes.

## bun.lock

deplens reads Bun text lockfiles with `lockfileVersion` 0 to 3.
A file without `lockfileVersion` is not a source.
Another version gives an `unsupported-lockfile-version` warning, and the source shows `partial`.

Each entry of `packages` is one dependency.
The name and the version come from the first value of the entry, such as `left-pad@1.3.0`.
Scoped names and nested package keys are supported.

- A workspace or tarball entry keeps its locator in `version`, such as `workspace:packages/w`.
- The declarations of the root workspace give the `source_group`, such as `dependencies`.

## Related topics

- [Dependency reference](../dependency-reference.md), for the fields of each dependency
- [Checks](../checks.md), for the missing and conflicting lockfile checks
- [Lockfile version compatibility](../lockfile-version-compatibility.md), for lockfile versions that deplens supports
- [Dependency coverage](../dependency-coverage.md), for every built-in detector
