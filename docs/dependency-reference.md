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

## Compose service images

Compose image references use `package_type: "docker"`, preserve the image in
`raw`, and record its name, optional tag in `version`, and optional digest in
`attributes.digest`. They have registry origin, direct relationship, and runtime
scope. The `source_group` is `services.<service>.image` for modern Compose files
and `<service>.image` for unversioned format 1 files with top-level services.

Modern `services` mappings take precedence regardless of the obsolete `version`
field. The format 1 fallback applies only when both `services` and `version` are
absent. It requires a direct `image` field in a service mapping and skips
top-level metadata and `x-*` extensions. Build-only services add no image
reference. Unresolved interpolation and invalid image values produce incomplete
extraction diagnostics.

## Stack lockfile packages

Hackage entries in `stack.yaml.lock` take their name and resolved version from
`packages[].original.hackage`. For a `name-version@sha256:<digest>,<size>`
coordinate, `raw` keeps the full value and `version` contains only the package
version. The suffix must contain a 64-digit hexadecimal digest and a decimal
byte size. Malformed coordinates produce an extraction diagnostic.

## Go module requirements

Each `go.mod` requirement produces one reference with `package_type: "golang"`,
`name` and `raw` set to the module path, and `version` set to the required
version. A requirement marked `// indirect` has `source_group: "indirect"`.
`relationship` is omitted.
Go has no lockfile, and `go.sum` holds only checksums. In a tidy module,
`go.mod` names the version the build uses, so deplens reports it as `version`.

For example, `testdata/go/mod-direct-only/go.mod` contains:

```plaintext
require (
    github.com/google/uuid v1.6.0
    golang.org/x/text v0.25.0 // indirect
)

replace github.com/google/uuid => ../uuid
```

deplens reports these references:

```json
[
  {
    "package_type": "golang",
    "raw": "github.com/google/uuid",
    "name": "github.com/google/uuid",
    "version": "v1.6.0",
    "attributes": {"replacement_path": "../uuid"}
  },
  {
    "package_type": "golang",
    "raw": "golang.org/x/text",
    "name": "golang.org/x/text",
    "version": "v0.25.0",
    "source_group": "indirect"
  }
]
```

A requirement keeps its declared `name` and `version`. When the same
manifest contains a matching `replace` directive, `attributes.replacement_name`
and `attributes.replacement_version` identify the target module. A local
directory target has only `attributes.replacement_path`, with the path as
written in the manifest. A version-specific match takes precedence over a
replacement for all versions of that module. Unmatched directives add no
dependency entries.

## Terraform and OpenTofu providers

The `terraform-providers` rule reads native HCL in `.tf` and `.tofu` files.
Each `required_providers` entry uses its lowercase source address as `name`,
including the registry hostname when present. For example, a local name of
`vcs` with source `integrations/github` and version `~> 6.0` produces
`raw` of `integrations/github@~> 6.0`, `attributes.declared_name` of `vcs`,
and `version_constraint` of `~> 6.0`. The lockfile supplies selected versions.
A missing source defaults to `hashicorp/<local-name>`.

During a directory scan, explicit requirements take precedence over implied
providers across files in the same module directory. Provider configurations,
resources, and data sources can imply a provider through a local name or the
prefix of a resource type. These references use `source_group` of
`implied_providers` and the local name as `raw`. The built-in Terraform
provider uses `terraform.io/builtin/terraform` and has no registry origin.
deplens reads modules present in the scan tree without downloading modules.

## Bundler lockfile gems

`Gemfile.lock` and `Gemfile.next.lock` record the selected gem release in
`version`. For a platform-specific spec such as `ffi (1.17.4-x86_64-linux-gnu)`,
`raw` retains `ffi@1.17.4-x86_64-linux-gnu` and `attributes.platform` retains
`x86_64-linux-gnu`. Each platform variant keeps its own reference. The
`PLATFORMS` list describes the bundle's target platforms.

## Pylock packages

