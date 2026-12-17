# Ruby, .NET, Haskell, Elixir, Julia, and Buf

## Ruby

`ruby-gemfile-lock` extracts resolved gems from both `Gemfile.lock` and `Gemfile.next.lock`. Each lockfile is reported at its own path. The analyzer records a platform suffix separately from the gem version and retains the full spec in `raw`.

## Haskell

The `haskell-stack-lock` analyzer extracts resolved Hackage versions from plain package coordinates and coordinates with a SHA-256 digest and size in `stack.yaml.lock`. See [Stack lockfile packages](#stack-lockfile-packages) for the output fields.

## Julia

The `julia-manifest` analyzer extracts package names, optional selected versions, and UUIDs from legacy `[[Package]]` and modern `[[deps.Package]]` records. Scalar manifest metadata, ordinary tables, and array records without a package UUID do not produce dependency references. It does not infer origin, scope, or direct versus transitive relationships.

## Buf

The `buf` manifest analyzer supports `buf.yaml` versions `v1beta1`, `v1`, and
`v2`. It reads registry references from `deps` and workspace references from
`modules[].path`. Legacy `build.roots` are import paths, not dependencies, as
documented in the [Buf `v1beta1` configuration reference](https://buf.build/docs/configuration/v1beta1/buf-yaml/#roots).
Explicit unknown versions retain readable references with an
`unsupported-manifest-version` warning and `present` / `partial` analysis.
When no references can be read, including unfamiliar layouts such as `imports`,
the result is `unknown` / `unsupported` with the same warning.
Missing versions remain unrecognized; malformed YAML or incompatible field
types fail analysis.

## Bundler lockfile gems

`Gemfile.lock` and `Gemfile.next.lock` record the selected gem release in
`version`. For a platform-specific spec such as `ffi (1.17.4-x86_64-linux-gnu)`,
`raw` retains `ffi@1.17.4-x86_64-linux-gnu` and `attributes.platform` retains
`x86_64-linux-gnu`. Each platform variant keeps its own reference. The
`PLATFORMS` list describes the bundle's target platforms.

## Stack lockfile packages

Hackage entries in `stack.yaml.lock` take their name and resolved version from
`packages[].original.hackage`. For a `name-version@sha256:<digest>,<size>`
coordinate, `raw` keeps the full value and `version` contains only the package
version. The suffix must contain a 64-digit hexadecimal digest and a decimal
byte size. Malformed coordinates produce an extraction diagnostic.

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

## Elixir Mix lockfiles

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
