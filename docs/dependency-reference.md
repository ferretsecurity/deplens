# Dependency reference

A dependency reference is one dependency value extracted from a dependency
source. It preserves a source-facing representation and adds normalized fields
when the analyzer can determine them.

Dependency references are part of the versioned JSON output. The fields and
examples below apply to the dependency object in JSON schema version 1.

## Examples

A direct npm declaration can contain a native constraint and its normalized
[VERS](https://github.com/package-url/vers-spec) value:

```json
{
  "package_type": "npm",
  "raw": "react@^19.0.0",
  "name": "react",
  "version_constraint": "^19.0.0",
  "vers": "vers:npm/>=19.0.0|<20.0.0",
  "source_group": "dependencies",
  "origin_kind": "registry",
  "relationship": "direct",
  "scope": "runtime"
}
```

A resolved Git dependency can instead carry source details in `attributes`:

```json
{
  "package_type": "generic",
  "raw": "example/codec@a1b2c3d4",
  "name": "example/codec",
  "version": "a1b2c3d4",
  "source_group": "dependencies",
  "origin_kind": "git",
  "relationship": "direct",
  "scope": "runtime",
  "attributes": {
    "source_url": "https://example.com/codec.git",
    "source_ref": "a1b2c3d4",
    "source_ref_kind": "revision"
  }
}
```

Julia manifest references use `package_type: "julia"`, the package table name
as `name`, and the optional selected `version`. `raw` is `name@version`, or
just `name` for versionless entries such as standard libraries. `source_group`
is the table path, for example `JSON` or `deps.JSON`, and `attributes.uuid`
preserves the package UUID. Manifest metadata and nested extension or weak
dependency tables are not separate package references. Origin, scope, and
relationship are omitted because the manifest alone does not establish them.

## Project identities

A source can report a `projects` array alongside `dependencies`. Each entry
records an explicit local project name and version. Sources without project
identities omit the array. For example, an editable root in `uv.lock` produces
the following source fields when it has no dependencies.

```json
{
  "analysis": { "presence": "absent", "extraction": "complete" },
  "projects": [
    { "name": "instructor", "version": "1.18.0", "kind": "editable", "path": "." }
  ]
}
```

- `uv.lock` records editable roots at `.` or `./`, virtual projects and
  explicit `workspace = true` entries. The kind is `editable`, `virtual` or
  `workspace`. Editable and virtual entries keep their declared path.
- .NET `*.deps.json` records each `libraries` entry of type `project` with
  a name and version as kind `project`. This includes the application and
  local projects it references. The manifest does not label which is the root.

Project identities do not affect dependency counts or presence. Human
output shows them as `project: name@version` even for project-only sources.

## Lockfile version warnings

Deno, NuGet, Swift, Conan, Pixi, Crystal, and Buf lockfiles with an explicit
unsupported `version` retain references that pass the existing extraction rules.
Their analysis is `present` with `partial` extraction when references survive,
or `unknown` with `unsupported` extraction when none survive. Both outcomes
include a warning diagnostic with code `unsupported-lockfile-version`.
Existing incomplete extraction diagnostics remain alongside the version warning.
See [lockfile version compatibility](lockfile-version-compatibility.md) for
the supported version sets and limits of recovery for each format.

## Fields

Most fields hold strings. `resolution_markers` is an array of strings and
`attributes` is an object with string keys and values. Only `raw` is always
emitted. Every other field is omitted when the source or analyzer does not
provide enough information. An omitted field means unknown or not applicable; it must
not be read as an empty value or a default classification.

| Field | Meaning | Values |
| --- | --- | --- |
| `package_type` | Package ecosystem or coordinate type. | Usually a Package URL type such as `npm`, `pypi`, or `maven`; open vocabulary. See [Package types](#package-types). |
| `raw` | Source-facing dependency expression retained or assembled by the analyzer for display and traceability. | Free-form. It has no common grammar and consumers should not parse it instead of using the normalized fields. |
| `name` | Package name or coordinate in the ecosystem's native naming convention. | Free-form; for example `react`, `github.com/gin-gonic/gin`, or `org.example:library`. |
| `version` | Selected version or revision, commonly obtained from a lockfile. | Free-form native value. An exact declaration belongs in `version_constraint`, not here. Exception: a `go.mod` requirement puts its version here, because `go.mod` names the version the build uses; see [go.mod](formats/go.md#gomod). |
| `resolution_markers` | Environment conditions for this package entry in `uv.lock`. | Strings from the package entry's `resolution-markers` list, in source order. Omitted for an absent or empty list. |
| `version_constraint` | Version requirement declared by the source, including exact declaration specifiers. | Free-form ecosystem-native syntax such as `^19.0.0`, `>=2`, or `[1.0,2.0)`. |
| `vers` | Canonical VERS representation derived from `version_constraint`. | A `vers:` URI. See [VERS normalization](#vers-normalization). |
| `source_group` | Logical section or group in the source. | Open, source-specific vocabulary such as `dependencies`, `devDependencies`, or `project.optional-dependencies.dev`. |
| `origin_kind` | How the dependency is obtained. | `registry`, `git`, `path`, `url`, or `workspace`. |
| `relationship` | Relationship of the reference to the project being scanned. | `direct`, `transitive`, or `inconclusive`. |
| `scope` | Purpose or lifecycle scope of the dependency. | `runtime`, `development`, `test`, `build`, or `optional`. |
| `attributes` | Extra source- or ecosystem-specific facts that do not belong in the shared fields. | Open string-to-string object. See [Attributes](#attributes). |

`version` and `version_constraint` may both be present. For example, a lockfile
can record that `1.5.2` was selected for a declaration constrained to `^1.5.0`.

## Package types

`package_type` follows the Package URL type vocabulary where possible. The
built-in rules emit these values:

```plaintext
apk, cargo, cocoapods, composer, conan, conda, cpan, cran, deb, docker, gem, generic,
github, golang, hackage, hex, julia, luarocks, maven, npm, nuget, opam, pub,
pypi, swift, vcpkg
```

`generic` means that deplens has a normalized reference but no more
specific supported package type fits it. Absence of `package_type` means that
the analyzer could not assign one; it does not mean `generic`.

Custom rules may use other values. deplens recognizes the following additional
Package URL types for advisory validation, and preserves unknown values with a
warning so future ecosystems are not rejected:

```plaintext
alpm, bazel, bitbucket, bitnami, chrome-extension, huggingface,
mlflow, oci, otp, qpkg, rpm, swid, vscode-extension, yocto
```

Consumers must therefore treat `package_type` as an open string, not a closed
enum.

## VERS normalization

`vers` is derived only from `version_constraint`; it is not derived from
`version`. In schema version 1, deplens attempts normalization for these package
types:

```plaintext
cargo, gem, golang, maven, npm, pypi
```

The field is omitted when the package type is unsupported, the constraint is
empty or templated, or the native constraint cannot be parsed. Consumers can
always fall back to `version_constraint`, which preserves the native syntax.

Go dependencies use the canonical `vers:go/` scheme while retaining
`package_type: "golang"`. PyPI equality uses a bare version, such as
`vers:pypi/1.2.3` for `==1.2.3`; `==1.2.*` becomes
`vers:pypi/>=1.2.dev0|<1.3.dev0`. Cargo upper bounds can include `-0` to
exclude prereleases, such as `vers:cargo/>=1.0.0|<2.0.0-0` for `>=1.0,<2.0`.

## Classification fields

### Origin kind

- `registry`: obtained from a package or artifact registry.
- `git`: obtained from a Git repository.
- `path`: obtained from a local filesystem path.
- `url`: obtained directly from a URL outside a more specific origin kind.
- `workspace`: provided by another member of the same workspace.

`package_type` identifies an ecosystem, not an origin. A Python local path can
have `package_type: "pypi"` and `origin_kind: "path"`. An omitted `origin_kind`
does not imply `registry`. Some analyzers use `name` for an import alias or a
workspace reference, so a name alone does not establish registry identity.

For Python requirements, `.` produces the following reference:

```json
{
  "package_type": "pypi",
  "raw": ".",
  "origin_kind": "path",
  "attributes": { "source_path": "." }
}
```

Python local paths use `attributes.source_path`. URL and Git references use
`attributes.source_url`. Editable installs add `attributes.editable` with the
string value `"true"`. Named direct references retain their declared package
name. Bare URLs and local paths omit `name` when no package name is declared.
Neither paths nor URLs become version constraints or VERS values.

Requirements files accept the legacy `sys.platform` environment marker.
For `demo>=1; sys.platform == 'win32'`, `version_constraint` is `>=1` and
`attributes.marker` preserves `sys.platform == 'win32'`. The scanner records
the condition for every platform without evaluating it.

For `setup.py`, readable `install_requires` and `extras_require` strings retain
their original `raw` value. Supported registry requirements also carry `name`,
`version_constraint` when declared, and `attributes.extras` or
`attributes.marker` when present. For example, `requests[socks]>=2` has name
`requests`, constraint `>=2` and extras `socks`. Unsupported literals such
as direct URLs retain their raw representation.

### Relationship

- `direct`: declared or referenced directly by the project or source.
- `transitive`: introduced through another dependency.
- `inconclusive`: the source contains the reference, but does not provide enough
  information to classify it as direct or transitive.

An absent `relationship` means the analyzer did not classify it. It is distinct
from `inconclusive`, which is an explicit classification based on limited source
information.

Gradle references inside a `constraints` block within `dependencies` use
`relationship: "inconclusive"`. A constraint applies if the module appears in
the dependency graph, but does not introduce the module. The `source_group`
retains the configuration with a `constraints.` prefix, such as
`constraints.implementation` or `constraints.api`. Scope derives from the
original configuration, so both examples have runtime scope. A direct declaration
of the same coordinate remains a separate reference with its original group and
`relationship: "direct"`.

### Scope

- `runtime`: needed for normal execution or the default dependency group.
- `development`: used for local development tooling or development-only code.
- `test`: used for tests.
- `build`: needed to build, package, generate, or otherwise produce the project.
- `optional`: enabled only through an optional feature or dependency group.

Scopes normalize source-specific groups. `source_group` retains the original
group information, so both fields may be present. When a format can express
multiple or more detailed scopes, the analyzer chooses the closest shared scope
and may retain details in `source_group` or `attributes`.

## Attributes

`attributes` is the extension point for information that is not shared by all
ecosystems. deplens intentionally keeps no closed list of keys.
Consumers must tolerate unknown keys.

Common cross-ecosystem conventions include:

| Attribute | Meaning |
| --- | --- |
| `source_url` | Registry, repository, or download URL. |
| `source_path` | Path within a repository, archive, or local source. |
| `source_ref` | Branch, tag, revision, or other source reference. |
| `source_ref_kind` | Kind of `source_ref`, such as `branch`, `tag`, `commit`, `revision`, or `ref`. |
| `source_requested_ref` | Requested branch, tag, or other ref when the lockfile also records a resolved revision. |
| `version_comment` | Unverified version label from the whole trailing YAML comment on a SHA-pinned GitHub Actions `uses` value. Preserves the spelling in the file, including major-only and four-part labels. |
| `checksum` | Ecosystem-native checksum. |
| `digest` | Content or image digest, including its algorithm when available. |
| `integrity` | Ecosystem-native integrity value. |
| `declared_name` | Name used at the declaration site when it differs from normalized `name`. |
| `registry` | Registry identifier when `package_type` alone is not specific enough. |

Other keys are analyzer-specific. Examples include Python `extras` and `marker`,
Docker `platform` and `stage`, Gradle `classifier` and `version_ref`, and
ecosystem identifiers such as `uuid`, `channel`, or `package_id`. All attribute
values remain strings even when the source represents a number, Boolean, or
list.

### Meteor npm shrinkwrap dependencies

For versions 4 and 5 of `npm-shrinkwrap.json` inside a `.npm` directory,
DepLens reads the nested `dependencies` tree when the file has no `packages`
map. Each entry supplies the dependency name and version. Repeated name
and version pairs appear once per file.

### npm local lockfile records

For npm lockfile versions 2 and 3, non-root local records outside `node_modules`
with an explicit `name` are included when no installed link targets that record.
Their `name` and optional `version` come from the record. Their `raw` is assembled
as `name@version`, or just `name` when no version is recorded. Directory keys
are not used as package names.

These references have no `source_group`, even when the name also occurs in a
root dependency map. Records marked `extraneous` remain lockfile evidence.
Their inclusion does not establish installation, reachability, or direct
dependency status. Different recorded versions remain separate references.

### npm v1 lockfile aliases

A v1 tree entry such as `loader` with `version: "npm:vue-loader@15.11.1"`
emits `name: "vue-loader"` and `version: "15.11.1"`. Its `raw` is
`loader@npm:vue-loader@15.11.1` and `attributes.declared_name` is `loader`.
This applies to exact versions of scoped and unscoped targets in root and
nested entries. Ranges, tags, and other specs keep the install name and the
recorded version string.

### npm lockfile links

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

### Yarn Classic lockfile entries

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

### Yarn lockfile versions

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

### pnpm lockfile attributes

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

## Stability and consumer guidance

- The enclosing JSON document's `schema_version` governs the dependency object.
- Adding a new value to an open field or a new `attributes` key does not change
  the object shape. Consumers should preserve and tolerate values they do not
  recognize.
- Use normalized fields for comparisons and policy. Use `raw` for display and
  traceability.
- Do not infer missing classifications. An omitted field means that deplens did
  not provide that fact for this reference.
