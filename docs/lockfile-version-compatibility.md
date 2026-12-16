# Lockfile version compatibility

A lockfile records the version of its own format.
deplens reads the versions in the table below.
For any other explicit version, it reports an `unsupported-lockfile-version` warning and keeps the references it can read.
The table describes deplens support, not every version the upstream tool can read.

## Find lockfiles with an unsupported version

Prerequisites:

- deplens is installed. See [Install](../README.md#install).

1. Scan the project:

   ```shell
   deplens .
   ```

1. In the output, look for `unsupported-lockfile-version`. For a `uv.lock` with `version = 2`, the output is:

   ```plaintext
   uv.lock [lockfile · 1 dependency · partial]
     - requests@2.32.3
     warning [unsupported-lockfile-version]: uv lockfile version 2 is unsupported. Dependency extraction may be incomplete.
   ```

## Results for an unsupported version

An explicit unsupported version produces an `unsupported-lockfile-version` warning:

- When deplens can read references, the source has presence `present` and extraction `partial`.
- When it reads no references, the source has presence `unknown` and extraction `unsupported`. This includes an empty lockfile.

Other diagnostics for incomplete extraction stay in the output. See [Analysis states](json-output.md#analysis-states).

## Supported versions and upstream evidence

| Source | Supported version values | Compatibility evidence |
| --- | --- | --- |
| uv `uv.lock` | Integer `version = 1` | [uv's reader](https://github.com/astral-sh/uv/blob/3632192b759629547739e40e182032d0321f1988/crates/uv-lock/src/lock/mod.rs). The `revision` field is [backward compatible](https://docs.astral.sh/uv/concepts/resolution/#lockfile-versioning) and does not produce a warning. |
| Poetry `poetry.lock` | Metadata `lock-version` with major version 1 or 2 | [Poetry's `>=1,<3` read range](https://github.com/python-poetry/poetry/blob/3e3f1827b91d1c9b11be8fe6a8bcdb59732d2bfe/src/poetry/packages/locker.py). |
| PDM `pdm.lock` | Major 4 through minor 6, with any patch version | [PDM's 4.6.0 compatibility check](https://github.com/pdm-project/pdm/blob/944a6f8fd09d10e149486675584bdafcf86343c3/src/pdm/project/lockfile/pdmlock.py). deplens checks both metadata `lock_version` and the top-level `version`. Upstream PDM reads only the metadata field. Each distinct unsupported value produces a warning. |
| PyPA `pylock.toml` and named variants | Major 1, with any minor version | [PyPA's major/minor rules](https://packaging.python.org/en/latest/specifications/pylock-toml/#lock-version). deplens warns on an unknown major instead of stopping, and does not validate unknown keys in newer minor versions. |
| Pipenv `Pipfile.lock` | Integer `_meta.pipfile-spec = 6` | The [Pipenv reference implementation's current spec](https://github.com/pypa/pipenv/blob/98e32ce6dcb84b69379907efdde232df71bcb6b9/pipenv/vendor/plette/lockfiles.py). The field names the file format, not the Pipenv release. |
| npm `package-lock.json` and `npm-shrinkwrap.json` | Integers `1`, `2`, `3`. `4` and `5` only for a Meteor `npm-shrinkwrap.json` inside a `.npm` directory. | None |
| pnpm `pnpm-lock.yaml` | Major versions `5`, `6`, `9`, `13` | None |
| Bun `bun.lock` | Integers `0` through `3` | None |
| Yarn Classic `yarn.lock` | Header `v0` or `v1`, including zero-padded values | See [Yarn lockfile versions](dependency-reference.md#yarn-lockfile-versions). |
| Yarn Berry `yarn.lock` | `__metadata.version` `1` through `10` | See [Yarn lockfile versions](dependency-reference.md#yarn-lockfile-versions). The values are format versions, not Yarn release numbers. |
| Cargo `Cargo.lock` | Integers `3`, `4`, and files without `version` | [Stable Cargo reader](https://github.com/rust-lang/cargo/blob/366e562c2b856ae6f1b31aeb3068438f2bc0cf37/src/resolver/encode.rs#L145-L165). The legacy V1 and V2 formats omit the field, so an explicit `1` or `2` is unsupported. Version 5 is experimental. A file without `version` needs at least one `[[package]]` entry with a name and a version. |
| Nix `flake.lock` | Integers `5`, `6`, `7` | [Nix reader](https://github.com/NixOS/nix/blob/bda79ed5f29e7cf96393f2b05bf6d6b17ab97fe1/src/libflake/lockfile.cc#L122-L168). |
| Julia `Manifest.toml` | `manifest_format` strings with major version 1 or 2, including newer 2.x versions | [Pkg's reader](https://github.com/JuliaLang/Pkg.jl/blob/9b2dc8e5eb2c6c6f9a934f95c67887d0ad6a21dc/src/manifest.jl). Version syntax follows [Julia's `VersionNumber`](https://github.com/JuliaLang/julia/blob/8f0cfa8fcadee72312c55013b0ab094c80936b13/base/version.jl). |
| Rebar `rebar.lock` | An unversioned list, and string tags `1.1.0` and `1.2.0` | [Rebar's supported versions](https://github.com/erlang/rebar3/blob/4990da474ff7e3ed822aa9b90e696dfd6616aac2/apps/rebar/src/rebar.hrl). Other string tags produce a warning, as in [Rebar's reader](https://github.com/erlang/rebar3/blob/4990da474ff7e3ed822aa9b90e696dfd6616aac2/apps/rebar/src/rebar_config.erl). |
| Jsonnet `jsonnetfile.lock.json` | Integers `0`, `1` | [The jsonnet-bundler reader](https://github.com/jsonnet-bundler/jsonnet-bundler/blob/1ed9abf9464091454c4a4248e7cb2380b60fb074/pkg/jsonnetfile/jsonnetfile.go). |
| Deno `deno.lock` | Strings `1` through `5` | [Deno reader](https://github.com/denoland/deno/blob/e619bfc68843e4f0b4333622a979e2e9d47ae4b8/libs/lockfile/lib.rs) transforms versions 2 through 4 to 5. Historical v1 has no version header. Keep deplens' existing acceptance of explicit `1`; headerless files remain unrecognized. |
| NuGet `packages.lock.json` | Integers `1`, `2` | [NuGet reader](https://github.com/NuGet/NuGet.Client/blob/7a84dac70389380433c19c244f6c26fc2df55688/src/NuGet.Core/NuGet.ProjectModel/ProjectLockFile/PackagesLockFileFormat.cs) reads v1/v2 dependencies by framework. V3 uses alias keys at the root and remains unsupported here. |
| Swift `Package.resolved` | Integers `1`, `2`, `3` | [Swift storage](https://github.com/swiftlang/swift-package-manager/blob/8b500f898137eaf55a74832b90a84d23992b2378/Sources/PackageGraph/ResolvedPackagesStore.swift) uses `object.pins` in v1, top-level `pins` in v2/v3, and adds `originHash` in v3. |
| Conan `conan.lock` | Strings `0.4`, `0.5` | [Conan 1](https://github.com/conan-io/conan/blob/a249ba4ace8e10e366d1c3248617ddad44c1adec/conans/model/graph_lock.py) uses graph nodes in v0.4. [Conan 2](https://github.com/conan-io/conan/blob/b8b50f879e3915274b7082648bc93426732bd42f/conan/internal/model/lockfile.py) uses requirement lists in v0.5. |
| Pixi `pixi.lock` | Integer `7` | [Rattler versions](https://github.com/conda/rattler/blob/1d72701fa2212b1f1b6e4f0b8416e7d4d3290cf5/crates/rattler_lock/src/file_format_version.rs) define versions 1 through 7 with layout changes. Version 6 changes package locators; v7 adds relative paths. deplens supports only schema 7. |
| Crystal `shard.lock` | Exact `1.0`, `2.0` | [Shards reader](https://github.com/crystal-lang/shards/blob/f4595e712fb362eb447998981cbf03073d7136a0/src/lock.cr) accepts these exact versions and reads both through the shard dependency representation. |
| Buf `buf.lock` | Exact `v1`, `v2` | [Buf reader](https://github.com/bufbuild/buf/blob/6a58a10b603381bf3c3d3ac0dc8ab4672de8f400/private/bufpkg/bufconfig/buf_lock_file.go) uses the same legacy dependency shape for `v1beta1` and `v1`, and a named-module shape for `v2`. `v1beta1` remains outside deplens' supported set. |

## Recovery limits

- Python: missing and malformed version metadata keeps its earlier handling. The PyPA and Pipfile analyzers ignore malformed metadata. Typed TOML decoding errors still fail extraction. An empty supported PyPA lockfile produces no source result.
- Cargo: TOML has no null value. `version = null` and malformed version fields fail parsing.
- Nix: extraction reads only GitHub inputs with `owner`, `repo`, and `rev` in `locked`. A version 5 input that keeps its revision only in the separate `info` object produces an incomplete-extraction diagnostic. An unsupported lockfile without the known `root` and `nodes` layout reports presence `unknown`. A missing or null version is not recognized.
- Julia: missing format metadata keeps legacy `[[Package]]` extraction. Non-string or malformed version metadata keeps its earlier handling.
- Rebar: atom tags and unrecognized tuple shapes keep their earlier handling.
- Jsonnet: missing and null versions keep legacy extraction. Version metadata with an invalid type or integer representation is ignored. Dependency arrays use the Git reference extraction.
- Malformed TOML, Erlang, and JSON syntax produces a parse error.
- Deno reads remote URL keys and resolved JSR/npm package keys from the known
  nested and top-level maps. It does not derive references from specifiers.
- NuGet reads resolved packages only from the known framework dependency maps.
  A v3 alias layout is visible with unknown presence and unsupported extraction.
  Supporting its new layout requires a separate parser change.
- Swift tries both pin locations for unsupported versions. Pins still require
  an identity, source location, and resolved revision.
- Conan tries both requirement lists and graph nodes for unsupported versions.
  The existing per-reference validation and source groups still apply.
- Pixi requires the existing selection-to-artifact join, explicit name and
  version, and unique package metadata. Earlier `kind`/`url` records and
  dependency identities inferred from artifact filenames are not recovered.
  Unsupported versions without the known layout remain visible without references.
- Crystal keeps the existing source and resolved-version requirements for shards.
- Buf tries named modules and legacy remote/owner/repository fields. Conflicting
  names in those layouts are not recovered. Every reference requires a commit.

For Deno, NuGet, Swift, Conan, Pixi, Crystal, and Buf, missing, null, and empty string version values keep their earlier handling.
Malformed JSON/YAML and values that fail the typed decoders still fail.
Pixi rejects non-integer schema values.

## Related topics

- [Dependency coverage](dependency-coverage.md)
- [Analysis states](json-output.md#analysis-states)
- [Diagnostic codes](json-output.md#diagnostic-codes)

## Troubleshooting

### Warning: `unsupported-lockfile-version`

The lockfile declares a format version that is not in the [supported versions table](#supported-versions-and-upstream-evidence).
The references deplens kept are correct but can be incomplete. For a complete list, write the lockfile in a supported version.
