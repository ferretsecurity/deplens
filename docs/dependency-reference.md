# Dependency reference

A dependency reference is one dependency value extracted from a dependency
source. It preserves a source-facing representation and adds normalized fields
when the analyzer can determine them.

Dependency references are part of the versioned JSON output. This document
describes the dependency object in JSON schema version 1.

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

## Stack lockfile packages

Hackage entries in `stack.yaml.lock` take their name and resolved version from
`packages[].original.hackage`. For a `name-version@sha256:<digest>,<size>`
coordinate, `raw` keeps the full value and `version` contains only the package
version. The suffix must contain a 64-digit hexadecimal digest and a decimal
byte size. Malformed coordinates produce an extraction diagnostic.

## Go build requirements

In `go.mod`, `go 1.23` produces a generic build reference named `go` with
`source_group` of `go` and `version_constraint` of `>= 1.23`. A suggestion
such as `toolchain go1.23.4` has group `toolchain` and version `1.23.4`.
This describes the declaration. Deplens does not check the installed toolchain.
`toolchain default` adds no version. Neither directive requires a `go.sum`.
If the full module file fails to parse, Deplens checks literal `go` and
`toolchain` lines immediately following a single-line module declaration.
Successful recovery reports partial extraction with the original parse error.
It does not infer module dependencies from the malformed file.

## Go module replacements

Each `go.mod` requirement keeps its declared `name` and `version`. When the same
manifest contains a matching `replace` directive, `attributes.replacement_name`
and `attributes.replacement_version` identify the target module. A local
directory target has only `attributes.replacement_path`, with the path as
written in the manifest. A version-specific match takes precedence over a
replacement for all versions of that module. Unmatched directives add no
dependency entries.

## Typst imports

In `.typ` files, a line starting with `#import "@preview/example:1.2.3"`
produces a direct generic build dependency named `preview/example` with
version `1.2.3`. The `raw` field preserves the text inside the quotes.
Literal `.typ` paths in `#import` and `#include` use `origin_kind: path`
and `attributes.source_path`, with no package name or version.
The directive sets `source_group` to `import` or `include`.

The detector skips block comments, raw examples and computed paths.
It does not resolve files, execute Typst or download packages.

## CloudFormation container images

In YAML and JSON templates, Deplens reads literal images under `Resources`
for ECS task definitions, App Runner services, Batch jobs, CodeBuild projects,
SageMaker models and Lightsail containers. The `source_group` preserves
the path, for example `Resources.Worker.Properties.ContainerDefinitions[0].Image`.
Intrinsic functions such as `!Ref` and `!Sub` remain unresolved.

## Azure Bicep resources

In `.bicep` files, Deplens reads literal Microsoft and Radius resource types and dated API versions, including preview versions and `existing` declarations. For example, `resource store 'Microsoft.Storage/storageAccounts@2023-05-01' = {` produces a direct generic reference named `Microsoft.Storage/storageAccounts` with `source_group` set to `resource.store`. For Microsoft Graph resources, Deplens also accepts `v1.0`. The declared API version goes in `version_constraint`, including the leading `v` for Graph. The `raw` field preserves the type and version joined by `@`. Deplens does not resolve relative child types, evaluate expressions or contact Azure.

In multiline Container Apps and Container Instances resource objects,
Deplens reads quoted literal images from containers and init containers.
The `source_group` uses `*` for array items. Computed image names and
interpolated strings remain unresolved.

## Terragrunt modules

In `terragrunt.hcl`, a top-level `terraform` block can declare a module via
`source`. Deplens reports a direct runtime reference with `source_group`
set to `terraform.source`. Relative paths beginning with `./` or `../` retain
their spelling in `attributes.source_path` and have no package name.

For `tfr:///acme/network/aws//modules/vpc?version=1.2.3`, the registry name
is `acme/network/aws`, the source path is `modules/vpc` and the version
constraint is `1.2.3`. Private registry names include the hostname.
Deplens preserves the full address in `raw`. It never loads the module or
executes Terragrunt functions. Dynamic and unsupported sources produce a
diagnostic without a package reference.

## Terraform and OpenTofu providers, modules and tools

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
Deplens reads modules present in the scan tree without downloading modules.

Deplens reads literal container images for AWS ECS, Batch, CodeBuild,
App Runner, Lightsail and SageMaker, Google Cloud Run, Azure Container
Instances and Spring Cloud container deployments. ECS container definitions
and Batch container properties can use literal JSON or direct `jsonencode`
objects. Deplens reads image fields without evaluating sibling expressions.
The `source_group` identifies the resource, field and applicable array indexes.

For a `docker_container` resource, a static `image` such as `ubuntu:22.04` adds a direct runtime Docker dependency. Its `source_group` is `docker_container.<label>.image`. Tags use `version` and digests use `attributes.digest`. Unresolved expressions, full image IDs and invalid image references produce a partial extraction warning.

The same image fields apply to `docker_image.<label>.name`, `data.docker_registry_image.<label>.name` and `docker_service.<label>.task_spec.container_spec.image`. For `docker_image` resources with a build configuration, the name identifies a local output and is skipped.

For a Terraform or OpenTofu `helm_release` resource, `name` identifies the chart and `source_group` is `helm_release.<label>.chart`. The generic runtime reference records the static HTTP(S) or OCI repository in `attributes.source_url`. A static version becomes `version_constraint` and appears in `raw` as `chart@constraint`. A dynamic version leaves the chart unversioned and extraction partial. Local chart paths and repositories with embedded credentials are skipped.

Terraform and OpenTofu also report literal images from `container` and `init_container` blocks in Kubernetes pods, deployments, stateful sets, daemon sets, replication controllers, jobs and cron jobs, including their `_v1` forms. The source group follows the pod specification, for example `kubernetes_deployment_v1.web.spec.template.spec.container[0].image`. Each container type has its own zero-based index. Dynamic image expressions remain unresolved.

A module call has `source_group` of `module`, the source string in `raw`
and its label in `attributes.declared_name`. A registry module uses the
package address as `name` and keeps the declared `version_constraint`.
A Git module records the repository name, `source_url` and optional
`source_ref` attributes. A subdirectory goes in `attributes.source_path`.
Local paths and archive URLs remain unnamed. Dynamic sources or constraints
produce diagnostics.

The `required_version` group records the CLI constraint in build scope.
Deplens uses the file extension to assume `hashicorp/terraform` for `.tf`
and `opentofu/opentofu` for `.tofu`. Either tool can read `.tf` files.

## Bundler Ruby runtime

In a Gemfile, `ruby ">= 3.2.0"` creates a direct build dependency named `ruby` with package type `generic`, source group `ruby` and version constraint `>= 3.2.0`. Deplens reads a single quoted constraint at top level before arbitrary Ruby code. It skips computed requirements and file lookups. A runtime declaration alone does not require a lockfile.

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
package arrays produce no source result. Invalid TOML produces a failed source
with a diagnostic.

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

## Google Cloud Build

In `cloudbuild.yaml` and `cloudbuild.yml`, each literal `steps[].name` image produces a direct build dependency with package type `docker`. The `source_group` preserves the step index, for example `steps[0].name`. Tags appear in `version` and digests in `attributes.digest`. Substitutions remain unresolved and produce diagnostics. The top-level `images` list describes outputs and is ignored.

## Dev Container configurations

In `devcontainer.json` and `.devcontainer.json`, Deplens reads the top-level `image` and registry references under `features`. JSON comments and trailing commas are supported. These direct development dependencies use package type `docker`. Tags appear in `version` and digests in `attributes.digest`. Disabled features are skipped. Local feature paths and dynamic image names are unsupported.

For the official Node.js, Python, Go and Ruby features under `ghcr.io/devcontainers/features/`, a numeric `version` string or `latest` adds a separate generic tool reference. Node.js also accepts `lts`. The selector appears in `version_constraint`. The OCI feature tag only versions the feature itself.

## Flutter Version Manager

The `fvm` detector reads the top-level `flutter` string in `.fvmrc` and `flutterSdkVersion` in legacy `.fvm/fvm_config.json` files. It reports `flutter/flutter` as a direct build dependency of package type `github`. The field name becomes `source_group`. A three-part numeric version or channel (`stable`, `beta`, `dev`, `master`) appears in `raw` and `version_constraint`. The scanner leaves channels unresolved and skips nested flavor overrides.

## Scalafmt

In `.scalafmt.conf`, a top-level `version = "3.8.6"` or `version = 3.8.6` declares a direct build dependency on `scalameta/scalafmt` (package type `github`). The numeric version appears in `raw` and `version_constraint`, with `version` as the source group. The detector skips nested settings, duplicate version keys and substitutions. It does not resolve includes.

## Ansible task images

In YAML task lists under `tasks/`, Deplens reads the `image` argument of `docker_container`, `docker_swarm_service` and `execution_environment`. It also accepts their `community.docker` and `awx.awx` qualified names. It follows nested `block`, `rescue` and `always` lists.

Each literal image becomes a direct runtime dependency. For example, `redis:7` yields `name` of `redis` and `version` of `7`. The task location appears in `source_group`, and an optional digest appears in `attributes.digest`. A variable such as `{{ image }}` identifies an unresolved source without supplying a package name.

## Ansible Git requirements

For roles with `scm: git` or a `git+` source, Deplens uses the repository in `src` as the dependency name. A collection with `type: git` uses its `name` URL. The original source stays in `raw`. The name and `attributes.source_url` omit the `git+` prefix. A literal `version` becomes `attributes.source_ref` with `source_ref_kind` set to `revision`. Deplens does not resolve the revision or open the referenced repository. URLs with user information, queries or fragments are skipped.

## Unity Editor

In `ProjectSettings/ProjectVersion.txt`, a literal `m_EditorVersion` such as `2022.3.11f1` produces one direct build dependency named `unity-editor`. The value appears in `raw` and `version_constraint`, with `m_EditorVersion` in `source_group`. When `m_EditorVersionWithRevision` repeats that version followed by a 12-digit lowercase hexadecimal revision in parentheses, `attributes.revision` stores the hash.

## Buildkite plugins

In YAML files under `.buildkite/`, Deplens reads plugin lists on pipeline steps, including steps inside groups. It also reads `initial_step_plugins` from the pipeline implementation of a Backstage `buildkite-pipeline` resource using `buildkite.elastic.dev/v1`. Each YAML document is checked separately.

For `docker#v5.12.0`, the GitHub repository is `buildkite-plugins/docker-buildkite-plugin`. For `team/check#v1`, it is `team/check-buildkite-plugin`. These direct build dependencies keep the shorthand in `attributes.alias`, the original declaration in `raw`, and the ref in `version_constraint` and `attributes.source_ref`. The plugin location appears in `source_group`. Full commit hashes have ref kind `revision`. Version labels have ref kind `tag`. Local paths and computed refs are unsupported.

## CircleCI images and orbs

Additional YAML files under `.circleci/`, including nested continuation
configs, must declare version 2 or 2.1, contain a supported orb or Docker
image, and define jobs, executors, commands or workflows.

In `.circleci/config.yml` and `.circleci/config.yaml` version 2 configs, Deplens reads Docker images from job and executor `docker` lists. Image tags appear in `version` and digests in `attributes.digest`. External orbs such as `circleci/node@5.1.0` produce generic build references named `circleci/node` with `version_constraint` set to `5.1.0`. The `source_group` identifies the orb alias or image field. Inline orbs are local definitions. Deplens does not evaluate pipeline parameters or fetch orbs.

## Travis CI Node.js selectors

In `.travis.yml` and `.travis.yaml`, each supported `node_js` scalar or list entry produces a direct build reference named `node` with package type `generic`. The `source_group` includes the location, such as `jobs.include[0].node_js[1]`. The selector text stays in `raw`. Numeric constraints omit a leading `v` and preserve trailing zeros. Aliases such as `stable`, `node` and `lts/*` stay unresolved.

## Tool version files

Deplens reads one numeric selector in `.nvmrc`, `.node-version`, `.ruby-version`, `.bun-version`, `.terraform-version` or `.bazelversion`. It ignores blank lines and whole-line comments. Multiple selectors, aliases and expressions are skipped. The direct build reference uses package type `generic` and the file name as `source_group`. The `raw` field preserves the selector. The `version_constraint` field removes a leading `ruby-` for Ruby or `v` for the other tools. A major or minor selector stays a constraint.

In `.python-version`, each numeric Python 2.x or 3.x selector produces a direct build reference named `python`. The `raw` and `version_constraint` fields preserve the selector, including a free-threaded suffix such as `3.13t`. Blank lines and whole-line comments are ignored. Unsupported entries alongside supported selectors produce partial extraction.

For Rust, Deplens reads `toolchain.channel` in `rust-toolchain.toml` or `rust-toolchain`. The extensionless file also accepts a single plain-text selector. Numeric Rust 1.x releases and stable, beta or nightly channels with optional calendar dates are recorded as direct build references named `rust`. Both `raw` and `version_constraint` preserve the selector. Local paths, components and targets do not produce separate references.

## Pixi manifest dependencies

In `pixi.toml` and under `tool.pixi` in `pyproject.toml`, Deplens reads Conda and PyPI dependencies from default, feature and target tables. Package run, host and build tables use Conda. Host and build dependencies have build scope. The table path appears in `source_group`. Version constraints retain their operators. Channel, build, index, git, URL and path values appear in `attributes` under their original keys. Deplens does not resolve environments or fetch packages.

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
| `version` | Selected version or revision, commonly obtained from a lockfile. | Free-form native value. An exact declaration belongs in `version_constraint`, not here. |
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
built-in rules currently emit these values:

```text
apk, cargo, cocoapods, composer, conan, conda, cpan, cran, deb, docker, gem, generic,
github, golang, hackage, hex, julia, luarocks, maven, npm, nuget, opam, pub,
pypi, swift, vcpkg
```

`generic` means that deplens has a useful normalized reference but no more
specific supported package type fits it. Absence of `package_type` means that
the analyzer could not assign one; it does not mean `generic`.

