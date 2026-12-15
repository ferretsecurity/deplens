# Lockfile version compatibility

This reference covers Deno, NuGet, Swift, Conan, Pixi, Crystal, and Buf lockfiles.
The supported version sets below preserve existing deplens behavior.
They describe deplens support, not every version the upstream tool can read.

An explicit unsupported `version` produces an `unsupported-lockfile-version`
warning. Recoverable references produce `present` presence and `partial`
extraction. Without references, the source has `unknown` presence and
`unsupported` extraction, including an empty lockfile. Existing incomplete
extraction diagnostics remain visible.

## Supported versions and upstream evidence

| Source | Supported version values | Compatibility evidence |
| --- | --- | --- |
| Deno `deno.lock` | Strings `1` through `5` | [Deno reader](https://github.com/denoland/deno/blob/e619bfc68843e4f0b4333622a979e2e9d47ae4b8/libs/lockfile/lib.rs) transforms versions 2 through 4 to 5. Historical v1 has no version header. Keep deplens' existing acceptance of explicit `1`; headerless files remain unrecognized. |
| NuGet `packages.lock.json` | Integers `1`, `2` | [NuGet reader](https://github.com/NuGet/NuGet.Client/blob/7a84dac70389380433c19c244f6c26fc2df55688/src/NuGet.Core/NuGet.ProjectModel/ProjectLockFile/PackagesLockFileFormat.cs) reads v1/v2 dependencies by framework. V3 uses alias keys at the root and remains unsupported here. |
| Swift `Package.resolved` | Integers `1`, `2`, `3` | [Swift storage](https://github.com/swiftlang/swift-package-manager/blob/8b500f898137eaf55a74832b90a84d23992b2378/Sources/PackageGraph/ResolvedPackagesStore.swift) uses `object.pins` in v1, top-level `pins` in v2/v3, and adds `originHash` in v3. |
| Conan `conan.lock` | Strings `0.4`, `0.5` | [Conan 1](https://github.com/conan-io/conan/blob/a249ba4ace8e10e366d1c3248617ddad44c1adec/conans/model/graph_lock.py) uses graph nodes in v0.4. [Conan 2](https://github.com/conan-io/conan/blob/b8b50f879e3915274b7082648bc93426732bd42f/conan/internal/model/lockfile.py) uses requirement lists in v0.5. |
| Pixi `pixi.lock` | Integer `7` | [Rattler versions](https://github.com/conda/rattler/blob/1d72701fa2212b1f1b6e4f0b8416e7d4d3290cf5/crates/rattler_lock/src/file_format_version.rs) define versions 1 through 7 with layout changes. Version 6 changes package locators; v7 adds relative paths. Deplens still supports only schema 7. |
| Crystal `shard.lock` | Exact `1.0`, `2.0` | [Shards reader](https://github.com/crystal-lang/shards/blob/f4595e712fb362eb447998981cbf03073d7136a0/src/lock.cr) accepts these exact versions and reads both through the shard dependency representation. |
| Buf `buf.lock` | Exact `v1`, `v2` | [Buf reader](https://github.com/bufbuild/buf/blob/6a58a10b603381bf3c3d3ac0dc8ab4672de8f400/private/bufpkg/bufconfig/buf_lock_file.go) uses the same legacy dependency shape for `v1beta1` and `v1`, and a named-module shape for `v2`. `v1beta1` remains outside deplens' supported set. |

## Recovery limits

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

Missing, null, and empty string version values keep their existing behavior.
Malformed JSON/YAML and values that fail the existing typed decoders still fail.
Pixi keeps its existing rejection of non-integer schema values and its existing
behavior for dependency-free supported schema 7 files. There is no new numeric
cutoff or change to the supported version sets.