The `python-pylock` rule selects `pylock.toml` and `pylock.<name>.toml`, where
`<name>` contains no dots, following the [PyPA lockfile specification](https://packaging.python.org/en/latest/specifications/pylock-toml/).
Each named entry in the top-level `packages` array produces one reference, in
file order. The reference has `package_type: "pypi"`, the package name as
`raw` and `name`, and `source_group: "packages.name"`. When the entry declares
a `version`, the reference includes that resolved version. Entries without a
version still produce a name-only reference, and repeated names keep their
individual versions.

Markers, hashes, source details, scope, and relationship are omitted. Nested
dependency links and artifact metadata are not separate references. Empty
package arrays produce no source result unless an unsupported major version
is declared. An unsupported major produces an `unsupported-lockfile-version`
warning and reports `present` with `partial` extraction when references can
be read, or `unknown` with `unsupported` extraction otherwise. Newer minor
versions within major 1 retain extraction of known fields. deplens inventories
references rather than installing packages, so it warns instead of aborting
on an unsupported major and does not validate unknown keys in newer minors.
Invalid TOML produces a failed source with a diagnostic.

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

## Buf manifest version warnings

`buf.yaml` supports format versions `v1beta1`, `v1`, and `v2`. Registry
references from `deps` use `source_group: "deps"`, `origin_kind: "registry"`,
`relationship: "direct"`, and `scope: "runtime"`. Workspace references from
`modules[].path` use `source_group: "modules"`, `origin_kind: "workspace"`,
and `relationship: "inconclusive"`. Legacy `build.roots` are not dependencies.

An explicit unsupported version produces an `unsupported-manifest-version`
warning. Readable references remain in `dependencies`, with `present` presence
and `partial` extraction. With no readable references, the source reports
`unknown` presence and `unsupported` extraction, even for empty declarations.
Supported empty manifests report `absent` presence and `complete` extraction.
Missing versions remain unrecognized. Malformed YAML and incompatible field
types still produce `unknown` presence and `failed` extraction with an error.

## Lockfile version warnings

Deno, NuGet, Swift, Conan, Pixi, Crystal, and Buf lockfiles with an explicit
unsupported `version` retain references that pass the existing extraction rules.
Their analysis is `present` with `partial` extraction when references survive,
or `unknown` with `unsupported` extraction when none survive. Both outcomes
include a warning diagnostic with code `unsupported-lockfile-version`.
Existing incomplete extraction diagnostics remain alongside the version warning.
See [lockfile version compatibility](lockfile-version-compatibility.md) for
the supported version sets and limits of recovery for each format.

## Pixi lockfile packages

For schema 7 `pixi.lock` files, a PyPI selection under an environment's platform
must link to exactly one `pypi` record in the top-level `packages` list. The
artifact URL must match exactly. The record supplies the explicit package name
and version for a remote wheel or source archive served over HTTP or HTTPS.
The version keeps its YAML scalar spelling, including trailing zeros in
unquoted numeric versions. YAML aliases can supply selections and record fields.
Local and editable projects, Git sources, Conda entries, and unselected package
records are skipped.

Each name and version pair appears once per lockfile, even when multiple
platforms select it. Different versions of a package have separate references.
References have `package_type: "pypi"` and `raw` in `name==version` form.

An unreadable selection or a selected remote artifact with an unusable package
record produces an extraction diagnostic. Affected scans report `partial`
when other references are available and `unsupported` when none are available.
Invalid YAML and duplicate keys in the root, environment, platform, or package
record mappings report failed extraction.

## uv.lock editable roots

An editable project at `.` or `./` also appears in `dependencies` when it has a recorded version
and a resolved dependency edge from another package uniquely selects it.
Matching uses the normalized Python package name and any exact version or
source selector on the edge. Package dependency lists, optional dependencies,
and development groups can supply edges. Metadata declarations and self-edges
do not qualify. Virtual projects and explicit workspace sources appear only in `projects` when versioned.

The reference has `origin_kind: "path"`, `raw` in `name==version` form, and
the name, version, and any resolution markers from the selected package entry.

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
| `version` | Selected version or revision, commonly obtained from a lockfile. | Free-form native value. An exact declaration belongs in `version_constraint`, not here. Exception: a `go.mod` requirement puts its version here, because `go.mod` names the version the build uses; see [Go module requirements](#go-module-requirements). |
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

## Go checksum references

`go.sum` sources retain form `checksum-file` and role `integrity`. Each distinct
module path and version produces one reference with `package_type: "golang"`,
`name` set to the module path, and `version` set to the recorded version.
`raw` contains the module path, a space, and the version. A trailing `/go.mod`
on the recorded version is removed before deduplication. Module path suffixes
such as `/v2` remain intact. Checksums are not exported or verified. These
records may include historical versions and do not describe the selected build
list or direct versus indirect requirements.

## NuGet runtime dependency manifests

In `*.deps.json`, each `libraries` entry with `type: "package"` and a valid
`PackageId/version` key produces one NuGet reference. The manifest must name
a runtime target present in `targets`. The full key is preserved in `raw`,
its package ID in `name`, and its selected version in `version`. The
`source_group` is `libraries`. Project entries appear in `projects`. Assembly references are excluded.

## NuGet MSBuild files

MSBuild project files, `Directory.Build.props`, `Directory.Build.targets`, and
`Directory.Packages.props` emit explicit NuGet `PackageReference` items from
item groups, including groups inside `Choose` branches and `Target` elements.
`Directory.Packages.props` also emits `PackageVersion` catalog entries.
Each item's XML element name is its `source_group`. Include references are
direct. Update references and catalog entries have an inconclusive relationship.

Versions are declaration constraints, including any NuGet range syntax. The
analyzer reads local unconditional property values and records conditions on
items and their enclosing elements below `Project` in `attributes.condition`.
A child `Version` or `VersionOverride` condition goes in
`attributes.version_condition` and applies to that version metadata. If the
item has any such conditions,
each distinct declared version and predicate produces a reference with the
same item condition. These references describe declarations and leave version
selection, imports, target execution, and item removals to MSBuild.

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

### Compiled Python requirements locks

The `python-compiled-requirements-lock` detector reports pip-format `.lock`
files with the `lockfile` form after other built-in and extension detectors
have had a chance to recognize them. Registry requirements keep the original
`version_constraint` and derive `vers` when possible. The parser preserves
environment markers in `attributes.marker` and pip artifact hashes in
`attributes.hashes` as comma-separated `algorithm:digest` values. Direct
references keep their URL, Git, or local path origin.

### Poetry declarations

The built-in `python-pyproject` detector keeps the serialized assignment in
`raw` and the table path in `source_group`. Structured entries report
`relationship: "direct"`. Main entries use runtime scope, legacy and other
named groups use development scope, and groups named `test`, `tests`, or
`build` use the corresponding scope. An entry or group declared optional uses
optional scope.

Registry strings and inline `version` fields keep their native pins and ranges
in `version_constraint`. The detector derives `vers` for plain comparisons and
`*`. Other Poetry range syntax stays in `version_constraint`. Inline
`source` values record the named registry in `attributes.registry`. Direct
Git, URL, and local `path` or `file` dependencies report their `origin_kind` and
`attributes.source_url` or `attributes.source_path`. A Git revision, branch,
or tag appears in `attributes.source_ref` with its corresponding
`attributes.source_ref_kind`. A version field beside a direct locator remains
in `raw`. Invalid constraints and alternative declaration lists also remain in
`raw`.

The detector copies `markers`, `python`, and `platform` from inline tables to
`attributes.marker`, `attributes.python`, and `attributes.platform`. It
preserves these as declarations without evaluating them.

### Poetry Git lockfile records

For Git packages in `poetry.lock`, `origin_kind` is `git` and
`attributes.source_url` records the repository URL when present. A nonempty
`resolved_reference` is reported as `attributes.source_ref` with
`attributes.source_ref_kind` set to `revision`. The requested `reference`
appears in `attributes.source_requested_ref` when present. The `version` field
comes from the package's explicit `version` entry. With no resolved revision,
`version` is omitted and the requested ref stays in `attributes.source_ref`.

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

### Maven profiles

Maven POM references use the following source groups. Profile declarations add
a `profiles.<id>.` prefix, for example `profiles.docs.reporting.plugins`.

| Source group | Relationship | Scope |
| --- | --- | --- |
| `dependencies` | `direct` | From the dependency declaration |
| `inherited.dependencies` | `direct` | From the parent dependency declaration |
| `dependencyManagement` | `inconclusive` | From the dependency declaration |
| `build.plugins` | `direct` | `build` |
| `build.pluginManagement` | `inconclusive` | `build` |
| `build.plugins.dependencies` | `direct` | `build` |
| `build.pluginManagement.dependencies` | `inconclusive` | `build` |
| `reporting.plugins` | `direct` | `build` |
| `build.extensions` (project only) | `direct` | `build` |

When a direct dependency omits its version, deplens looks for a matching
`dependencyManagement` entry. The key consists of group, artifact, type
(default `jar`), and classifier (default empty). A profile's own management
takes precedence over project management for dependencies in that profile.
The project takes precedence over its nearest local parent, then more distant
parents. Version expressions use the consuming project's or profile's properties.

When lookup succeeds, `version_constraint` and `vers` use the same normalization
as a declared version. The `raw` field keeps the versionless declaration.
`attributes.maven_managed_by` identifies the management entry's POM path
relative to the scan root and its source group, for example
`parent/pom.xml#dependencyManagement` or `pom.xml#profiles.docs.dependencyManagement`.
An explicit version takes precedence even if its expression cannot be resolved.
Imported BOMs remain declarations, and application dependency management applies
only to project and profile dependencies.

A dependency declared inside a build plugin carries the owning plugin's
`groupId:artifactId` in `attributes.maven_plugin`. Its normalized scope is
`build` even when the dependency declares a Maven scope such as `test`.

For plugins, an omitted `groupId` defaults to `org.apache.maven.plugins`.
A plugin without a declared version has no version constraint. deplens reports
managed plugin declarations separately, even when the same plugin appears in
`build.plugins`.

Profile references use these attributes:

| Attribute | Meaning |
| --- | --- |
| `profile` | Profile ID, with surrounding whitespace removed. |
| `conditional` | Always `"true"`. Profile activity is not evaluated. |
| `maven_activation` | Raw inner XML of the profile's `activation` element, with surrounding whitespace removed. Omitted when no activation element exists. |

Activation XML preserves declared conditions such as `activeByDefault`, JDK,
OS, property, and file requirements. deplens extracts every profile, including
profiles without activation declarations. The references do not assert that a
profile is active in any environment.

During a directory scan, Maven references can use properties from a local parent
POM. An omitted `parent.relativePath` defaults to `../pom.xml`. An empty
`<relativePath/>` disables lookup. An explicit path can name a POM file or a
directory containing `pom.xml`. The candidate must be inside the scan, outside
excluded directories, and match the declared parent group, artifact, and version.
Lookup skips symbolic links and follows up to 32 parent POMs. When both POMs
use the same version expression, such as `${graalvm.version}`, the child can
use the local parent's property value to match its version. A child override
that resolves to a different version prevents the match.

A child overrides properties from its parent chain. Each profile can override
properties for its own references. Parent profile properties are excluded.
Expressions in inherited values use the consuming project's coordinates and
property overrides. For example, `${project.artifactId}` names the child and
`${project.parent.artifactId}` names its declared parent. The `pom.*` aliases
work the same way. The unprefixed aliases `${parent.groupId}`,
`${parent.artifactId}`, and `${parent.version}` use the coordinates in the same
POM's `<parent>` element. An explicit property with the same name takes
precedence over an unprefixed alias.

An explicitly empty property contributes an empty string, including when
inherited or used to override a parent property. A version expression that
resolves to an empty string leaves the dependency without a version constraint.
The `raw` field keeps the original declaration. An unresolved coordinate or
version keeps its source expression and produces an extraction warning.

During a directory scan, each child also reports dependencies declared in its
local ancestors' project-level `dependencies`. The nearest declaration wins
for the same group, artifact, type, and classifier. Inherited references use
the child's properties and dependency management. Their
`attributes.maven_declared_in` gives the declaring POM's path relative to the
scan root. Parent profiles, plugins, and management entries stay in the
declaring POM's inventory.

If a declared parent is unavailable, the scan warns and keeps references from
the child and any validated parents. With known references the extraction is
partial. With no evidence of any declarations, dependency presence is unknown.

A profile without an ID uses its one-based position, such as
`profiles[2].dependencies` and `profile: "[2]"`. A dependency-bearing profile
without an ID produces a warning and incomplete extraction.

### GitHub Actions local references

Local action and reusable workflow references use `origin_kind: path`. Both
`raw` and `attributes.source_path` preserve the literal `./` target relative
to the repository root. The enclosing source identifies the caller file.
`source_group` identifies the workflow job's steps, the composite action's
`runs.steps`, or the reusable workflow call at `jobs.<id>.uses`. Local
references have no version or version constraint.

### GitHub Actions workflow lockfiles

deplens reads `.github/workflows/actions.lock` versions v0.0.1 through v0.0.3
with the [GitHub Go parser](https://github.com/github/actions-lockfile).
Each dependency's `raw` is the canonical pin, such as `actions/checkout@v7.0.1`.
The parser lowercases the owner and repository and removes legacy digest suffixes.
The `version` is the bare commit hash. The recorded ref appears in
`attributes.source_ref` and can differ from the ref in the pin.

For v0.0.1 and v0.0.2, the repository host is `github.com`. For v0.0.3,
deplens sets `attributes.source_url` only when the entry specifies a hostname.
If the GitHub parser rejects the file, deplens reports the error and emits no pins.

Several workflows can share a pin. deplens reports it once and leaves its
relationship to individual workflows unclassified.

### Gradle version catalogs

Gradle version catalogs preserve rich version fields as `version_require`,
`version_strictly`, `version_prefer`, `version_reject`, and `version_reject_all`.
`version_reject` is a JSON string array encoded as a string, and
`version_reject_all` is the string `"true"` or `"false"`. Referenced versions
also retain `version_ref`. Rich versions leave `version`, `version_constraint`,
and `vers` unset and produce a partial-extraction warning. Their `raw` is
assembled TOML containing the alias declaration and its referenced version,
when present. It preserves unknown fields but does not retain comments or
original whitespace.

### Helm chart dependencies

Helm chart references use `package_type: generic`, `source_group: dependencies`,
`relationship: direct`, and `scope: runtime`. The declared version is a
`version_constraint`, and `raw` uses `name@constraint`. Registry repositories
use `origin_kind: registry` and `attributes.source_url`. A `file://` repository
uses `origin_kind: path` and `attributes.source_path` without the prefix.

For API v1 charts, a sibling `requirements.yaml` dependency list takes precedence
over inline dependencies. deplens reports these references on `Chart.yaml` and
omits the sibling's Ansible source unless it also declares `roles` or
`collections`. Sibling reads stay within the scan root. A chart must declare
both `name` and `version`; an omitted `apiVersion` additionally requires a sibling
dependency list. API v2 charts use their inline declarations.

### Elixir Mix lockfiles

`elixir-mix-lock` reads the literal map format written by Mix, with quoted
keyword keys such as `"plug": {...}`. It never evaluates Elixir code.
Hex entries use the tuple's package name and locked version, which can differ
from the application name in the map key. Nested dependency requirements do
not create additional references. Hex references use `package_type: hex` and
`origin_kind: registry`.

Git entries use the application name and locked commit as `version`, with
`origin_kind: git`. They retain `attributes.source_url`,
`attributes.source_ref`, and `attributes.source_ref_kind: revision`.
Git references leave `package_type` unset. Both entry types use `name@version`
for `raw`, leave constraints and scope unset, and report an inconclusive
relationship because the lockfile does not identify direct dependencies.
Checksums and Git checkout options are not extracted.

Empty maps report absent dependencies and complete extraction. Unsupported
entries, expressions, interpolated strings, and escaped identity strings
produce extraction warnings. Valid references remain available when another
entry is unsupported. Malformed collection delimiters fail extraction.

## Stability and consumer guidance

- The enclosing JSON document's `schema_version` governs the dependency object.
- Adding a new value to an open field or a new `attributes` key does not change
  the object shape. Consumers should preserve and tolerate values they do not
  recognize.
- Use normalized fields for comparisons and policy. Use `raw` for display and
  traceability.
- Do not infer missing classifications. An omitted field means that deplens did
  not provide that fact for this reference.