Custom rules may use other values. Deplens recognizes the following additional
Package URL types for advisory validation, and preserves unknown values with a
warning so future ecosystems are not rejected:

```text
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
Other `.props` and `.targets` files are recognized as shared MSBuild sources
when their project XML contains `PackageReference` or `PackageVersion` items
with an Include or Update name, or a supported build tool declaration.
Nonliteral package names produce diagnostics.

Versioned SDKs use `Project.Sdk` for `Sdk="Name/1.2.3"`, `Sdk` for a direct
child with Name and Version attributes, and `Import.Sdk` for an Import
with Project, Sdk and Version attributes. Imports can also appear in an
ImportGroup. A top-level ItemGroup can declare `DotNetCliToolReference`
with Include and Version attributes. These direct NuGet build references
require literal three-part versions with optional prerelease suffixes.
Conditions are preserved without evaluating them. Unversioned SDKs are skipped.

Deplens reads these files independently
and does not evaluate imports or execute targets.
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

```text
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

For `setup.py`, Deplens recognizes `setuptools.setup` and directly imported `skbuild.setup` calls, including aliases. It reads dependency declarations without executing Python. Readable `install_requires`, `extras_require`, `setup_requires` and `tests_require` strings retain
their original `raw` value. Supported registry requirements also carry `name`,
`version_constraint` when declared, and `attributes.extras` or
`attributes.marker` when present. For example, `requests[socks]>=2` has name
`requests`, constraint `>=2` and extras `socks`. Unsupported literals such
as direct URLs retain their raw representation.
The `setup_requires` and `tests_require` keywords supply direct build and test dependencies respectively. Each keyword becomes the `source_group`, so a shared requirement appears once per scope.
A literal group lookup such as `install_requires=groups["runtime"]` contributes only the selected list. Deplens also follows direct assignments to a fresh options dictionary passed to `setup(**options)`. It can retain literal list additions before a conditional development filter, so a partial result may include requirements used only by release builds.

An invoked, parameterless setup function can use lists declared at module scope. Deplens follows literal list additions and list names shared by several extras. After a removal it keeps only supported additions that follow the removal. A simple helper can return a dictionary of local lists or select among literal lists by comparing a platform value with distinct string labels. These partial results include possible dependencies across branches. The scanner never evaluates the platform selector.

For a dictionary of literal lists, Deplens can follow an extras comprehension such as `{k: v for k, v in groups.items() if k not in ["main"]}`. It accepts extensions between included groups. It skips groups excluded from extras unless a separate dependency argument selects them.

For a local helper loaded with `importlib.util`, Deplens recognizes a version table lookup with a literal fallback and list flattening. It reports only input requirements whose exact strings are absent from the table and pass through unchanged. This partial extraction requires a readable Python helper within the scan root, up to 256 KiB. Deplens never runs the helper or infers versions from replacement entries.

When a setup helper splits a literal table entry with `.split("|")` after checking the selected key, Deplens can follow that list through tuple unpacking and `+=` into `install_requires`. It reports possible requirements across platform branches, including their declared markers. It does not choose a platform or run the helper.

Literal tuple entries and supported `list(...)` conversions use the same fields.
For example, given `pins = {"http": "httpx>=0.27"}` and `core = {pins["http"]}`,
`install_requires=list(core)` retains `httpx>=0.27` in `raw`. Nested set
expressions and unpacked extra groups are reported as partial even when
their literal requirements can be read.

For a formatted version such as `f"client[cli]>={minimum}"`,
`"client=={}".format(version)` or `"client>=%s" % version`, Deplens keeps
the expression in `raw` and extracts the fixed name and extras. It leaves
the version constraint and VERS empty. A local helper called once without
arguments can also supply a final literal list or tuple. This can be a
fallback after a conditional return. These declarations remain partial.
Deplens does not select a runtime branch or execute the helper.

Some setup scripts index a literal `_deps` list by package name using a
`re.findall` comprehension. For recognized mappings and a simple `deps_list`
lookup helper, Deplens follows literal keys in install lists and extra groups.
Unused entries receive no dependency reference. Readable extras can also
survive a separate group built from the existing values. These results
remain partial. Deplens does not run the script or its regular expressions.

### Relationship

- `direct`: declared or referenced directly by the project or source.
- `transitive`: introduced through another dependency.
- `inconclusive`: the source contains the reference, but does not provide enough
  information to classify it as direct or transitive.

An absent `relationship` means the analyzer did not classify it. It is distinct
from `inconclusive`, which is an explicit classification based on limited source
information.

Spring Gradle imports in `dependencyManagement { imports { ... } }` use
`source_group` of `dependencyManagement.imports.mavenBom`. Each imported BOM is a direct
Maven build dependency. A literal version becomes an exact Maven constraint. An
interpolated version preserves the static module name and marks extraction partial.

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

`attributes` is the extension point for information that is useful but is not
shared by all ecosystems. There is intentionally no closed list of keys.
Consumers must tolerate unknown keys.

Common cross-ecosystem conventions include:

| Attribute | Meaning |
| --- | --- |
| `source_url` | Registry, repository, or download URL. |
| `source_path` | Path within a repository, archive, or local source. |
| `source_ref` | Branch, tag, revision, or other source reference. |
| `source_ref_kind` | Kind of `source_ref`, such as `branch`, `tag`, `commit`, `revision`, or `ref`. |
| `source_requested_ref` | Requested branch, tag, or other ref when the lockfile also records a resolved revision. |
| `version_comment` | Unverified version label from the trailing YAML comment on a SHA-pinned GitHub Actions `uses` value. Accepts a bare label or one prefixed by `tag=`, `renovate: tag=`, `@`, `pin @` or `ratchet:owner/repository@`. A ratchet annotation must repeat the exact action path, including any subpath. Also recognizes `pin v1.2.3` and leading numeric tags like `v1.2.3 (sha-pinned)`, `v2, pinned 2026-08-09` or `v4 # note`. A numeric version can also precede a date, release status such as `latest` or `Deprecated/EOL`, a fork credit, a TODO, a zizmor ignore directive, a retry explanation starting with `Retry to` or an SDK annotation like `@ SDK 0.3.212`. The label keeps its original spelling. The SHA stays in `source_ref` and `version_constraint`. |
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

### Python development requirements

In `pyproject.toml`, Deplens reads `tool.uv.dev-dependencies`, named lists in
`tool.pdm.dev-dependencies`, and `dependencies` and `extra-dependencies` in
each `tool.hatch.envs` environment. Each requirement keeps its table and field
path in `source_group` and uses direct relationship and development scope.
Hatch paths such as `{root:uri}/../example` stay literal. A nonempty uv
development list counts toward the missing lockfile check for managed uv projects.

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

### pnpm lockfile attributes

Root importer declarations and older top-level declarations retain their
source-facing resolution in `raw`. Their normalized `version` excludes peer
context. The `peer_context` attribute retains the exact suffix, including its
leading `(` or `_`, such as `(typescript@5.2.2)` or `_react@18.2.0`. Nested
parenthesized contexts remain intact.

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
`origin_kind: "workspace"` with the same attributes.

Entries from the `packages` store are deduplicated by normalized name and
version against importer references and other store entries. Separate importer
declarations retain their own `raw`, `source_group`, and attributes even when
their normalized names and versions match. Only the `.` importer is read for
declarations; the store can include packages used by other importers.

### Clojure reader forms

In Babashka `bb.edn`, top-level `:deps` use runtime scope. A task named `check` can declare `:extra-deps` with Maven, Git or local coordinates. These have build scope and source group `tasks.check.extra-deps`. Deplens skips task bodies and never evaluates Clojure code.

In `deps.edn`, a dependency such as `example/core ^:antq/exclude {:mvn/version "1.2.3"}` retains its name and version. Metadata maps and shorthand annotations do not contribute dependency fields. A computed Maven version such as `~computed` produces an unsupported coordinate diagnostic.

In `project.clj`, regex literals such as `#"\.jar$"` do not supply a dependency name or version. Deplens skips forms discarded with `#_` and continues reading the surrounding dependency vectors without evaluating Clojure code. For a computed version such as `~tool-version`, the static name is retained with an empty constraint and extraction is partial.

### Maven tasks in Ant builds

In `build.xml`, Deplens reads Maven Ant tasks in the
`antlib:org.apache.maven.artifact.ant` namespace at the project level or
directly inside a target. A `dependency` under `pom` or `dependencies`
produces a direct Maven reference. A `dependency` inside a POM’s
`dependencyManagement` uses that source group and an inconclusive
relationship. The Maven scope, type and classifier follow the POM rules.

Group and artifact IDs must be literal. For a version such as
`${codec.version}`, Deplens uses a unique literal top-level Ant property
in the same file. It preserves the expression in `raw`. A declared default
of `2.4.0` yields the constraint `[2.4.0]`. Unresolved versions keep
their expression and a diagnostic. These are declared defaults. Deplens
does not run targets, load external properties or evaluate runtime overrides.
Other Ant build files retain filename-based identification in directory scans.
The selector-only API skips `java-ant-build` because it now has an analyzer.

### Maven profiles

The default Maven rule reads `pom.xml`, `*.pom` and named POMs such as
`release.bundle.pom.xml`. All three use the following source groups. Profile declarations add
a `profiles.<id>.` prefix, for example `profiles.docs.reporting.plugins`.

| Source group | Relationship | Scope |
| --- | --- | --- |
| `dependencies` | `direct` | From the dependency declaration |
| `parent` | `direct` | `build` |
| `inherited.dependencies` | `direct` | From the parent dependency declaration |
| `dependencyManagement` | `inconclusive` | From the dependency declaration |
| `build.plugins` | `direct` | `build` |
| `build.pluginManagement` | `inconclusive` | `build` |
| `build.plugins.dependencies` | `direct` | `build` |
| `build.pluginManagement.dependencies` | `inconclusive` | `build` |
| `build.plugins.annotationProcessorPaths` | `direct` | `build` |
| `build.pluginManagement.annotationProcessorPaths` | `inconclusive` | `build` |
| `build.plugins.artifactItems` | `direct` | `build` |
| `build.pluginManagement.artifactItems` | `inconclusive` | `build` |
| `build.plugins.signature` and `build.plugins.reportPlugins` | `direct` | `build` |
| `build.pluginManagement.signature` and `build.pluginManagement.reportPlugins` | `inconclusive` | `build` |
| `reporting.plugins` | `direct` | `build` |
| `build.extensions` (project only) | `direct` | `build` |

Deplens reads Animal Sniffer signatures and Maven Site report plugins from
plugin and execution configurations. The `maven_plugin` attribute identifies
the enclosing plugin. The separate `java-maven-extensions` detector reads
direct `extension` elements in `.mvn/extensions.xml`. These references use
the `extensions` source group, a direct relationship and build scope.

When a direct dependency omits its version, Deplens looks for a matching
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

The Spring Boot Maven plugin reports `image.builder`, `image.runImage` and
`image.buildpacks` under the build plugin group, including execution settings.
These build references retain `attributes.maven_plugin` and the original `raw`
value. Docker images use `docker` with the tag in `version` and the digest in
`attributes.digest`. Buildpack IDs such as `example/java@1.2.3` use
`buildpacks-registry`. Unresolved properties and unsupported paths make
extraction partial. The output image and `urn:cnb:builder:` selections are skipped.

For the Maven Dependency Plugin, Deplens reads `artifactItems/artifactItem`
from plugin and execution configurations. Each item retains the plugin name,
type and classifier under the same rules as a plugin dependency. An explicit
version can use project or profile properties. A missing version stays
unspecified. Output paths and file names do not identify packages.

For the Maven Compiler Plugin, Deplens also reads `annotationProcessorPaths`
from plugin and execution configurations. It recognizes `path`, `processorPath`
and `annotationProcessorPath` entries. Each processor carries the owning plugin
in `attributes.maven_plugin`. Explicit versions use the current profile and
project properties. Omitted versions remain unspecified.

For plugins, an omitted `groupId` defaults to `org.apache.maven.plugins`.
A plugin without a declared version has no version constraint. Deplens reports
managed plugin declarations separately, even when the same plugin appears in
`build.plugins`.

Profile references use these attributes:

| Attribute | Meaning |
| --- | --- |
| `profile` | Profile ID, with surrounding whitespace removed. |
| `conditional` | Always `"true"`. Profile activity is not evaluated. |
| `maven_activation` | Raw inner XML of the profile's `activation` element, with surrounding whitespace removed. Omitted when no activation element exists. |

Activation XML preserves declared conditions such as `activeByDefault`, JDK,
OS, property, and file requirements. Deplens extracts every profile, including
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

A declared parent is a build reference even when its POM is unavailable.
The reference identifies the requested coordinates. It does not imply
a download or a successful local lookup. When lookup fails, directory
scans warn and retain the parent reference, local declarations and any
dependencies from validated ancestors. Extraction is then partial.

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

### Docker action images

When `runs.using` is `docker`, a literal registry reference such as
`runs.image: docker://node:22` produces a Docker runtime dependency with
`source_group` set to `runs.image`. The raw value retains the scheme.
Tags populate `version` and digests populate `attributes.digest`.
Local Dockerfile paths produce no registry reference.

### GitHub Actions workflow lockfiles

