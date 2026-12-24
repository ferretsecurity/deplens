# Ruby, .NET, Haskell, Elixir, Julia, and Buf

deplens reads these Ruby, .NET, Haskell, Elixir, Julia, and Buf files.
For the fields of each dependency, see [Dependency reference](../dependency-reference.md).
For the files of other ecosystems, see [Dependency coverage](../dependency-coverage.md).

`identified only` means that deplens found the file but does not read it.

## Ruby

| File | Detector | What deplens reports |
|------|----------|----------------------|
| `.ruby-version` | `tool-version-file` | The Ruby [version constraint](../dependency-reference.md#tool-version-files). |
| `Gemfile` | `ruby-gemfile` | Each `gem` and the literal Ruby runtime requirement, with their version constraints. |
| `Gemfile.lock`, `Gemfile.next.lock` | `ruby-gemfile-lock` | Each gem, with its locked version. See [Gemfile.lock](#gemfilelock). |
| `*.gemspec` | `ruby-gemspec` | Each `add_dependency`, `add_runtime_dependency`, and `add_development_dependency`, with its version constraint. |
| `gemfiles/*.gemfile` | `ruby-appraisal` | The file only, as `identified only`. |

A gem can use a local variable for its version.
For example, after `version = "~> 3.0"`, the call `gem "rack", version` gives `rack` the constraint `~> 3.0`.
deplens reads literal string assignments without executing Ruby.

A gem inherits the source of its enclosing `git`, `path`, or `source` block.
A source on the gem itself takes precedence.
For example, both `git: "https://github.com/rails/rails.git"` and `:git => "https://github.com/rails/rails.git"` set the Git repository.

The shorthand `github: "rails"` names the repository `rails/rails`.

deplens reads a top-level `ruby` call with one quoted requirement, such as `ruby '>= 3.2.0'`, before arbitrary Ruby code.
It reports the runtime as a build dependency.
A runtime requirement alone does not trigger a missing lockfile finding.

In gemspecs, deplens reads quoted names and literal names such as `%q<rake>.freeze`.
It skips commands, file lists such as `%W[lib/*]`, and heredoc content.

### Gemfile.lock

deplens reads `Gemfile.lock` and `Gemfile.next.lock` as two sources, each at its own path.
Each spec is one dependency with its version in `version`.
A gem in the `DEPENDENCIES` list has `relationship: "direct"`, and the other gems have `relationship: "transitive"`.

A spec can have a platform suffix.
For example, `ffi (1.17.4-x86_64-linux-gnu)` gives:

- `raw`: `ffi@1.17.4-x86_64-linux-gnu`
- `version`: `1.17.4`
- `attributes.platform`: `x86_64-linux-gnu`

Each platform of a gem is a separate dependency.
deplens reports every platform in the specs, whatever the `PLATFORMS` list says.

## .NET

| File | Detector | What deplens reports |
|------|----------|----------------------|
| `*.csproj`, `*.fsproj`, `*.vbproj` | `dotnet-csproj`, `dotnet-fsproj`, `dotnet-vbproj` | Each `PackageReference`, with its version constraint. See [MSBuild files](#msbuild-files). |
| `Directory.Build.props`, `Directory.Build.targets` | `dotnet-directory-build` | Each `PackageReference`, with its version constraint. |
| `Directory.Packages.props` | `dotnet-directory-packages-props` | Each `PackageVersion`, `PackageReference`, and `GlobalPackageReference`, with its version constraint. |
| `packages.config` | `dotnet-packages-config` | Each `package`, with its version. |
| `packages.lock.json` | `dotnet-packages-lock` | Each package of each target framework, with its locked version. |
| `*.deps.json` | `dotnet-deps-json` | Each package library, with its version. See [deps.json](#depsjson). |
| `paket.dependencies` | `dotnet-paket-dependencies` | Each `nuget`, `clitool`, `git`, `github`, `gist`, and `http` line of each group. |
| `paket.lock` | `dotnet-paket-lock` | Each package of each group, with its locked version. |
| `paket.references` | `dotnet-paket-references` | Each package name of each group. |
| Other `*.props` and `*.targets` files | `dotnet-msbuild-packages` | NuGet package items, versioned SDKs, and command-line tools. |
| `global.json` | `dotnet-global-json` | The .NET SDK version in `sdk.version` and the package versions in `msbuild-sdks`. |
| `dotnet-tools.json` | `dotnet-tools-manifest` | Each tool with a version and commands in a version 1 manifest with a Boolean `isRoot`. Under `.config`, deplens also identifies unsupported manifests. |

For `github forki/FsUnit:master FsUnit.fs` in `paket.dependencies`, deplens records `master` in `attributes.source_ref` and `FsUnit.fs` in `attributes.source_path`.

### MSBuild files

deplens reads `PackageReference` items in project files, `Directory.Build.props`, `Directory.Build.targets`, and `Directory.Packages.props`.
In `Directory.Packages.props`, it also reads `PackageVersion` and `GlobalPackageReference` items.
In other shared `.props` and `.targets` files, deplens reads all three items with literal package names.
Across these files and projects, deplens also reads versioned SDKs and `DotNetCliToolReference` items.
It reads package items in every `ItemGroup`, also inside `Choose` branches and `Target` elements.
It skips `Reference` items.

- `source_group` is the element name.
- A `GlobalPackageReference` item has `scope: "build"`.
- An `Include` item has `relationship: "direct"`.
- An `Update` item has `relationship: "inconclusive"` and `attributes.item_operation: "Update"`.
- A `PackageVersion` item has `relationship: "inconclusive"`.
- The version is in `version_constraint`, as written, such as the range `[2.1.0,3.0.0)`.

deplens replaces a property, such as `$(LoggingVersion)`, with its value when the same file sets the property without a condition.
If one property refers to another, deplens uses the value at the time of the assignment.
Any other property gives a `dependency-extraction-incomplete` warning, and `version_constraint` keeps the property text.

A condition on the item, or on an element around it below `Project`, is in `attributes.condition`.
A condition on a child `Version` or `VersionOverride` element is in `attributes.version_condition`.
Each version with its condition is a separate dependency.
For example:

```xml
<PackageReference Include="D">
  <Version Condition="'$(TF)'=='net8.0'">8.0.0</Version>
  <Version Condition="'$(TF)'=='net9.0'">9.0.0</Version>
</PackageReference>
```

gives `D@8.0.0` and `D@9.0.0`, each with its condition.

deplens does not import other files, run targets, or apply `Remove` items.
It does not choose the version that MSBuild uses.

### deps.json

deplens reads a `*.deps.json` file only when `runtimeTarget.name` names an entry in `targets`.
Otherwise, deplens does not report the file.

Each `libraries` entry with `type: "package"` is one dependency with `source_group: "libraries"`.
For the key `Newtonsoft.Json/13.0.3`, `raw` is the key, `name` is `Newtonsoft.Json`, and `version` is `13.0.3`.
A key without a package ID and an exact version gives a `dependency-extraction-incomplete` warning.

An entry with `type: "project"` goes in the `projects` list of the source.
See [Project identities](../dependency-reference.md#project-identities).
deplens skips entries with other types, such as `reference`.

## Haskell

| File | Detector | What deplens reports |
|------|----------|----------------------|
| `*.cabal` | `haskell-cabal` | Each `build-depends` entry of each component, with its version constraint. |
| `package.yaml` | `haskell-package-yaml` | Each `dependencies` entry of the package and of each component, with its version constraint. |
| `stack.yaml` | `haskell-stack` | Each `extra-deps` entry in a file with `snapshot` or `resolver`. |
| `stack.yaml.lock` | `haskell-stack-lock` | Each package, with its locked version. See [stack.yaml.lock](#stackyamllock). |
| `cabal.project.freeze` | `haskell-cabal-project-freeze` | Each `constraints` entry, with its version. |
| `cabal.project` | `haskell-cabal-project` | The file only, as `identified only`. |

In an Hpack `package.yaml`, `dependencies` can be a list or a mapping from package names to version constraints.
For a dependency under `when`, deplens records the condition in `attributes.condition`.
It reports both branches of a conditional without evaluating it.

### stack.yaml.lock

Each Hackage entry in `packages[].original.hackage` is one dependency, with `relationship: "inconclusive"`.
deplens takes the name and the version from the coordinate.

For `name-version@sha256:<digest>,<size>`, `raw` is the full coordinate and `version` is the version only.
The digest must have 64 hexadecimal digits, and the size must be a decimal number.
Any other coordinate gives a `dependency-extraction-incomplete` warning.

## Elixir

| File | Detector | What deplens reports |
|------|----------|----------------------|
| `mix.exs` | `elixir-mix` | Each entry in `deps`, with its version constraint. |
| `mix.lock` | `elixir-mix-lock` | Each Hex and Git entry, with its locked version. See [mix.lock](#mixlock). |

In `mix.exs`, deplens reads a literal dependency list in the `deps:` entry of `project/0` or in a `deps` function.
A literal `git:` option sets `attributes.source_url`.
A `github:` option expands to a GitHub repository URL.
With `in_umbrella: true`, the path is `../` followed by the application name.
The `hex:` option gives the package name when it differs from the application name.
A literal `path:` option sets `attributes.path`.
deplens also reads a Git branch, tag, or ref from the same tuple.

### mix.lock

deplens reads the map that Mix writes, with quoted keys such as `"plug": {...}`.
It does not run Elixir code.

Each entry is one dependency.
`raw` is `name@version`, and there is no version constraint or scope.
The relationship is `inconclusive`, because the lockfile does not say which dependencies are direct.

| Entry | `name` | `version` | Other fields |
|-------|--------|-----------|--------------|
| `:hex` | The package name in the entry, which can differ from the key | The locked version | `package_type: "hex"`, `origin_kind: "registry"` |
| `:git` | The key | The locked commit | `origin_kind: "git"`, `attributes.source_url`, `attributes.source_ref`, `attributes.source_ref_kind: "revision"`, no `package_type` |

deplens does not report the requirements inside an entry, checksums, or Git checkout options.

An empty map has no dependencies.
An entry of another type, such as `:path`, gives a `dependency-extraction-incomplete` warning.
So does an expression, or a string with `#{...}` interpolation or a backslash escape.
The other entries are still reported.
A map with a missing or broken delimiter fails.

## Julia

| File | Detector | What deplens reports |
|------|----------|----------------------|
| `Project.toml` | `julia-project` | Each `[deps]` and `[extras]` entry, with its `[compat]` version constraint. |
| `Manifest.toml` and versioned files such as `Manifest-v1.11.toml` | `julia-manifest` | Each package, with its version. See [Manifest.toml](#manifesttoml). |

deplens treats each `Project.toml` as the active project.
For a dependency in `[sources]`, it reports the repository URL or local path alongside the UUID and any version constraint.
It keeps `rev` in `attributes.source_ref` and `subdir` in `attributes.subdir`.

### Manifest.toml

deplens reads `[[Package]]` records of the old format and `[[deps.Package]]` records of the new format.
Each record with a `uuid` is one dependency, with its UUID in `attributes.uuid` and its version, if any, in `version`.
`source_group` is the record name, such as `JSON` or `deps.JSON`.
`raw` is `name@version`, or `name` for a record without a version, such as a standard library.

deplens skips other keys and tables, also the extension and weak dependency tables inside a record.
It does not set the origin, the scope, or the relationship.

## Buf

| File | Detector | What deplens reports |
|------|----------|----------------------|
| `buf.yaml` | `buf` | Each `deps` entry and each `modules` path. See [buf.yaml](#bufyaml). |
| `buf.lock` | `buf-lock` | Each dependency, with its locked commit. |

### buf.yaml

deplens reads `buf.yaml` versions `v1beta1`, `v1`, and `v2`.

| Field | `source_group` | `origin_kind` | `relationship` |
|-------|----------------|---------------|----------------|
| `deps` | `deps` | `registry` | `direct` |
| `modules[].path` | `modules` | `workspace` | `inconclusive` |

For a dependency such as `buf.build/bufbuild/protovalidate:v1.1.1`, `name` holds the module path and `version_constraint` holds the label or commit after the colon.
The full entry stays in `raw`.

The `build.roots` of `v1beta1` are import paths, not dependencies.
See the [Buf `v1beta1` configuration reference](https://buf.build/docs/configuration/v1beta1/buf-yaml/#roots).

The `version` sets what deplens reports:

| `buf.yaml` | Result |
|------------|--------|
| A supported version, with no `deps` or `modules` | No dependencies. |
| Another version, such as `v3`, with references that deplens can read | The references, `partial`, and an `unsupported-manifest-version` warning. |
| Another version, with no references that deplens can read, such as empty `deps` or `imports` | `identified only`, and an `unsupported-manifest-version` warning. |
| No `version` | Nothing. deplens does not report the file. |
| YAML that does not parse, or a field of the wrong type | `analysis failed`, and a `source-analysis-failed` error. |

## Homebrew formulae

deplens reads unconditional `depends_on` strings at class indentation.
The `:build` and `:test` qualifiers set the scope. Other unqualified dependencies have runtime scope.

In `Formula/**/*.rb`, deplens reads literal URLs in a formula class or its `stable` block.
It uses indentation to identify these fields and stops at a possible heredoc.
For Git sources, deplens reads literal revisions and tags, including GitHub archive tags that contain slashes.
deplens reads stable source URLs, including PyPI and Cargo archives, and matches release filenames to formula names.

## Related topics

- [Dependency reference](../dependency-reference.md), for the fields of each dependency
- [Dependency coverage](../dependency-coverage.md), for every built-in detector
- [Lockfile version compatibility](../lockfile-version-compatibility.md), for lockfile versions that deplens supports