Deplens reads `.github/workflows/actions.lock` versions v0.0.1 through v0.0.3
with [GitHub's Go parser](https://github.com/github/actions-lockfile).
Each dependency's `raw` is the canonical pin, such as `actions/checkout@v7.0.1`.
The parser lowercases the owner and repository and removes legacy digest suffixes.
The `version` is the bare commit hash. The recorded ref appears in
`attributes.source_ref` and can differ from the ref in the pin.

For v0.0.1 and v0.0.2, the repository host is `github.com`. For v0.0.3,
deplens sets `attributes.source_url` only when the entry specifies a hostname.
If GitHub's parser rejects the file, deplens reports the error and emits no pins.

Several workflows can share a pin. Deplens reports it once and leaves its
relationship to individual workflows unclassified.

### Gradle dependency arguments

In a Gradle dependencies block, a call such as
`implementation("org.example:core:1.0", "org.example:ui:2.0")` produces
two references. Groovy also supports comma-separated arguments without
parentheses. A local `def` or `val` can hold a quoted coordinate or a
literal `platform(...)` declaration used by a configuration in the same
scope or a nested block. Reassigned or shadowed bindings are skipped.

For `add("testImplementation", "org.example:tests:1.0")`, the first argument
selects the configuration and the second supplies the dependency. A variable
configuration uses the source group `add` with no inferred scope. Explicit
`dependencies.add` and `project.dependencies.add` calls can appear outside
a dependencies block.

### Gradle version variables

In a Gradle script, a literal such as `def codecVersion = '2.4.0'` followed
by `implementation "org.example:codec:$codecVersion"` produces the constraint
`[2.4.0]`. The original coordinate stays in `raw`. Deplens checks simple
Groovy `def`, `ext.key` and `ext { ... }` assignments and Kotlin `val`
declarations in the same file. A literal Groovy `ext.key` assignment in
`buildscript` also supplies the version to a later project `dependencies`
block. A `def` declared in `buildscript` stays local to that block. Computed
or ambiguous assignments leave the version unresolved.

Inside `dependencies`, a Groovy `ext.key` assignment can supply a version to
a later declaration in that block. A nested `constraints` block also reads
local `def` or `val` versions from its enclosing `dependencies` block.

Directory scans also resolve literal Groovy extra properties from the root
`build.gradle` or a directly applied sibling script. For example, when
`settings.gradle` includes `:app`, a root `ext.codecVersion = '2.4.0'` can
supply the same constraint in `app/build.gradle`. The child can use a form such as
`implementation "org.example:codec:$codecVersion"`,
`implementation "org.example:codec:${rootProject.ext.codecVersion}"` or
`implementation "org.example:codec:" + rootProject.codecVersion`.
A single unconditional mapping such as
`project(':app').projectDir = file('apps/mobile')` or
`project(':app').projectDir = new File(rootDir, 'apps/mobile')`
moves the lookup to `apps/mobile/build.gradle`.
The child keeps the version expression in `raw`. The root reports one
constraint per property and package, with the original assignment in
`raw` and the property key in `source_group`. A top-level `allprojects`
block can also supply literal values through `ext`. This applies to project
dependencies only. A nested build, a conflicting property or an ambiguous
module mapping can prevent resolution.

### Applied Gradle scripts

When a root Groovy build uses `apply from: "$rootDir/versions.gradle"`
or `apply from: 'versions.gradle'`, a literal extra property can supply
a version to an explicitly included subproject. For example, an `ext`
block with `clientVersion = "1.3.0"` and a consumer declaring
`api "org.example:client:${clientVersion}"` produce a constraint
`[1.3.0]` in both files. The applied script reports the assignment in
`raw`, the property name in `source_group` and an inconclusive relationship.
The consumer retains the original coordinate. Unused properties produce
no references. Deplens reads these files without running Gradle.

A Groovy `build.gradle` can set `ext.clientVersion = '1.3.0'` before
`apply from: '../common.gradle'`. If that script declares
`api "org.example:client:$clientVersion"` inside `dependencies`, the caller
reports `org.example:client` with constraint `[1.3.0]`, the assignment in
`raw`, `clientVersion` in `source_group` and an inconclusive relationship.
Each caller keeps its own version. The script retains its original coordinate.
This requires a single direct import of a selected regular script. Simple
conditions comparing literal versions with `==` or `startsWith` and
single-quoted strings can select dependencies. Unknown conditions and
indirect imports do not supply versions.

A literal relative import such as `apply from: 'scripts/tools.gradle'` can
also link a flat map like `ext.versions = [` with a `codec: '1.3.0'` entry
to `implementation "org.example:codec:${versions.codec}"`. The script
reports `org.example:codec` with source group `versions.codec` and constraint
`[1.3.0]`. A plugin ID with a version from the map uses its Maven plugin
marker coordinate. Exported dependency maps and lists in applied Groovy
scripts can refer to literal versions from the same file.

For Kotlin, a root `apply(from = "versions.gradle.kts")` can link
`val codecVersion by extra("1.3.0")` to an included module that declares
`val codecVersion: String by rootProject.extra` and uses the variable in
a dependency coordinate. The scan reads regular script files in the tree.
It skips ambiguous literal bindings and does not evaluate Gradle expressions.

### Gradle project properties

A directory scan can link `codecVersion = 2.4.0` in the build root’s
`gradle.properties` to `implementation "org.example:codec:$codecVersion"`
in a Groovy build script. The same lookup applies to
`implementation "org.example:codec:${project.codecVersion}"` and entries
such as `codec: "org.example:codec:$codecVersion"` in an `ext.deps` map.
Kotlin scripts can use `val codecVersion: String by project` or
`val codecVersion by properties`. A local `properties` map prevents the latter lookup. The property file reports
`org.example:codec` with constraint `[2.4.0]`, source group `codecVersion`
and the original assignment in `raw`. Repeated uses of the same key and
package produce one constraint. The build script keeps its own declaration.
In `pluginManagement.plugins`, a version read through Kotlin `by settings`
or Groovy `providers.gradleProperty("key").get()` identifies the default
plugin marker `id:id.gradle.plugin`. Top-level Groovy `plugins` blocks in
build and settings scripts can also use `id "org.example.demo" version "${toolVersion}"`.
Deplens skips that marker lookup when settings override plugin resolution.
Kotlin `platform` and `enforcedPlatform` calls can read the group, artifact
and version through three top-level `by project` delegates.
Kotlin dependencies can read dotted
keys directly with `${properties["codec.version"]}`, including in Kotlin
Multiplatform source set dependencies. Groovy `dependencyManagement`
entries and `resolutionStrategy` force calls can use a property in a
quoted Maven coordinate. These are constraints. Groovy platform calls
can use separate group, artifact and version properties. If only the first
two resolve, the reference has no version constraint and a diagnostic
identifies the unresolved version key.


Deplens requires a settings file beside the properties file. Nested builds
and `buildSrc` stop the lookup. For a direct version interpolation in a
subproject explicitly included by the settings file, unrelated keys in
intervening `gradle.properties` files do not block inheritance. A matching
key, ambiguous property escapes or an indirect assignment in the consumer
prevent that lookup. Other property expressions still stop at the first
properties file. Unused keys,
duplicate assignments and computed versions are skipped. The relationship
is `inconclusive` because Gradle can override project properties at runtime.

### Gradle buildSrc Kotlin constants

During a directory scan, a dependency call such as `implementation(Deps.json)`
can identify a Kotlin `const val json = "example:json:$version"` inside
`object Deps`. Deplens checks explicit imports and separates builds at Gradle
settings files. It reports the coordinate in the Kotlin file with source group
`buildSrc`, relationship `inconclusive`, and the qualified name in
`attributes.gradle_constant`. The catalog does not establish a single scope.

Version constants resolve in enclosing objects and through qualified Kotlin
constant aliases in the same build. For a call such as
`implementation("example:json:${Versions.json}")`, the file defining the
literal version reports the module with that literal in `raw` and
`Versions.json` in `attributes.gradle_constant`. When a coordinate constant
uses a version from another file, both files report the module. The
coordinate retains its original expression. An unresolved version leaves the constraint empty and the original
expression in `raw`. Unused entries, wildcard imports and computed calls
are outside this extraction. Deplens never runs Gradle or Kotlin.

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

## Python runtime requirements

In `pyproject.toml`, `project.requires-python` supplies a direct runtime
reference named `python` with package type `generic`. The declared specifier
such as `>=3.10,<3.14` is stored in `raw` and `version_constraint`. The
interpreter version installed on the system is never queried.

The Poetry main table can also declare the interpreter. For example,
`python = "^3.10,<3.13"` produces a generic runtime reference with
`source_group` set to `tool.poetry.dependencies.python`. Both `raw` and
`version_constraint` preserve the range. If both fields declare Python,
each gets its own reference. A package’s inline `python` condition applies
only to that package.

## Home Assistant integrations

The `home-assistant` detector reads `manifest.json` when the integration
has a name, its domain matches the containing directory and it declares a
`requirements` array. The array supplies direct runtime PyPI references
with `source_group` of `requirements`. A pin such as `demo.client==1.2.3`
keeps `==1.2.3` in `version_constraint`. The separate `dependencies` and
`after_dependencies` lists name integrations and are excluded from PyPI.

## Ansible Galaxy and Puppet Forge

Ansible `requirements.yml` and `requirements.yaml` report Galaxy names under
`roles` and `collections`. A top-level list supplies roles. A role's `src`
takes precedence over its local name. Collection manifests named `galaxy.yml`
or `galaxy.yaml` with a namespace and name use the `dependencies` group.

In a Puppetfile, a literal single-line declaration such as
`mod 'puppetlabs/accounts', '1.1.0'` has group `mod`, name
`puppetlabs/accounts` and version constraint `1.1.0`.

Both analyzers report registry declarations as direct runtime references.
They preserve constraints without resolving versions. Unsupported Git
overrides and dynamic module declarations produce diagnostics.

## Partial Dockerfile declarations

Before the first `FROM`, a global `ARG` default may use earlier defaults.
For example, `ARG TAG=3.1`, `ARG BASE="example/tool:${TAG}"` and
`FROM $BASE` yield `example/tool` at version `3.1`. Reassigning `TAG` later
does not change `BASE`. Stage-local arguments do not change later `FROM`
instructions. Double quotes around an image or its tag are removed.
An empty repository after a registry prefix produces a diagnostic.
Single quotes allow literal values only. Unresolved variables,
escapes, unsupported substitutions and expansions exceeding 4,096 bytes
leave the image expression unresolved.

For `FROM registry.example.org/team/app:${RELEASE}-slim` with an unknown
`RELEASE`, Deplens reports `registry.example.org/team/app` and keeps the original
expression in `raw`. It leaves the version empty and reports incomplete
extraction. A variable in the repository name or registry port prevents
this inference. A literal repository in a leading `COPY --from=` flag with a
Jinja tag such as `tool:{{ release.tag }}` also retains its name and raw
expression without a version.

If a Mustache environment placeholder or a Jinja conditional inside a
continued `ENV` breaks parsing, Deplens retries without those template lines.
It can read literal package names before a Mustache list section in a
`RUN` command. Bare image names in recovered Jinja fragments may refer to
stages in another file, so Deplens skips them. It never renders templates
or executes shell commands.

## Dockerfile syntax images

Names such as `ci.Containerfile`, `DockerfileDev` and `Containerfile2` require a parsed `FROM` instruction. Only comments, blank lines and `ARG` instructions may precede the first stage. This keeps embedded examples in source files out of the scan.

A Dockerfile with build instructions and a leading `# syntax=docker/dockerfile:1`
directive reports `docker/dockerfile` as a direct build dependency in the
`syntax` group. The tag is stored in `version` and an optional digest in
`attributes.digest`. This image is separate from the final runtime image.
If a later instruction fails to parse, Deplens reports only the literal frontend,
marks extraction as partial and includes the parse error in the diagnostics.

## Legacy Helm chart dependencies

Deplens recognizes `requirements.yaml` as Helm when a single YAML document
contains only a top-level `dependencies` list and at least one entry has a
name, version and HTTP(S), OCI, `file://`, `alias:` or `@` repository.
Other files remain eligible for Ansible detection. As in `Chart.yaml`,
each named and versioned chart records a runtime reference with
`source_group` set to `dependencies` and the declared `version_constraint`.
Local repositories use `attributes.source_path`. Other repository values
use `attributes.source_url`, preserving aliases without resolving them.

## Helm values

In `values.yaml` and `values.yml`, `helm-values` reads literal container
images under `image` and keys ending in `Image`. It also reads repository
maps under `images`. The detector combines a repository with its optional
registry, tag and digest. The YAML field path becomes `source_group`, the
tag becomes `version` and the digest goes in `attributes.digest`. Deplens
does not render templates or merge chart defaults.

## GitOps sources

Flux Bucket sources use `spec.bucketName` as the name and store the endpoint in `attributes.endpoint`. A Flux GitRepository URL or Rancher HelmChart URL containing a variable placeholder identifies a source without resolving a package or version.

`gitops-sources` reads Flux GitRepository and HelmRepository URLs, Flux
HelmChart and HelmRelease chart declarations, and Rancher HelmChart
repositories or chart URLs. It reports direct runtime dependencies with
generic package type. Chart versions are constraints. Git selectors are
attributes such as `git_branch`, `git_tag` and `git_commit`. They do not
establish a resolved package version.

Flux Kustomization, ImageUpdateAutomation, ImagePolicy and HelmRelease
chart references use workspace origin. The resource name, kind and optional
namespace identify the target without requiring a cluster. The detector
does not fetch or resolve resources. Earlier matching detectors, including
`kubernetes-images`, take precedence on mixed files.

## Skaffold images

The `skaffold-images` detector reads Skaffold v2, v3 and v4 Config YAML,
including beta versions. It matches `build.artifacts[].requires[].image`
with build scope and `test[].image` with test scope. Helm releases under
`deploy.helm.releases` can reference built images through `setValues.image`
and `artifactOverrides.image` with runtime scope. Unmatched Helm values
are ignored. Artifact and test requirements without a match produce a
diagnostic. An output name alone does not declare a dependency.

An exact match to a base or current profile artifact has workspace origin.
The detector also checks directly required local YAML files or a directory's
`skaffold.yaml` within the scan root. It skips requirements with config
selectors and does not apply patches, activate imported profiles, follow
transitive requirements or fetch remote modules. In v4, custom action
containers use build scope and verification containers use test scope.
Those containers have registry origin if no workspace artifact matches.

## Kubernetes workload images

Pod spec images using `ko://` are direct Go build dependencies. The import path becomes `name`, the URI remains in `raw`, and the version is empty.

The `kubernetes-images` detector reads Pod, Deployment, ReplicaSet, DaemonSet,
StatefulSet, ReplicationController, Job and CronJob manifests in YAML or JSON, including
multi-document YAML files and v1 Lists. Each literal image in a container, init
container or ephemeral container is a direct runtime Docker dependency.
The tag goes in `version` and the digest goes in `attributes.digest`.
The `source_group` gives the field path within the document, for example
`spec.template.spec.containers[0].image`. Unresolved image values produce
an incomplete extraction diagnostic. A literal repository with a simple tag
variable such as `app:${TAG}` or `app:v{{ version }}` retains its name and raw
expression. Extraction is partial and the version stays empty.
The same applies to angle-bracket placeholders such as `app:<tag>`, truncated
SHA-256 digests and explicit replacement markers such as `app@sha256:REPLACE`.
An invalid digest leaves both the digest and version empty, even when the
original image includes a tag.

Embedded manifests retain their parent field in `source_group`. kOps file tasks
use `contents` or `Contents`. Argo resource templates use
`spec.templates[i].resource.manifest` for create, apply and replace actions.
Katib ConfigMaps use `data.katib-config.yaml.runtime`. KRM function annotations
use `metadata.annotations.config.kubernetes.io/function.container.image`
with build scope. Only single YAML documents are decoded, one level deep.
Open Cluster Management policies include workload objects marked `musthave`
or `mustonlyhave`.

Crossplane Provider OCI imports use `spec.package` as their `source_group`.
Flux ImageRepository and supported operator images use `spec.image`.
CloudNativePG catalogs use `spec.images[i].image`. A repository without a
tag or digest has no inferred version. Status fields are ignored.

Higress WasmPlugin and Flux OCIRepository use `spec.url`. Deplens strips
`oci://` before parsing the image reference. Separate Flux selectors are
not included. CloudNativePG uses `spec.imageName` for clusters and
`spec.images` or `spec.componentImages` for catalogs. OpenTelemetryCollector
and OLM CatalogSource use `spec.image`. Milvus uses `spec.components.image`
and ax.io tasks also read `spec.profile.image`.

Jib BuildFile uses `from.image` in build scope. k3d Simple uses the root `image` in runtime scope. KubeVirt uses `domain.firmware.kernelBoot.container.image` and `volumes[i].containerDisk.image` under the instance spec, including replicas and pools. JobSet and EnvoyProxy use pod templates. Legacy OpenShift v1 templates with parameters use indexed `objects`.

Carvel packages use `fetch[i].imgpkgBundle.image`. Other runtime image fields include Couchbase server, backup and exporter, RedisFailover server and sentinel, Prometheus containers, Knative revision containers, SQL Server, CloudNativePG poolers, OpenSandbox registries, Opstrace UI, Argo Dataflow steps, gRPC load test clients and `spec.image` in Spark, Flink, Crossplane ConfigurationRevision and Fairway manifests.

KubeVela WorkflowStepDefinition images in `op.#Task` steps and `kube.#Apply` Pods and Jobs use build scope. When a step uses a parameter with a literal string default, `attributes.default_parameter` names the parameter that can override that image. Embedded scripts are skipped. Literal Nocalhost language presets in trait annotations use development scope.

The scanner also reads literal container images in KubeVela ComponentDefinition `output` and named TraitDefinition `outputs` for Pods, Deployments, CloneSets and Argo Rollouts. This includes init and ephemeral containers. A literal repository joined to a tag parameter keeps the repository name and the expression without a version. CUE types and parameter names alone do not identify packages.

For a custom KubeVela Application component, `properties.image` is a runtime image when a unique local ComponentDefinition maps `parameter.image` directly to the first container of a Deployment, CloneSet or Argo Rollout. Explicit output headers must match the declared workload. CloneSets and Rollouts require both headers. The scanner checks YAML files in the application directory and its immediate `definitions` directory. For applications directly inside `apps/`, it also checks the sibling `definitions/` directory within the scan root. It recognizes a limited set of literal output shapes and does not evaluate CUE.

Operator images use the declared API version and kind. Elasticsearch and Infinispan use `spec.image`. Other fields include KServe `predictor.sklearn`, MilvusCluster components, Traefik deployments, Tailscale proxy containers, ax.io workspace profiles, GovernedAgent sidecars, RunnerDeployment templates, RedisFailover exporters and RunwayService sidecars. Dynamo also reads init containers under `extraPodSpec`.

Pod templates retain list indexes and replica names for MLService roles, Volcano tasks, Framework task roles, Argo AnalysisRun jobs and TFJob replicas. KServe LLMInferenceService, Cloud Run Job and WorkerPool, SandboxPool, Crossplane DeploymentRuntimeConfig, LeaderWorkerSet and AgentgatewayParameters also use their embedded pod specs.

PodList items, legacy DeploymentConfig templates, ClickHouse replica
templates and KServe predictor, transformer and explainer pod specs retain
their indexed paths. Kanister Blueprints read `args.image` for KubeTask phases.
Zeabur templates use `spec.services[i].spec.source.image`. KubeVela revisions
read the application under `spec.application`. Chaos Mesh workflows read
task containers. Argo also reads inline steps and DAG tasks, template
defaults and executor plugin sidecars. These references use runtime scope.

If YAML parsing fails before any images are found, the detector retries in
`templates/` directories and in files starting with `apiVersion` or `kind`.
It skips standalone Helm block comments and accepts YAML comments after
standalone actions. A CronJob can select between `batch/v1` and `batch/v1beta1`
in a single if/else header when both branches share the same pod spec.
For `apps/v1`, it also recognizes a `.Values.kind` default or a complete
if/else choice between Deployment, StatefulSet, DaemonSet and ReplicaSet.
When both image alternatives start with template actions, the file can
count as a source without a package name or version.
It masks single-line template actions or uppercase bracket placeholders
such as `[PROJECT]`. Repeated unrelated keys in template branches are
tolerated. Ambiguous image fields or workload paths stop recovery. It reads
literal images from Pods, Deployments, StatefulSets, DaemonSets, ReplicaSets,
Jobs, CronJobs, OceanBase OBCluster and RunwayKubernetesService. OceanBase
uses `spec.observer.image` and `spec.monitor.image`. Runway uses `spec.image`.
A standalone image field such as `image: example/app:{{ .Values.image.tag }}`
retains the literal repository and raw text with no version. During template
recovery this requires a qualified field path. Valid YAML can also use a
single field such as `{{ .AppVersion }}`. Dynamic repository names and
expressions with filters remain unresolved. Extraction is partial when
some names are known and unsupported when none can be read. Recovered
workloads annotated with `helm.sh/hook` set to `test`, `test-success` or
`test-failure` have test scope. The detector never executes templates.

The literal `auto` in an `istio-proxy` container is an unresolved injection placeholder.
The scanner keeps the source and omits that package reference.

For KubeVirt `kubevirt.io/v1`, the detector reads `containerDisk.image` in
`spec.volumes[]` on VirtualMachineInstance and `spec.template.spec.volumes[]`
on VirtualMachine. Other volume types are ignored.

For OpenSandbox `opensandbox.io/v1` UmbrellaRelease manifests, each
`images.<component>` entry supplies an image name, tag and digest. The
detector combines these into `name:tag@digest` for `raw` and reports the
path `images.<component>.image`. Incomplete pins produce a diagnostic.

Operator Framework Scorecard `Configuration` files declare test images in
`stages[].tests[].image`. These additional fields declare runtime images.

| Resource | Image fields |
| --- | --- |
| Agones GameServer and Fleet | Pod containers in the game server template, including the nested template in a Fleet |
| MinIO Tenant | `spec.image` |
| RayCluster, RayJob and RayService | Head and worker pod templates under `spec`, `spec.rayClusterSpec` and `spec.rayClusterConfig`, respectively |
| Numaflow MonoVertex and Pipeline, including Numaplane rollouts | Container images under `source.udsource`, `source.transformer`, `sink.udsink` and `udf` in the vertex specification |
| kOps Cluster | `spec.etcdClusters[].image`, `spec.etcdClusters[].manager.image`, `spec.hooks[].execContainer.image`, `spec.networking.kindnet.image` |
| KServe ServingRuntime and ClusterServingRuntime | `spec.containers[].image` |
| Knative Service | Pod containers under `spec.template.spec` |
| Knative cache Image and SparkApplication | `spec.image` |
| Airflow SparkKubernetesOperator template with top-level `spark` and `kubernetes` mappings | `spark.spec.image` for SparkApplication `sparkoperator.k8s.io/v1beta1` or `v1beta2` |
| Rook CephCluster | `spec.cephVersion.image` |
| NemoClaw ServingRecipe | `spec.runtime.image` |

For Talos `v1alpha1` machine configurations, the detector reads installer and
kubelet images under `machine` and API server, controller manager, proxy,
scheduler, etcd and CoreDNS images under `cluster`. It requires both sections
and a machine type of `controlplane` or `worker`. It also reads explicit
images in the corresponding `v1alpha1` component documents, unattended
installers and static Pods. Image verification patterns are ignored.

The detector also reads recognized workloads inside a standalone `resources`
list when it is the only top-level field. In rendered KubeVela files with
`calls`, `output`, `outputs` and optional `traits` maps, it reads the primary
workload under `output`. Field paths retain the `resources[i].` or `output.`
prefix. No template evaluation takes place.

For kind clusters (`kind.x-k8s.io/v1alpha4`), only explicit `nodes[].image`
values count. For ClusterServiceVersion (`operators.coreos.com/v1alpha1`),
the detector reads `spec.relatedImages[].image`. When `spec.install.strategy`
is `deployment`, it also reads container images in each pod template under
`spec.install.spec.deployments[]`. These images have runtime scope.
The same rules apply to entries in a ConfigMap’s `data.clusterServiceVersions`
YAML sequence, including ConfigMaps inside OpenShift templates.

The detector also reads PodTemplate (`v1`) at `template.spec` and OpenShift
DeploymentConfig (`apps.openshift.io/v1`) at `spec.template.spec`. In an
OpenShift Template (`template.openshift.io/v1`), it reads supported workload
objects directly under `objects` and prefixes each field path with its object
index. When a declared parameter leaves the workload kind unset, the detector
reads pod templates in `apps/v1` and `batch/v1` objects. It does not substitute
template parameters.

For Argo Workflows (`argoproj.io/v1alpha1`), the detector reads
`spec.templates` in Workflow, WorkflowTemplate and ClusterWorkflowTemplate,
and `spec.workflowSpec.templates` in CronWorkflow. It extracts images from
`container`, `script`, `initContainers`, `sidecars` and
`containerSet.containers`. For Workflow containers and scripts, an exact
`{{workflow.labels.name}}` reference uses the local label value as the raw image.
Other expressions remain unresolved.
The scanner never runs scripts or fetches referenced templates.

Argo ConfigMaps use `data.sidecar.container` when labeled as an ExecutorPlugin
and `data.artifactDrivers` when named `workflow-controller-configmap`.
Each field must contain a single YAML document. Chainsaw tests use test scope
for inline Pod and Deployment images under `spec.steps[].try[]` in `create.resource`
and `apply.resource`. Assertions do not contribute dependencies.

The detector reads runtime images from `spec.template.spec` in Argo Rollouts
(`argoproj.io/v1alpha1`) and from `spec.podTemplate.spec` in Sandbox
(`agents.x-k8s.io/v1beta1`) and SandboxTemplate
(`extensions.agents.x-k8s.io/v1beta1`) resources.

For Tekton, the detector reports literal step and sidecar images in Tasks
and inline task specs in TaskRuns, Pipelines and PipelineRuns, including
`finally` tasks. It also reads `spec.image` in alpha and beta StepActions.
These images have build scope. The detector does not resolve parameters
or follow references to external tasks or steps.

For KubeVela Application resources (`core.oam.dev/v1beta1`), the detector
reads `spec.components[i].properties.image` for `webservice`, `worker`,
`daemon`, `statefulset` and `task`
components. The `sidecar` and `init-container` traits use
`spec.components[i].traits[j].properties.image`. The `nocalhost` trait reads the
same field as a development image, skipping the language presets `go`,
`java`, `node`, `python` and `ruby`. The `k8s-objects` component reads
workloads in `properties.objects`, excluding nested KubeVela applications.
Custom component properties remain unresolved.

Other direct `spec.image` declarations include ClickHouse, WebApplication,
ThanosRuler, SpinApp, Keycloak, KafkaConnect, OpenFaaS Function,
DynamoGraphDeploymentRequest and GovernedAgent. Tigera ImageSet entries
use `spec.images[i].image`. Fission environments support runtime and builder
images and their nested Pod specs. DevWorkspace container components use
`spec.template.components[i].container.image`.

For NVIDIA Dynamo, the detector reads service main containers in
`nvidia.com/v1alpha1` DynamoGraphDeployment resources. In `nvidia.com/v1beta1`
it reads pod templates in graph components, component roles and
DynamoComponentDeployment resources. For Grove `grove.io/v1alpha1`
PodCliqueSet resources it reads each clique's `spec.podSpec`.

## Pulumi projects

The `pulumi-project` detector recognizes `Pulumi.yaml` and `Pulumi.yml` with a
project name and runtime. For inline YAML resources, `name` is the provider
package, `raw` is the resource type, and `source_group` identifies the resource.
Only a literal `options.version` supplies a version. Other runtimes are
identified without running programs. Separate packages, plugins, and function
invocations are outside this detector's current extraction scope.

## Compose variants

The scanner also checks YAML files directly inside a `compose/` directory,
including files such as `templates/compose/cache.yaml`. For custom filenames,
it requires Compose top-level keys and at least one nonempty service image.

The Docker Compose detector also reads variants such as `compose.dev.yaml`,
`docker-compose-test.yml` and `docker-compose3.yaml`. Modern files use a
`services` mapping and report `services.<service>.image` as the source group.
For legacy Compose files, the detector also accepts top-level service maps
and reports `<service>.image`. Every entry must declare an image, build or
extension via `extends`, with at least one nonempty image in the file.
Unknown service fields, reserved root keys and `x-` extensions prevent this fallback. Custom
filenames under `compose/` still require `services`.

Each file is analyzed independently without
merging overrides or expanding environment variables.

When an image is a complete expression such as `${IMAGE:-redis:7}` or
`${IMAGE-redis:7}`, Deplens reports the literal default as a conditional
runtime reference. The raw expression stays in `raw`. The tag is a
`version_constraint`, and `version` stays empty. The `default_image`
attribute preserves the entire fallback, including any digest. The
`variable` and `default_operator` attributes distinguish an unset variable
(`-`) from an unset or empty variable (`:-`). The relationship is
`inconclusive`, and the interpolation diagnostic remains. Nested expressions
and defaults that contain only part of an image remain unresolved.

## Kustomize images

For each `images` entry in a Kustomization or Component, `kustomize-images`
uses `newName` when supplied and otherwise uses `name`. It records the
effective image string in `raw`, the tag in `version` and the digest in
`attributes.digest`. The `source_group` is the entry path, such as `images[0]`.
The detector reads literal image edits without building overlays or fetching
remote resources.

## JavaScript engine and replacement constraints

For `"react": "npm:^18.2.0"`, the name stays `react` and the constraint is
`^18.2.0`. The same rule applies to exact versions and wildcard requirements.
An explicit alias such as `"ui": "npm:@demo/ui@^2"` names `@demo/ui` and
records `ui` in `attributes.declared_name`.

The `engines` group records runtime requirements for Node.js, Deno, Bun,
VS Code, Electron, Atom, Brackets, Nylas, Mailspring, Twenty, dsh,
Podman Desktop, uni-app, uni-app-x, io.js and plugin hosts identified by
`azdata`, `bb`, `bbPluginSdk`, `jan`, `kaneo`, `magpie`, `oni`, `openclaw`,
`sketch`, `teleport`, `zed`, `hydrooj`, `kitten` and `sigmaFileManager`.
Build requirements include `install-node`, npm, pnpm,
Yarn, Parcel, Git and HBuilderX. Unknown host keys and manager redirects
such as `"npm": "please-use-yarn"` are ignored. Each requirement uses
the manifest key as its generic package name and preserves the declared range
in `version_constraint`.

The `resolutions` and `pnpm.overrides` groups record the replacement package
and its specifier. For a qualified selector such as `parent@2>child`,
`attributes.selector` retains the full key. A pnpm removal (`-`) adds no
package. These groups and engine requirements have an inconclusive relationship
because the declarations alone do not establish which packages are installed.

A `catalog:` replacement in `resolutions`, `pnpm.overrides` or pnpm workspace
overrides keeps its original selector and raw specifier. The owning catalog
supplies the target and the `catalog_source`, `catalog_name` and
`catalog_specifier` attributes. Unresolved entries retain the declared
package name with a diagnostic and no inferred version. Unused catalog
definitions do not add dependencies.

Yarn resolutions and pnpm overrides support `link:` paths and simple
`workspace:` requirements. Yarn resolutions also accept `portal:` paths.
Links and portals have path origin. Workspace references keep workspace
origin and a range such as `*` or `^1.2.0` in `version_constraint`.
Explicit relative workspace paths starting with `./` or `../` use the
same `attributes.protocol` and `attributes.path` fields as links and
portals. Yarn resolutions also recognize project-relative paths with multiple
segments such as `workspace:packages/@team/widget`. The reference keeps
the selector name even when the member package has a different name.
Paths have no version. A bare `workspace:` resolution needs a Yarn manager
declaration and exactly one matching member name in the scanned workspace.
It contributes a local reference without a version. In `pnpm.overrides`, tarball templates such as
`@ROOT@/dist/lib-@VERSION@.tgz` keep the literal path in `attributes.path`.
No variables are expanded and no local targets are opened.

For esy `resolutions` of the form `owner/repo:manifest.json#commit` with
a full 40-digit hexadecimal commit, the Git reference stores the repository
shorthand in `attributes.source_url`, the JSON filename in `attributes.manifest`
and the commit in `attributes.source_ref`. The package version stays empty.

For Yarn `resolutions` with a `patch:` replacement, deplens reads a same-name
source with an exact version, an explicit `npm:` range or tag, or a `file:`
path. An outer patch can also name another package at a bare exact version,
as in `patch:lib@1.2.3#./fix.patch`. In that case `name` identifies the target
and `attributes.declared_name` preserves the alias.
Deplens follows up to eight nested patches for the same package and keeps
the full replacement in `raw` and the outer fragment in `attributes.patch`.
The underlying version appears in `version_constraint`. Local files retain
`attributes.protocol` and `attributes.path` without a version. The scanner
does not read or apply the patch.

Firefox extension manifests can declare a numeric `engines.firefox` requirement
with a comparison operator and an optional alpha or beta suffix. Deplens
keeps constraints such as `>=38.0a1` on a generic runtime reference.

The `volta`, `devEngines.runtime` and `devEngines.packageManager` groups
report generic build requirements. Volta entries can name Node.js, npm,
pnpm and Yarn. Deplens skips `volta.extends` paths. Development engines
accept single objects and lists for Node.js, Bun and Deno runtimes and
npm, pnpm, Yarn and Bun package managers. For `devEngines.packageManager`,
Corepack integrity suffixes stay in `raw` and are omitted from
`version_constraint`, as for top-level `packageManager`. A missing development engine
version leaves `version_constraint` empty. These declarations alone do
not require a lockfile.

## GitHub Actions job and service images

Deplens accepts a literal image name with or without a `docker://` prefix
in `jobs.<id>.container`, `container.image` and `services.<id>.image`.
For example, `docker://rust:1.90.0` keeps the full value in `raw` and
reports `rust` as the name and `1.90.0` as the version. A digest stays
in `attributes.digest`. This describes the declared dependency without
checking whether a runner can start the container.

## GitHub Actions templates and nested workflows

`github-actions-template` scans YAML files directly in `workflow-templates/`.
`github-actions-nested` scans YAML files in subdirectories of
`.github/workflows/`, including archived examples. `github-actions-example`
scans YAML files in `examples/` directories under `.github/actions/`.
All three rules use `template: true`. A workflow needs an `on` key and a job
with steps or a reusable workflow call. A match does not establish that
GitHub runs the file.

These rules also recognize template modules with a boolean `_module: true`
marker and named step lists in place of a trigger. The list name supplies
the step group. References belong to the module file. Deplens does not
expand includes in other workflows.

When a workflow step repeats the `env` key, Deplens skips the conflicting
environment mappings and reports a warning. Other YAML errors, including
duplicate `uses` keys, still fail validation.

## Forgejo and Gitea workflows

The `forgejo-actions-workflow` and `gitea-actions-workflow` detectors read
YAML files directly under `.forgejo/workflows` and `.gitea/workflows`.
They share the GitHub Actions workflow parser with `forge: true`.
Composite action metadata under `.forgejo/` and `.gitea/` follows the
same repository URL rules.
Repository actions have generic package type and Git origin. A shorthand
reference such as `actions/checkout@v4` keeps `actions/checkout` as its name
and omits `attributes.source_url` because the instance chooses the host.
When the entire revision is an environment expression like `actions/checkout@${{ env.PIN }}`, the action keeps its literal name and raw text. The revision and version fields remain empty.
An explicit HTTPS action keeps its repository URL in `attributes.source_url`
and any subdirectory in `attributes.source_path`. The scanner makes no
network requests. Setup tools and container images remain separate references.

## GitHub Actions setup tools

Workflows and composite actions can declare two versions in one step.
For example, `actions/setup-node@v4` with `node-version: 22.x` produces
the GitHub action reference and a generic build dependency named `node`
with `version_constraint` set to `22.x`. Its `source_group` points to the
specific input, such as `jobs.build.steps[0].with.node-version`.

A workflow or composite action calling `./.github/actions/…` or `$/.github/actions/…` can also
declare a literal Node.js, Python, Go or JDK version. Deplens checks that the
local composite declares the corresponding input and forwards it directly
to the matching official setup action. For example, `node-version: 22`
at the call site and `node-version: ${{ inputs.node-version }}` on
`actions/setup-node` produce a Node.js requirement on the caller.
Both files must be part of the scan. Deplens follows one local call,
keeps the path reference and does not evaluate expressions or defaults.

For a local reusable workflow that forwards declared string inputs named
`steps-pre` or `steps-post` to `envoyproxy/toolshed/actions/github/run`,
Deplens reads literal remote action references from the caller’s YAML step lists.
The `source_group` identifies the job input or the `strategy.matrix.include`
entry when the caller passes the matching matrix field. Both workflows must
be in the same scanned project.

Steps inside a `parallel` list use the same extraction rules. For example,
`jobs.build.steps[0].parallel[1].with.version` identifies the second
parallel step inside the first step of the build job.

For `jaxxstorm/action-install-gh-release` and `sigoden/install-binary` on
GitHub, a literal `repo` and `tag` pair adds a direct GitHub build dependency.
For example, `repo: WebAssembly/binaryen` and `tag: version_133` produce
`WebAssembly/binaryen@version_133`. The tag stays in `version_constraint`
and `attributes.source_ref`. The source group ends in `.with.tag`.

For `docker/setup-docker-action`, a literal image selector such as
`version: type=image,tag=29` gives the Docker build dependency a
`version_constraint` of `29`. Additional options and dynamic tags are skipped.

For `subosito/flutter-action`, an explicit `channel` of `stable`, `beta`
or `master` supplies the Flutter constraint when both `flutter-version`
and `flutter-version-file` are absent.

For `baptiste0928/cargo-install`, the `crate` input names a direct Cargo
build dependency. Its source group ends in `.with.crate`. For example,
`crate: cargo-nextest` produces a registry reference even when no version
is supplied. A literal `version` such as `=0.9.152` stays in
`version_constraint`. A literal HTTPS `git` input sets the Git origin
and `attributes.source_url`. Dynamic inputs do not supply a version.

Supported actions include `actions/setup-node`, `actions/setup-python`,
`actions/setup-go`, `actions/setup-java`, `actions/setup-dotnet`,
`ruby/setup-ruby`, `pnpm/action-setup`, `astral-sh/setup-uv`, and
`oven-sh/setup-bun`. The following actions also emit generic build requirements.

| Action | Input | Tool |
| --- | --- | --- |
| `abatilo/actions-poetry` | `poetry-version` | `poetry` |
| `aquasecurity/setup-trivy` | `version` | `trivy` |
| `aquasecurity/trivy-action` | `version` | `trivy` |
| `astral-sh/ruff-action` | `version` | `ruff` |
| `azure/setup-kubectl` | `version` | `kubectl` |
| `biomejs/setup-biome` | `version` | `biome` |
| `bufbuild/buf-setup-action` | `version` | `buf` |
| `cloudflare/wrangler-action` | `wranglerVersion` | `wrangler` |
| `cycjimmy/semantic-release-action` | `semantic_version` | `semantic-release` |
| `dart-lang/setup-dart` | `sdk` | `dart` |
| `denoland/setup-deno` | `deno-version` | `deno` |
| `docker/setup-compose-action` | `version` | `docker-compose` |
| `erlef/setup-beam` | `elixir-version` | `elixir` |
| `erlef/setup-beam` | `gleam-version` | `gleam` |
| `erlef/setup-beam` | `otp-version` | `erlang` |
| `erlef/setup-beam` | `rebar3-version` | `rebar3` |
| `expo/expo-github-action` | `eas-version` | `eas-cli` |
| `extractions/setup-just` | `just-version` | `just` |
| `fast-actions/setup-dotnet` | `sdk-version` | `dotnet` |
| `hashicorp/setup-terraform` | `terraform_version` | `terraform` |
| `helm/kind-action` | `kubectl_version` | `kubectl` |
| `helm/kind-action` | `version` | `kind` |
| `jakebailey/pyright-action` | `version` | `pyright` |
| `jdx/mise-action` | `version`, or `min_version` when `version` is absent | `mise` |
| `jwlawson/actions-setup-cmake` | `cmake-version` | `cmake` |
| `mozilla-actions/sccache-action` | `version` | `sccache` |
| `opentofu/setup-opentofu` | `tofu_version` | `tofu` |
| `pdm-project/setup-pdm` | `version` | `pdm` |
| `peaceiris/actions-hugo` | `hugo-version` | `hugo` |
| `pnpm/setup` | `version` | `pnpm` |
| `tempoxyz/gh-actions/vendor/pnpm/action-setup` | `version` | `pnpm` |
| `pnpm/setup` | `runtime` with a `node@` prefix | `node` |
| `pnpm/setup` | Bare `runtime` name without a version | `node`, `bun` or `deno` |
| `voidzero-dev/setup-vp` | `node-version` | `node` |
| `prefix-dev/setup-pixi` | `pixi-version` | `pixi` |
| `pyo3/maturin-action` | `maturin-version` | `maturin` |
| `sigstore/cosign-installer` | `cosign-release` | `cosign` |
| `snok/install-poetry` | `version` | `poetry` |
| `terraform-linters/setup-tflint` | `tflint_version` | `tflint` |
| `dtolnay/rust-toolchain` | `toolchain` | `rust` |
| `actions-rust-lang/setup-rust-toolchain` | `toolchain` | `rust` |
| `moonrepo/setup-rust` | `channel` | `rust` |
| `golangci/golangci-lint-action` | `version` | `golangci-lint` |
| `docker/setup-buildx-action` | `version` | `buildx` |
| `goreleaser/goreleaser-action` | `version` | `goreleaser` |
| `azure/setup-helm` | `version` | `helm` |
| `gradle/actions/setup-gradle` | `gradle-version` | `gradle` |
| `subosito/flutter-action` | `flutter-version` | `flutter` |
| `conda-incubator/setup-miniconda` | `miniforge-version` | `miniforge` |
| `crystal-lang/install-crystal` | `crystal` | `crystal` |
| `docker/setup-docker-action` | `version` | `docker` |
| `docker/setup-docker-action` | `channel` of `stable`, `edge` or `test` when `version` is absent | `docker` |
| `foundry-rs/foundry-toolchain` | `version` | `foundry` |
| `github/gh-aw-actions/setup-cli` | `version` | `gh-aw` |
| `hashicorp/setup-packer` | `version` | `packer` |
| `j178/prek-action` | `prek-version` | `prek` |
| `julia-actions/setup-julia` | `version` | `julia` |
| `raven-actions/actionlint` | `version` | `actionlint` |
| `reviewdog/action-setup` | `reviewdog_version` | `reviewdog` |
| `stcarolas/setup-maven` | `maven-version` | `maven` |
| `supabase/setup-cli` | `version` | `supabase` |
| `superfly/flyctl-actions/setup-flyctl` | `version` | `flyctl` |
| `swift-actions/setup-swift` | `swift-version` | `swift` |
| `voidzero-dev/setup-vp` | `version` | `vite-plus` |
| `pulumi/actions` | `pulumi-version` | `pulumi` |
| `chia-network/actions/setup-python` | `python-version` | `python` |
| `conda-incubator/setup-miniconda` | `python-version` | `python` |
| `oracle-actions/setup-java` | `release` | `java` |
| `graalvm/setup-graalvm` | `java-version` | `java` |
| `graalvm/setup-graalvm` | `version` | `graalvm` |
| `helm/chart-releaser-action` | `version` | `chart-releaser` |
| `helm/chart-testing-action` | `version` | `chart-testing` |
| `zizmorcore/zizmor-action` | `version` | `zizmor` |
| `renovatebot/github-action` | `renovate-version` when `renovate-image` is absent | `renovate` |

Both tools accept `latest`. Zizmor also accepts release candidates such
as `v1.32.0rc1`. Deplens skips omitted versions for these tools.

Two inputs declare Docker images with build scope. The Kind action
`helm/kind-action` accepts `node_image`. The Renovate action accepts
`renovate-image`. A tag or digest on the image takes precedence. For
an untagged Renovate image without a digest, Deplens appends a literal
`renovate-version` when supplied. For example, `team/image` and `45.4.0`
produce `team/image:45.4.0` in `raw`. The source group points to the
image field. Expressions and malformed image references are skipped.

An action can declare several tools. For example, `helm/kind-action` can
supply both `version` for Kind and `kubectl_version` for kubectl. Each
reference points to its own input. Most actions require an explicit tool input.

For example, `pnpm/setup` with `runtime: node@^26.12.1` emits a Node.js
reference with the constraint `^26.12.1`. Both `pnpm/setup` and
`voidzero-dev/setup-vp` also accept the Node.js selector `lts`.

For `jdx/mise-action`, a minimum such as `min_version: 2026.12.0` yields
`mise` with the constraint `>=2026.12.0`. An explicit `version` takes precedence.

For `actions/setup-java`, an explicit `java-package: jre` names the runtime
dependency `java-jre`. The default JDK keeps the name `java`. Both read
`java-version` and have build scope.

For `fast-actions/setup-dotnet`, literal scalar SDK inputs can contain comma-separated or multiline selectors, including `10.x.x`, `latest`, `lts` and `sts`. Runtime inputs are separate and do not supply SDK versions.

For `actions/setup-java`, `actions/setup-dotnet` and `actions/setup-python`,
a multiline version input emits one reference per recognized line. All
references share the input's `source_group`. Blank lines and expressions
are skipped. For example, a Python input with `3.10` and `3.12` on separate
lines keeps both constraints with their original precision.

Setup inputs can select a release channel. Deplens keeps the literal selector
in `version_constraint` and leaves `version` empty.

| Tool | Recognized selectors |
| --- | --- |
| Node.js | `*`, major version alternatives such as `16 || 22`, `latest`, `current`, `node`, `lts/*` and `lts/` followed by an alphabetic name |
| Go | `stable`, `oldstable`, caret wildcards such as `^1.16.x` |
| Python | `*`, free-threaded versions such as `3.14t`, PyPy selectors such as `pypy-3.11` and `pypy-3.11-nightly` |
| Ruby | `ruby`, `head`, `mswin`, JRuby versions such as `jruby-9.4` |
| .NET SDK | `latest`, feature bands such as `10.0.1xx` |
| Dart | `latest`, `stable` |
| Pulumi | `latest`, `dev` |
| GoReleaser | `latest`, `nightly` |
| Bun | `latest`, `canary` |
| Deno | `latest`, `canary`, `vx.x.x` |
| Foundry | `nightly` |
| GraalVM | `mandrel-latest`, innovation releases such as `25i-latest` |
| Java | `EA`, `latest-ea` |
| Julia | `lts` |
| prek | `latest-known` |
| golangci-lint | `latest`, full commit hashes |
| uv | `latest`, `latest-known` |
| Biome, Buildx, Docker, Docker Compose, EAS CLI, Elixir, Helm, Hugo, kubectl, Miniforge, Packer, Pixi, pnpm, Poetry, reviewdog, Ruff, Supabase, TFLint | `latest` |

For example, `docker/setup-buildx-action` with `version: latest` declares
`buildx@latest`. Omitting the input leaves the tool version unspecified
and produces no Buildx reference.

Explicit Rust inputs also accept `stable`, `beta` and `nightly`, optionally
followed by a calendar date as in `nightly-2026-01-15`. These selectors
stay in `version_constraint`. A channel can also specify a target triple
such as `stable-x86_64-pc-windows-msvc`. The `toolchain` input on
`dtolnay/rust-toolchain` also accepts relative selectors such as
`stable 2 weeks ago`. Deplens keeps this text without calculating a date.

For [dtolnay/rust-toolchain](https://github.com/dtolnay/rust-toolchain#example-workflow)
on GitHub, a channel or numeric Rust 1.x revision also selects the toolchain
when the step omits `with.toolchain`. For example, `dtolnay/rust-toolchain@1.89.0`
keeps the action reference and adds `rust@1.89.0` with a `source_group` ending
in `.uses`. An explicit toolchain takes precedence. A commit hash or
`master` alone supplies no Rust version.

The detector reads literal numeric versions, trailing wildcards and numeric
ranges such as `^1.27`, `~> v2` and `>=22.18.0 <23`. Python also accepts equality selectors such as
`==3.8` and ranges with spaces around a hyphen, such as `3.8 - 3.15`.
Comparison operators can be combined with `||`. The complete range stays in
`version_constraint` and `version` stays empty. It skips expressions, version files, and runner labels.

## pnpm workspace overrides

In `pnpm-workspace.yaml` and `pnpm-workspace.yml`, the `overrides` group
uses the same replacement and selector fields as `pnpm.overrides` in
`package.json`. The workspace file owns those references. A convergence
selector such as `"@demo/widget@": "2.3.4"` records `@demo/widget` with
constraint `2.3.4` and keeps the final `@` in `attributes.selector`. Catalog definitions
continue to supply constraints to the manifests that use them.

## Yarn catalog ownership

An explicit Yarn manager pin selects the Yarn catalog when the root
manifest also contains a catalog. Workspace members with a local
`.yarnrc.yml` that sets only unrelated options can use the root catalog.
A local catalog or separate workspace still establishes its own boundary.

## JavaScript package manager requirements

A numeric npm, pnpm, Yarn, vlt, nub, aube or Bun version in `packageManager` produces
a generic build tool reference. Major and major.minor requirements stay
partial. For example, `npm@11` records `11` in `version_constraint` and
leaves `version` empty. The `raw` field retains the full declaration, including
any Corepack integrity hash. The `version_constraint` field contains the
requested version. For legacy Corepack pins, a `+sha1.` suffix followed
by 40 hexadecimal digits is kept only in `raw`. Deplens does not verify
the digest. If a full manager version ends with an empty build suffix, as
in `pnpm@8.15.9+`, extraction is partial. Deplens reports the manager name
and raw declaration with a diagnostic and leaves both version fields empty.
A manager pin alone does not require a lockfile.

## cdnjs assets in HTML

The HTML detector keeps external script URLs in `raw`. For scripts and
stylesheet links under `cdnjs.cloudflare.com/ajax/libs/`, it also reports
the library name and version from the URL, with `source_group` set to
`cdnjs`. For example, `jquery/3.7.1/jquery.min.js` identifies `jquery`
version `3.7.1`. The filename and query string stay in `attributes.source_url`.

Deplens also reads assets inside Internet Explorer conditional comments
such as `<!--[if lt IE 9]><script src="https://example.org/legacy.js"></script><![endif]-->`.
The same URL rules apply inside these blocks. The scanner recognizes simple
IE conditions and version comparisons. It skips ordinary HTML comments
and does not evaluate browser conditions.

## Gradle wrapper distributions

The Gradle wrapper detector reads the version from the `gradle-<version>-bin.zip`
or `gradle-<version>-all.zip` filename in a literal HTTP(S) `distributionUrl`.
It records a direct build dependency named `gradle`. The unescaped URL is
available in `raw` and `attributes.source_url`. The scanner never downloads it.

## Homebrew formulae

For Ruby formulae under `Formula/`, the detector reads literal class-level
`url` and `depends_on` declarations without running Ruby. It also reads
literal URLs directly inside a class-level `stable do` block. A source archive
has build scope and an inconclusive relationship. GitHub archive tags,
release download tags and npm registry tarballs can provide a name and
version. For PyPI source distributions under `files.pythonhosted.org/packages/`,
a filename such as `task_cli-1.2.0.tar.gz` gives the normalized name `task-cli`
and version `1.2.0`. Cargo archives on `static.crates.io` must repeat the crate
name in the directory and filename, as in `crates/tool/tool-1.2.3.crate`.
Both formats support dotted numeric versions.

GitHub archives under `/archive/refs/tags/` preserve the full tag, including
slashes. For example, `releases/cli/v2.1.tar.gz` gives version `releases/cli/v2.1`.

An HTTPS `.git` URL followed by a literal double-quoted `tag:` and a
double-quoted 40-digit hexadecimal `revision:` gives a Git reference.
For `https://github.com/acme/tool.git`, the name is `acme/tool`. Other
hosts use the hostname and repository path, such as `git.example.org/acme/tool`.
The tag supplies the version. The commit is stored in `source_ref` with
`source_ref_kind` set to `revision`.

Outside those hosts, a literal release archive such as
`https://example.org/tiny-tool-1.2.3.tar.xz` in `tiny-tool.rb` with class
`TinyTool` yields the generic package `tiny-tool` and archive version
`1.2.3`. The archive name must match the formula name ignoring case. Deplens
uses the formula spelling and extracts the dotted numeric version from
names such as `Tiny-Tool-v1.2.3.tar.gz`, `tiny-tool_1.2.3.orig.tar.xz` and
`tiny-tool-1.2.3-src.zip`. It also accepts `-source`, `.src` and the
`-everywhere-src-` prefix before a version.
For other HTTPS releases, the class and formula filename can confirm the
package name even when an archive label such as `1.4rc5` or `20261201`
does not establish the package version. This requires a literal `sha256`
declaration at the same indentation directly after the URL or its
`mirror` and `version` lines. Deplens reads the declaration offline and
does not verify archive contents. These references keep the URL
and omit the version. This also covers matching Codeberg and SourceHut
repository archives, PyPI source distributions and Apache mirror links
with a single literal `path` parameter. Other generic archive URLs with
queries or fragments retain the URL alone. Archive versions
describe the downloaded source and exclude Homebrew revisions.

Named `depends_on` entries are direct references. The detector recognizes
build, test and optional qualifiers. It skips nested resource URLs and
reports unsupported expressions as incomplete extraction.

## Shared Gradle scripts

The `java-gradle-script` detector reads dependency declarations from additional
`.gradle` and `.gradle.kts` files, such as a shared convention script. It uses
the same Maven coordinates and configuration groups as the Gradle build
detectors. Standard build and settings filenames retain their own detectors.

For standard configurations such as `implementation` and `testRuntimeOnly`,
Deplens keeps the Maven name in `"org.example:lib:$version"` or
`"org.example:lib:${versions.lib}"`. It preserves the raw coordinate, leaves
the version and constraint empty, and reports partial extraction. It never
evaluates Gradle expressions.

Deplens recognizes `*.versions.toml` outside `gradle/` when the TOML contains
a recognizable library or plugin declaration. For example, a library in
`buildSrc/deps.versions.toml` can use a version from the same file.
Automatic `libs` accessor resolution still uses `gradle/libs.versions.toml`.
Catalog entries alone do not establish which dependencies a build uses.
Groovy assignments such as `ext.client = "org.demo:client:2.1"` and direct
entries in `ext { ... }` use `source_group` of `ext`. Deplens also follows
dot assignments to local maps exported by `ext.deps = deps`. For example,
`ui.button` linked through `deps.ui = ui` keeps `ui.button` as its alias
under `ext.deps`. These entries require a literal version or a simple
interpolation of an earlier literal. The relationship is `inconclusive`
because the assignment alone does not establish a consumer.

In Groovy builds, literal Maven coordinates in `ext.dependencies`,
`ext.externalDependency`, `ext.externalDependencies`, `ext.dependencyStrings`,
`ext.deps` and `ext.libraries` use the map name as `source_group` with
the `ext.` prefix. The entry key becomes `attributes.alias`. The relationship
is `inconclusive` because a declaration alone does not establish usage.
The parser reads one entry per line. It also recognizes maps directly inside
Groovy `ext { ... }` blocks, including `lib`, `libs`, `library` and names ending in
`Library` or `Dependencies`. A top-level `libs += [...]` can extend an earlier
top-level extra property. For a double-quoted coordinate such as
`org.example:api:$versions.api`, the name and raw expression are retained
and a literal version can supply a constraint such as `[2.4.0]`. Deplens reads
a flat `versions += [...]` immediately before the catalog when a top-level
`ext` block initialized the map. A leading literal assignment in the same
`ext` block can also supply a scalar such as `${apiVersion}`. Ambiguous or
unresolved variables leave the constraint empty. Computed names and complex
expressions are skipped.

A top-level assignment such as `ext.deps = core + tools` exports local
Groovy maps declared with `def`. Deplens reports their entries under
`ext.deps`. A `rootProject.ext.deps` map can use unique literal versions
declared at the start of the script as `rootProject.ext.apiVersion = "2.4"`.
For an indexed lookup such as `org.example:api:${versions["api"]}`, Deplens
keeps the name and raw expression. A prior flat literal `versions`, `version`
or `android` map in the same top-level `ext` block can supply a numeric-leading
version. Ambiguous bindings stay unresolved. In `ext.support`, entries need a resolved indexed `versions` lookup or a literal AndroidX, Android Support or Material coordinate.

Groovy dependency catalogs also include `dep`, `depends`, names ending in `Libs`, and nested groups in `project.ext.spec`. Nested keys form dotted aliases. Lists of literal coordinates use zero-based suffixes. A literal `@aar` suffix is kept in `raw` and recorded as `attributes.extension`. For explicit extra properties, a preceding literal top-level or buildscript binding can supply the version in `"org.example:api:$apiVersion"` or `'org.example:api:' + apiVersion`. Dynamic expressions remain unresolved.

### Kotlin DSL version lookups

For `implementation("org.example:codec:${project.ext["v"]}")` in a Gradle
Kotlin build, a preceding sibling `ext { set("v", "2.3") }` supplies the
constraint `[2.3]`. Deplens keeps the raw expression. It accepts a flat block
of literal-key setters immediately before `dependencies`. Duplicate keys,
computed values and ambiguous assignments leave the version unresolved.
For `${property("v")}` Deplens keeps the literal package name and reports
partial extraction. It never invokes the lookup function.

### Gradle tool versions

Gradle build and auxiliary scripts report tool settings as direct build
dependencies. For example, `checkstyle { toolVersion = "10.1" }` produces
`com.puppycrawl.tools:checkstyle` with constraint `[10.1]`, source group
`checkstyle.toolVersion` and raw assignment `toolVersion = "10.1"`.

| Setting | Maven name used to track the tool release |
| --- | --- |
| `checkstyle.toolVersion` | `com.puppycrawl.tools:checkstyle` |
| `jacoco.toolVersion` | `org.jacoco:jacoco` |
| `pmd.toolVersion` | `net.sourceforge.pmd:pmd-java` |
| `spotbugs.toolVersion` | `com.github.spotbugs:spotbugs` |
| `googleJavaFormat.toolVersion` | `com.google.googlejavaformat:google-java-format` |
| `jmh.jmhVersion` | `org.openjdk.jmh:jmh-core` |
| `lombok.version` | `org.projectlombok:lombok` |
| `composeOptions.kotlinCompilerExtensionVersion` inside `android` | `androidx.compose.compiler:compiler` |

The name tracks a release that may include several artifacts. Deplens
reads literal versions, simple local bindings, unambiguous inherited Gradle
extras and direct version keys in the default catalog. It records the
assignment in the consuming script. A later runtime override may change
the effective version.

### Gradle Protobuf tools

In a Gradle `protobuf` block, `protoc { artifact = "org:compiler:2" }`
declares a build dependency with source group `protobuf.protoc`. Named
generators under `plugins` use `protobuf.plugins.<name>`. For example,
`io.grpc:protoc-gen-grpc-kotlin:1.4.1:jdk8@jar` has constraint `[1.4.1]`,
classifier `jdk8` and extension `jar`. A simple version variable preserves
the package name and raw coordinate with an empty constraint. Conditional
declarations are inventoried without selecting a platform or running Gradle.

### Gradle forced versions

A single quoted Maven coordinate in `resolutionStrategy.force("org.example:core:1.2")`
or a direct `force` call inside `resolutionStrategy { ... }` has source group
`resolutionStrategy.force` and constraint `[1.2]`. The relationship is
`inconclusive` because the rule only applies if the module is selected.
Simple version variables in double-quoted coordinates preserve the name and
raw expression with an empty constraint. Groovy also supports the call without
parentheses. A comma-separated list of quoted coordinates produces one constraint per module. Computed names are skipped.

### Gradle plugin requests

A literal `id("org.example.tool") version "1.2"` in a `plugins` block produces a generic build dependency named `org.example.tool`, with `source_group` set to `plugins` and `version_constraint` set to `1.2`. This uses the same ID as a version catalog. Deplens includes `apply false` declarations and skips unversioned IDs.

Two forms preserve the plugin name when the version cannot be resolved.
In Groovy `settings.gradle`, a `pluginManagement.plugins` request such as
`id "org.example.tool" version "${toolVersion}"` reports `org.example.tool`.
In Kotlin DSL scripts, `kotlin("jvm") version "{{plugin_version}}"`
reports `org.jetbrains.kotlin.jvm`. The `raw` coordinate retains the original
version expression. Extraction is partial and the version constraint is empty.
Other computed plugin versions are skipped.

In `*.gradle.kts` scripts, `kotlin("jvm") version "2.2.20"` produces the
same plugin ID as `id("org.jetbrains.kotlin.jvm") version "2.2.20"`.
The same expansion applies to dotted suffixes such as `plugin.serialization`.
Chained calls such as `kotlin("android").version("1.8.10").apply(false)`
are supported. Requests with the same ID and version appear once per script.

For `val v = "2.2.20"` followed by `kotlin("jvm") version v`, Deplens uses
`2.2.20` in the constraint and the normalized `raw` coordinate. A Groovy
`def` works similarly for `id` requests. The declaration must precede the
request in the same uninterrupted block. A Kotlin `run` directly inside
`plugins` has its own bindings. Values do not carry across nested blocks.

### Bazel Git repositories and Conan recipes

Deplens reads `git_repository` and `new_git_repository` loaded from Bazel’s `@bazel_tools//tools/build_defs/repo:git.bzl` in workspaces and macros, or bound with `use_repo_rule` in modules. A literal GitHub HTTPS remote and a tag or full 40-digit commit produce a Git reference named `owner/repo`. The attributes `source_url`, `source_ref` and `source_ref_kind` preserve the remote and pin. Branches and computed pins are skipped.

In `conanfile.txt` and `conanfile.py`, a requirement such as `lib/1.0@org/stable#abc123` keeps `1.0` as its version constraint and stores `abc123` in `recipe_revision`, separately from `user` and `channel`. Python class attributes can use multiline lists and tuples of literal requirements.

### Bazel workspace archives

In `WORKSPACE` and `WORKSPACE.bazel`, direct `http_archive` calls with literal GitHub archive or release URLs produce a build dependency named `owner/repository` with package type `github`. The URL is preserved in `raw` and `attributes.source_url`. The archive revision or release tag is stored in `attributes.source_ref` with kind `revision`. It does not imply a resolved version. Mirrors do not add dependencies. Conflicting GitHub coordinates and computed URL lists produce incomplete extraction. Deplens does not evaluate macros.

In `.bzl` files, Deplens also reads standalone `http_archive` calls inside macro bodies and conditional branches when the file loads `http_archive` by name from `@bazel_tools//tools/build_defs/repo:http.bzl`. The same URL and revision fields apply. These are declared dependencies. Deplens does not determine whether a macro runs or a branch is taken.

### Bazel Maven artifacts

In `MODULE.bazel`, Deplens follows direct assignments such as `jvm = use_extension("@rules_jvm_external//:extensions.bzl", "maven")` and reads literal coordinates in `jvm.install(artifacts = [...])`. The source group is `maven.install`. The scope is build unless the extension declares `dev_dependency = True`, which sets development scope. Reassigning the handle stops extraction through that binding.

In `WORKSPACE`, `WORKSPACE.bazel` and `.bzl` files, Deplens reads literal strings in the `artifacts` list of `maven_install` loaded from `@rules_jvm_external//:defs.bzl`. For example, `org.example:ui:aar:2.0` declares a Maven build dependency named `org.example:ui` with `version_constraint` set to `[2.0]` and `attributes.type` set to `aar`. An optional classifier follows the type and precedes the version. The original coordinate is preserved in `raw`. Computed entries produce incomplete extraction.

### Bazel module dependencies

Deplens analyzes `MODULE.bazel` and `*.MODULE.bazel` fragments independently. An extension handle must be assigned in the same file before use. Reassignment invalidates the handle. The scope defaults to `build` and a literal `dev_dependency = True` on the binding selects `development`.

- With the `rules_rust` crate extension, `rust.spec(package = "serde", version = "=1.0.200")` reports a Cargo dependency with `source_group` set to `crate.spec` and `version_constraint` set to `=1.0.200`.
- With the `rules_oci` extension, `images.pull(image = "example.org/team/runner", tag = "1.2", name = "runner")` reports a Docker dependency named `example.org/team/runner` with `version` set to `1.2` and `source_group` set to `oci.pull`.
- With the `rules_img` pull rule bound by `use_repo_rule`, a literal registry and repository form the image name. The source group is `img.pull`. Both image rules preserve a literal digest in `attributes.digest`.

A top-level `bazel_dep(name = "rules_cc", version = "0.2.16")` declares a direct generic dependency named `rules_cc`. Deplens records the requested version in `version_constraint`, leaves the resolved `version` empty and sets `source_group` to `bazel_dep`. The default scope is `build`. A literal `dev_dependency = True` sets it to `development`. A repository alias does not change the module name. For a computed version, Deplens keeps the literal name and reports incomplete extraction.

### sbt project files

Deplens reads literal Maven coordinates from `project/plugins.sbt` and `project/Dependencies.scala` using the same Maven constraint format as `build.sbt`. Plugin file dependencies use build scope. Direct `addSbtPlugin` calls use the source group `addSbtPlugin`. The scanner does not execute Scala or evaluate computed versions.

For a top-level call such as
`addSbtPlugin("org.example" % "sbt-tool" % sys.props("tool.version"))`,
Deplens reports `org.example:sbt-tool` and keeps the full call in `raw`.
It leaves the version constraint and VERS empty. It does not read the property.

In `project/*Plugin.scala`, Deplens recognizes an sbt `AutoPlugin` that
requires `plugins.JvmPlugin` and sets `scalaVersion` from a literal
`sys.props` key inside `projectSettings = Seq(...)`. The file is a build
definition with unknown dependency presence. The runtime setting does
not establish a Scala library name or version.

For a declaration such as `val release = "1.2.3"` followed by `"sample" %% "client" % release`, Deplens reports `sample:client` with constraint `[1.2.3]` and raw value `sample%%client@1.2.3`. The operator stays in the raw value. The scanner follows a single earlier literal binding within its enclosing braces. It skips forward references, repeated names and Scala 3 indentation-based object scopes.

For `libraryDependencies += "sample" %% "client" % Versions.client`,
Deplens reports `sample:client` and keeps the coordinate expression in
`raw`. It leaves the version constraint and VERS empty when it cannot
resolve the version. This also applies to direct module values declared
with `val` and entries in a dependency `Seq`.

In `build.sbt`, a literal `scalaVersion := "2.13.16"` or `ThisBuild / scalaVersion := "2.13.16"` yields `org.scala-lang:scala-library` with constraint `[2.13.16]`, runtime scope and source group `scalaVersion`. The relationship is inconclusive because the library is implicit. Deplens skips this inference for Scala 3, computed versions and scripts that assign `autoScalaLibrary`, `scalaOrganization`, `scalaHome` or `manageScalaInstance`.

In `project/build.properties`, `sbt.version=1.10.7` yields a generic build dependency named `sbt`, with version `1.10.7` and source group `sbt.version`.

### Dockerfile apt version operands

In Dockerfile `RUN` instructions, plain `sudo` before apt, apt-get, apk or pip preserves the same package references and build scope as a direct command. For example, `RUN sudo apt-get install -y git` reports `git` as a Debian dependency. The same rule applies to plain `chronic`, `eatmydata` and to `env` with zero or more literal
`NAME=value` assignments. For example, `RUN env LANG=C eatmydata apt install jq`
reports only `jq`. After `sudo`, Deplens accepts `-E` and literal assignments such
as `DEBIAN_FRONTEND=noninteractive`. It skips dynamic assignments and
unknown wrapper options. It never reads the host environment.

For `apk --no-interactive add curl@edge`, the package name is `curl` and
`raw` retains `curl@edge`. A repository tag does not specify a version.
APT also accepts `--allow-remove-essential` as a flag without a value.

In `.tmpl` and `.tpl` Dockerfiles, a stage such as `FROM {{ .base }} AS build`
leaves the image unresolved. Deplens can still read literal install commands
and recognize the stage alias. It skips RUN instructions containing template
actions and does not evaluate conditions. These dependencies may be conditional.

For `RUN apt-get install jq=${JQ_VERSION}`, Deplens reports `jq` as a Debian build dependency, preserves the variable in `raw` and leaves both version fields empty. An unquoted trailing glob such as `git=1:2.*` also preserves the name and raw text without assigning a version or constraint. A quoted pattern such as `'curl=7.88.*'` gives `version_constraint` the value `=7.88.*`. Neither declaration establishes a resolved version.

Dockerfile `RUN` keeps literal package names after local archive globs, architecture-qualified operands and conditional version expressions. For example, `apt-get install ./cache/*.deb jq` yields `jq` as a direct build dependency. The scanner never expands the glob. It recognizes Bash `--login` and grouped flags such as `-ceuo pipefail`. A top-level shell function can supply packages when the next statement calls it directly. If a later shell expression fails to parse, a plain leading apt or apk install followed by `&&` can still supply names. Extraction stays partial.

In Dockerfile variants ending in `.template` or `.erb`, a shell `RUN` with one simple ERB `if` or `unless` around a single package word is analyzed with and without that word. Deplens keeps dependencies common to both commands and marks extraction partial. It skips more complex ERB commands and never runs Ruby. For example, `apt install curl <% if dev? %>extra <% end %> git` yields `curl` and `git`.

With `RUN xargs apt-get install -y curl`, Deplens reads the fixed argument `curl`. It skips input supplied through the pipe and commands with options before the installer. A compound pin such as `lib=${VERSION}-1~${DIST}` or an unquoted pattern like `lib=2.*-1` supplies the package name and raw expression only.

For `RUN apt-get install clang-$LLVM_VER cmake`, Deplens reports `cmake` and skips the computed package name. This also applies to `apk add` and unquoted patterns such as `libflac*`. A bare variable can supply a flag that consumes the following word. In `RUN apt-get install $OPTIONS release curl`, Deplens skips `release` because it may be a flag value and reports `curl`. A fixed-name package expression or a proven package variable can also fill this skipped slot. An unknown variable or flag in that slot stops extraction. After a literal APT package, a quoted variable follows the same rule as a bare one. After `--`, the first literal package remains visible. The scanner reads shell words as written and does not simulate field splitting or pathname expansion at runtime.

For a stage selected by `FROM base-${TARGETARCH}`, Deplens checks all
matching stage aliases declared earlier in the file. If each sets a numeric
version with `ENV V 1.0` and then a package with `ENV TOOL tool=${V}`,
`RUN apt-get install ${TOOL} codec=${VER}` reports `codec` with its raw
version expression. The package and version can differ by architecture.
Deplens leaves `${TOOL}` unresolved. This check supports a direct apt
install command or one following `apt-get update &&`. It assumes the build
uses one of the declared stages. Unknown bindings stop extraction as usual.

In Dockerfile shell commands, a standalone, unquoted backtick substitution
containing only a comment contributes no argument. For example,
`` RUN apt-get install -y `# build tools` make `` reports only `make`.
Deplens does not execute substitutions.

For `RUN q=$([ "$DEBUG" = yes ] || echo -qq) && apt update $q && apt install $q git`, the test produces either no flag or a quiet flag, so Deplens reports `git`. This applies to a leading assignment followed directly by apt or apt-get install, optionally with an intervening apt update. Unknown flags and reassignment stop extraction at the variable. If an option needs a value, a dynamic value also stops apt extraction because the next word could become its argument.

For Dockerfile stages using `SHELL ["/bin/ash", "-eo", "pipefail", "-c"]`,
Deplens reads package commands in shell-form `RUN` instructions. It also
accepts `-o pipefail` after `-c`. With `-n` or `-o noexec`, Deplens skips
shell-form instructions. Exec-form instructions bypass the shell.

### Ruby gemspec literals

In gemspec dependency calls, Deplens reads literal names such as
`%q<rake>.freeze` and keeps development dependencies separate from runtime
dependencies. Backtick commands, percent word arrays and heredoc descriptions
can contain globs or text resembling declarations. The scanner skips their
contents without running Ruby or shell commands.

## XcodeGen Swift packages

In `project.yml` or `project.yaml` with a project name and a target map, Deplens reads the top-level `packages` map. Each key becomes a direct Swift dependency name with `source_group` set to `packages`. Local paths appear in `attributes.source_path` and Git URLs in `attributes.source_url`.

For a remote package, `attributes.requirement` identifies the declared field, such as `from`, `exactVersion`, `branch` or `revision`. The literal value appears in `version_constraint`. Paired `minVersion` and `maxVersion` values produce a range such as `2.0.0 - 3.0.0`. The `raw` field contains the name and, when present, an `@` followed by the constraint.

## Meteor packages

In `package.js`, Deplens looks for top-level `Package.describe` and `Npm.depends` calls. A literal object such as `Npm.depends({chalk: "5.3.0"})` produces a direct runtime dependency named `chalk` with `version_constraint` of `5.3.0`, `raw` of `chalk@5.3.0`, and `source_group` of `Npm.depends`. Git and local specifications follow the same rules as `package.json`. Deplens skips computed maps and never runs the JavaScript.

## Kotlin scripts

In `*.main.kts`, Deplens reads literal Maven coordinates from `@file:DependsOn` annotations in the script header. For example, `@file:DependsOn("org.example:library:1.2.3")` yields a direct dependency with `name` of `org.example:library`, `version_constraint` of `1.2.3`, and `source_group` of `@file:DependsOn`. The `raw` field keeps the full coordinate. Version ranges stay intact. A suffix such as `@pom` sets `attributes.extension` to `pom`. Options, local paths and computed strings do not supply coordinates. Deplens never runs the script.

## Maven wrapper scripts

In `mvnw` and `mvnw.cmd`, Deplens reads the Apache Maven Wrapper startup banner in the first 40 lines of scripts that mention `maven-wrapper.properties`. For example, a banner ending in `version 3.3.4` identifies `org.apache.maven.wrapper:maven-wrapper` at version `3.3.4`. This direct build reference stores the banner in `raw` and uses `source_group` of `wrapper-script`. The Maven distribution version comes from the properties file. Deplens never runs the script.

## Maven wrapper downloads

In `.mvn/wrapper/maven-wrapper.properties`, `distributionUrl` identifies the
`org.apache.maven:apache-maven` binary ZIP. The optional `wrapperUrl` identifies
an Apache or Takari wrapper JAR. Deplens reads literal HTTP(S) Maven repository
paths and requires the version directory and filename to agree. Each direct build
reference records its property in `source_group` and the URL in `attributes.source_url`.
The scanner also recognizes Maven binary ZIPs on `archive.apache.org` when the
major directory, release directory and filename agree, as in
`/dist/maven/maven-3/3.9.3/binaries/apache-maven-3.9.3-bin.zip`.
The scanner never downloads the artifacts.

When `wrapperUrl` is absent or empty, a literal `wrapperVersion=3.3.4` declares
a direct build dependency on `org.apache.maven.wrapper:maven-wrapper`. Its
`raw` and `version` fields contain `3.3.4`, and `source_group` is `wrapperVersion`.
A nonempty `wrapperUrl` takes precedence even if its format is unsupported.

## Pipenv manifests

In a `Pipfile`, literal package names with string version constraints in
`[packages]` and `[dev-packages]` are direct registry references with runtime
and development scope, respectively. Deplens keeps the original name and
constraint, including `*` or `==`, without treating a declaration as a resolved
version.

Registry tables with a literal `version` also preserve comma-separated
`attributes.extras`, the named `attributes.index` and the unevaluated
`attributes.marker`. A `sys_platform = "== 'win32'"` field becomes the marker
`sys_platform == 'win32'`. Entries with Git, file, path or unsupported fields
and custom categories retain their raw entries and source groups. Custom
`toml` rules keep their existing behavior.

## Jenkins plugins

Deplens reads `plugins.txt` lists of `id:version` or `id:::https://…` entries
and `plugins.yaml` or `plugins.yml` lists under `plugins` with an `artifactId`.
Each plugin is a direct, generic build requirement in the `plugins` source group.
Literal selectors, including `latest` and `experimental`, populate `version_constraint`.
Quote YAML `source.version` values to preserve their spelling. A numeric value
keeps the name and marks extraction partial. HTTP and HTTPS sources populate
`attributes.source_url`. The scanner ignores text files with unrelated lines.

## asdf tools

In `.tool-versions`, each literal selector is a direct, generic build requirement
in the `tool-versions` source group. For example, `nodejs 22 20 system` yields
two references named `nodejs` with `version_constraint` values `22` and `20`.
The scanner preserves fallback order and leaves `version` empty. It ignores
comments and `system`. Local paths, Git refs and expressions are unsupported.

## Gleam lockfiles

In `manifest.toml`, Deplens looks for a `packages` array and a
`requirements` table. It reports Hex entries with a literal name, a numeric
release version and a 64-digit hexadecimal `outer_checksum`. The scanner
checks the checksum format only. It reports the locked `version` under
`packages` and leaves the direct or transitive relationship undetermined.
Git and local entries remain unresolved.

## mise tools

In `mise.lock`, Deplens reads the version and backend from each locked
entry under `tools`. For example, an entry for `gh` with backend
`aqua:cli/cli` and version `2.70.0` yields `cli/cli` with `version`
`2.70.0` and `attributes.backend` set to `aqua`. Supported backends are
`core`, `aqua`, `github`, `packslip` with a GitHub path, `go`, `npm` and
`cargo`. Entries without a supported backend or a literal dotted release
version remain unresolved.


Deplens reads the top-level `[tools]` table in `mise.toml`, `.mise.toml`,
environment files such as `mise.dev.toml` and `.mise.ci.toml`, and
`config.toml` directly inside a `mise` or `.mise` directory. It reports
each file separately without merging environments. Tools are direct build
dependencies. It keeps selectors such
as `22`, `v1.2.3` and `latest` in `version_constraint`. For `"npm:prettier" = "3"`,
the name is `prettier` and `attributes.backend` is `npm`. Unqualified tools
keep their declared names and use the generic package type. Deplens does
not resolve aliases or run mise.

A table such as `rust = { version = "1.90.0", profile = "minimal" }` or a
`[tools.rust]` section with that version produces the same selector as a
plain string. Its `raw` field reads `rust.version = "1.90.0"`. Tables with
`path`, `ref`, `url`, `prefix` or `source` overrides, arrays, templates and
`system` selectors are left unexpanded.

## Dart SDK requirements

A literal `environment.sdk` in `pubspec.yaml` declares a direct build dependency
named `dart` with package type `generic`. Deplens keeps exact, caret and
comparison constraints such as `>=3.0.0 <4.0.0` in `version_constraint` and
leaves `version` empty. An SDK requirement alone counts as dependency presence.
Package entries under `dependencies` and `dev_dependencies` keep their Pub type.

## GitLab CI components

GitLab CI detection also covers files named `.gitlab-<name>-ci.yml` or
`.gitlab-<name>-ci.yaml` and YAML fragments under `.gitlab-ci/`,
`.gitlab-ci.d/` and `gitlab-ci/`.

A top-level `include` entry with `project: team/ci` and a nonempty `file`
string or list produces a direct Git build dependency named `team/ci`
in `include.project`. A literal string `ref` supplies `version_constraint`
and `attributes.source_ref`. A dynamic ref leaves the version unresolved.
Deplens reads these declarations offline and does not fetch included files.

A top-level `include.component` such as `gitlab.example/team/ci/lint@1.2.3`
declares a direct Git build dependency named `team/ci` with package type
`generic`. The selector goes in `version_constraint` and `attributes.source_ref`.
The original address stays in `raw`. The component name is in
`attributes.component` and a literal host is in `attributes.host`.
The scanner accepts `$CI_SERVER_FQDN` and `${CI_SERVER_FQDN}` without resolving
the host. If a separate job fails YAML decoding, valid component includes
can still be reported with partial extraction and a diagnostic.

In `ci/` and `gitlab-ci-config/`, fallback rules require a valid component
before treating other YAML filenames as GitLab CI pipelines.

## Drone CI

In `.drone.yml` and `.drone.yaml`, Deplens reads Docker images from pipeline steps, services and clone jobs. It also reads older `pipeline`, `build` and `compose` definitions. Each YAML document is checked separately. For `image: redis:7` on the first step, the direct build dependency has `name` of `redis`, `version` of `7`, and `source_group` of `steps[0].image`. A digest appears in `attributes.digest`. Variable-based images remain unresolved.

## Woodpecker CI

Deplens reads `.woodpecker.yml`, `.woodpecker.yaml` and YAML files directly
inside `.woodpecker/`. It extracts Docker images from jobs in `steps`,
`services`, `clone` and the older `pipeline` section. These are direct build
dependencies. The `source_group` identifies the field, for example
`steps[0].image` or `services.db.image`. Tags stay in `version` and digests
in `attributes.digest`. A variable in an image produces a diagnostic and no
inferred package name or version.

## Podman Quadlet

Deplens reads the last `Image=` assignment in the matching `[Container]`,
`[Image]` or `[Volume]` section of a `.container`, `.image` or `.volume` file.
Volumes require `Driver=image`. The section and field form the `source_group`,
such as `Container.Image`. Literal Docker tags populate `version` and digests
populate `attributes.digest`.

A local unit name such as `cache.build` or `base.image` produces a generic
runtime dependency with path origin and `attributes.source_path`. Deplens
does not follow the link or infer an image from it. Dynamic and multiline
image values produce diagnostics.

## Devbox

In `devbox.json`, the `packages` list or object declares direct development dependencies.
A list entry such as `python@3.12` and an object entry such as `"python": {"version": "3.12"}`
both produce the name `python`, raw value `python@3.12` and version constraint `3.12`.
An empty or omitted version leaves the constraint unset. Literal `path:` and `github:` flake
selectors retain their full names including the output fragment. The path or Git source
before the fragment appears in `source_path` or `source_url`. No flakes or shell hooks run.

## Renovate presets

In `renovate.json` or `.renovaterc` files, the top-level `extends` array can declare Git repository presets.
The detector reads JSON with optional comments and trailing commas. In `.json5` files it also accepts single-quoted strings and unquoted ASCII identifier keys. Other JSON5 extensions are unsupported.
For `github>team/config:base#v1.2.3`, the name is `team/config`, with `platform=github`,
`preset=base` and `source_ref=v1.2.3`. A `//path` selector sets `source_path`.
GitLab subgroups are preserved. A `local>` selector keeps `platform=local` without assuming a host.
These are direct development references. Built-in presets, nested rules and shell commands are outside this detector.

## Dotnet global.json

In `global.json`, `sdk.version` selects the build toolchain. It produces a direct
`dotnet-sdk` reference with package type `generic`. Each `msbuild-sdks` entry
sets a NuGet package constraint. Its relationship is `inconclusive` because
a project might never request that SDK. Both use build scope and keep complete
three-part versions, including prerelease suffixes, in `version_constraint`.
The scanner does not resolve installed SDKs or apply roll-forward settings.

## Dotnet local tools

In a version 1 `dotnet-tools.json` manifest with a boolean `isRoot`, each entry
in `tools` names a direct NuGet development dependency. For example, an entry
named `Example.Tool` with version `1.0.0` yields `Example.Tool@1.0.0` and
`version_constraint` of `1.0.0`. Command aliases do not create extra packages.
Extraction requires a nonempty command list and a three-part version with an
optional prerelease suffix. Unsupported files in `.config` remain recognized
by path. Deplens never runs the commands.
