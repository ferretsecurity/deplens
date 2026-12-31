# Dependency reference

In `deplens --json` output, each dependency of a source is an object in the `dependencies` array.
The fields below are those of JSON schema version 1.
For what each file format puts in these fields, see the format pages listed in the [docs index](README.md#check-what-deplens-reads-from-your-files).

## Examples

An npm declaration in `package.json`:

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

A GitHub action in a workflow, with Git details in `attributes`:

```json
{
  "package_type": "github",
  "raw": "actions/checkout@v4",
  "name": "actions/checkout",
  "version_constraint": "v4",
  "source_group": "jobs.build.steps",
  "origin_kind": "git",
  "relationship": "direct",
  "scope": "runtime",
  "attributes": {
    "source_ref": "v4",
    "source_url": "https://github.com/actions/checkout"
  }
}
```

## Fields

Only `raw` is always present.
deplens leaves out every other field when the file does not give enough information.
A missing field means unknown or not applicable.
It does not mean an empty value or a default.

`resolution_markers` is an array of strings, and `attributes` is an object of strings.
All other fields are strings.

| Field | Meaning | Values |
| --- | --- | --- |
| `package_type` | The ecosystem or coordinate type. | Usually a Package URL type, such as `npm`, `pypi`, or `maven`. See [Package types](#package-types). |
| `raw` | The dependency as the file writes it, or as deplens puts it together. For display and tracing. | Free text with no common grammar. Use the other fields instead of parsing it. |
| `name` | The package name or coordinate, in the ecosystem's own form. | Free text, such as `react`, `github.com/gin-gonic/gin`, or `org.example:library`. |
| `version` | The selected version or revision, usually from a lockfile. | Free text. An exact declaration goes in `version_constraint`. Exception: a `go.mod` requirement goes here. See [go.mod](formats/go.md#gomod). |
| `resolution_markers` | The environment conditions of a `uv.lock` package entry. | The `resolution-markers` list, in file order. Missing for an empty list. |
| `version_constraint` | The version requirement that the file declares, including an exact version. | Ecosystem syntax, such as `^19.0.0`, `>=2`, or `[1.0,2.0)`. |
| `vers` | `version_constraint` in VERS form. | A `vers:` URI. See [VERS normalization](#vers-normalization). |
| `source_group` | The section or group of the file that holds the dependency. | Depends on the file, such as `dependencies`, `devDependencies`, or `project.optional-dependencies.dev`. |
| `origin_kind` | Where the dependency comes from. | `registry`, `git`, `path`, `url`, or `workspace`. See [Origin kind](#origin-kind). |
| `relationship` | How the dependency relates to the scanned project. | `direct`, `transitive`, or `inconclusive`. See [Relationship](#relationship). |
| `scope` | What the dependency is for. | `runtime`, `development`, `test`, `build`, or `optional`. See [Scope](#scope). |
| `attributes` | Other facts of the ecosystem or the file. | An object of strings. See [Attributes](#attributes). |

A dependency can have both `version` and `version_constraint`.
For example, a lockfile can record that `^1.5.0` selected `1.5.2`.

[Python interpreter requirements](formats/python.md#pyprojecttoml) use `name: "python"`, `package_type: "generic"`, and `version_constraint`.
The scope is `runtime` for `pyproject.toml` and `build` for `.python-version`.

### Tool version files

deplens reads one numeric selector from `.node-version`, `.nvmrc`, `.ruby-version`, `.bun-version`, `.terraform-version`, or `.bazelversion`.
It ignores blank lines and lines that start with `#`.
It skips files with aliases, expressions, or multiple selectors.

Each file supplies a direct build dependency with package type `generic` and the file name as `source_group`.
The `raw` field keeps the selector.
The `version_constraint` field omits the `ruby-` prefix for Ruby or the `v` prefix for other tools.
For example, `20` and `20.1` leave the patch version open, while `v22.4.0` pins `22.4.0`.
The file declares a requirement, so deplens leaves `version` unset.

For Rust, deplens reads `toolchain.channel` from `rust-toolchain.toml` or `rust-toolchain`.
The extensionless file also accepts a single plain-text selector.
Selectors include releases such as `1.90` and `1.90.0`, and the channels `stable`, `beta`, and `nightly`.
A channel can include a date, as in `nightly-2025-02-01`.
deplens skips local toolchain paths and reports the selector as a build requirement for `rust`.

### asdf and mise tools

In `.tool-versions`, deplens reports each literal selector as a separate `version_constraint`, including fallbacks in file order.
It skips comments and `system`.
The `source_group` is `tool-versions`.

In `mise.toml`, `.mise.toml`, and environment files such as `mise.dev.toml`, deplens reads strings and table `version` fields under `[tools]`.
It also reads `config.toml` directly inside `mise` or `.mise` directories.
It skips arrays, templates, `system`, and tables with `path`, `ref`, `url`, `prefix`, or `source`.
For `"pipx:ruff" = { version = "0.12.1" }`, the name is `ruff`, the package type is `pypi`, and `attributes.backend` is `pipx`.

A string in `[tool_alias]` can name the backend and package.
For example, if `myruff = "pipx:ruff"`, a version of `myruff` in `[tools]` gives a PyPI dependency on `ruff`.
The alias stays in `attributes.declared_name`.

Both tools declare direct build dependencies.
For mise, the `source_group` is `tools`.
Configuration files supply `version_constraint`.
In `mise.lock`, deplens uses the backend name instead of the alias and reports the resolved `version`.

### Gleam lockfiles

In `manifest.toml`, deplens looks for a `packages` array and a `[requirements]` table.
It reports the name and locked `version` of each Hex package with a 64-digit hexadecimal `outer_checksum`.
The `source_group` is `packages`, and the relationship is inconclusive.

## Project identities

A source can also have a `projects` array next to `dependencies`.
Each entry is a local project of the scanned repository, with its name and version.
A source without projects has no `projects` array.

For example, a `uv.lock` whose only project is an editable root gives:

```json
{
  "analysis": { "presence": "absent", "extraction": "complete" },
  "projects": [
    { "name": "instructor", "version": "1.18.0", "kind": "editable", "path": "." }
  ]
}
```

| File | `kind` | Entries |
| --- | --- | --- |
| `uv.lock` | `editable`, `virtual`, or `workspace` | An editable root at `.` or `./`, a virtual project, or an entry with `workspace = true`. Editable and virtual entries keep their `path`. |
| `*.deps.json` | `project` | Each `libraries` entry with `type: "project"`, a name, and a version. This includes the application and the local projects that it uses. The file does not say which one is the root. |

Projects do not count as dependencies and do not change the presence.
Human output shows each one as `project: name@version`.

## Package types

`package_type` uses the Package URL types where possible.
The built-in rules use these values:

```plaintext
apk, cargo, cocoapods, composer, conan, conda, cpan, cran, deb, docker, gem, generic,
github, golang, hackage, hex, julia, luarocks, maven, npm, nuget, opam, pub,
pypi, swift, vcpkg
```

`generic` means that no more specific type fits.
A missing `package_type` means that deplens could not set one, not `generic`.

Custom rules can use other values.
deplens also knows these Package URL types:

```plaintext
alpm, bazel, bitbucket, bitnami, chrome-extension, huggingface,
mlflow, oci, otp, qpkg, rpm, swid, vscode-extension, yocto
```

deplens keeps an unknown value and gives a warning.
Treat `package_type` as an open string, not a fixed list.

## VERS normalization

deplens writes `vers` from `version_constraint`, never from `version`.
It does this for these package types:

```plaintext
cargo, gem, golang, maven, npm, pypi
```

`vers` is missing when the package type is not in the list, the constraint is empty or has a variable, or deplens cannot parse the constraint.
`version_constraint` always keeps the original syntax.

Some conversions:

| Package type | `version_constraint` | `vers` |
| --- | --- | --- |
| `golang` | `^1.2.0` | `vers:go/^1.2.0` |
| `maven` | `1.2.3` | `vers:maven/1.2.3` |
| `maven` | `[1.2.3]` | `vers:maven/1.2.3` |
| `maven` | `[1.2.3,)` | `vers:maven/>=1.2.3` |
| `npm` | `10` | `vers:npm/>=10.0.0\|<11.0.0` |
| `npm` | `6.19` | `vers:npm/>=6.19.0\|<6.20.0` |
| `npm` | `6.19.0` | `vers:npm/6.19.0` |
| `pypi` | `==1.2.3` | `vers:pypi/1.2.3` |
| `pypi` | `==1.2.*` | `vers:pypi/>=1.2.dev0\|<1.3.dev0` |
| `cargo` | `>=1.0,<2.0` | `vers:cargo/>=1.0.0\|<2.0.0-0` |

For npm, a partial version such as `6.19` allows stable releases such as `6.19.1`.
If a union combines a partial version with an explicit prerelease, deplens omits `vers`.

For Maven dependencies, deplens treats a bare version as exact in `vers`.
Maven treats a bare version in `pom.xml` as a preference, so it can select a different version.

Go uses the `vers:go/` scheme with `package_type: "golang"`.
In Cargo, `-0` on an upper bound leaves out prereleases.

## Classification fields

### Origin kind

- `registry`: from a package or artifact registry.
- `git`: from a Git repository.
- `path`: from a local path.
- `url`: from a URL that is not a registry or a Git repository.
- `workspace`: from another member of the same workspace.

`package_type` names an ecosystem, not an origin.
For example, a Python local path has `package_type: "pypi"` and `origin_kind: "path"`.
A missing `origin_kind` does not mean `registry`.
Some analyzers put an import alias or a workspace reference in `name`, so a name alone does not mean a registry package.

### Relationship

- `direct`: the project or the file declares the dependency.
- `transitive`: another dependency brings it in.
- `inconclusive`: the file lists the dependency, but does not say whether it is direct or transitive.

A missing `relationship` means that deplens did not classify the dependency.
`inconclusive` means that deplens classified it and the file did not give enough information.

### Scope

- `runtime`: for normal use, or the default dependency group.
- `development`: for development tools or development-only code.
- `test`: for tests.
- `build`: to build, package, or generate the project.
- `optional`: only with an optional feature or dependency group.

`scope` maps the groups of each file to these values.
`source_group` keeps the original group.
When a file has more detailed scopes, deplens uses the closest value, and can keep the detail in `source_group` or `attributes`.

In Dockerfiles, deplens reports the image in a literal `# syntax=` directive with `scope` set to `build` and `source_group` set to `syntax`.
If an instruction fails to parse, deplens keeps the frontend image and marks extraction as `partial`.

For `RUN` instructions, deplens reads package installs after plain `sudo`, `env`, `eatmydata`, and `chronic`.
It accepts literal assignments after `env` and grouped Bash and ash options such as `-euo pipefail -c`.
For `apt install jq=$V`, deplens keeps `jq=$V` in `raw` and reports `jq` without a version.
For `apt install 'curl=7.*'`, it records `=7.*` in `version_constraint`.

## Attributes

`attributes` holds facts that not all ecosystems share.
The list of keys is open, so expect keys that are not listed here.
All values are strings, also numbers, Booleans, and lists.

These keys have the same meaning in all ecosystems:

| Attribute | Meaning |
| --- | --- |
| `source_url` | The registry, repository, or download URL. |
| `source_path` | The path in a repository, an archive, or a local source. |
| `component` | The component name in a GitLab CI component include. |
| `host` | The literal host of a GitLab CI component, with the port if present. deplens omits this field for `$CI_SERVER_FQDN` and `${CI_SERVER_FQDN}`. |
| `source_ref` | The branch, tag, revision, or other ref. |
| `source_ref_kind` | The kind of `source_ref`, such as `branch`, `tag`, `commit`, `revision`, or `ref`. |
| `source_requested_ref` | The requested branch, tag, or ref, when the lockfile also records the resolved revision. |
| `checksum` | The checksum, in the ecosystem's format. |
| `digest` | The content or image digest, with its algorithm when known. |
| `integrity` | The integrity value, in the ecosystem's format. |
| `declared_name` | The name in the declaration, when it differs from `name`. |
| `registry` | The registry, when `package_type` does not say enough. |

Other keys belong to one ecosystem, such as Python `extras` and `marker`, Docker `platform` and `stage`, Gradle `classifier` and `version_ref`, and identifiers such as `uuid`, `channel`, and `package_id`.
The format pages describe them.

### Bazel declarations

deplens reads each `MODULE.bazel` and `*.MODULE.bazel` file independently.
It does not run Starlark, follow includes, or resolve overrides.
A direct `bazel_dep` call sets `name` to the module name and `version_constraint` to the requested version.
The scope defaults to `build`.
A literal `dev_dependency = True` on the call or extension sets the scope to `development`.

For extensions, deplens uses direct assignments in the same file.
Reassigning the variable stops extraction through the previous binding.

| Declaration | Dependency fields |
| --- | --- |
| `rules_rust` crate specification | `crate.spec` reports a Cargo package and its version constraint. |
| `rules_oci` or `rules_img` image pull | `oci.pull` and `img.pull` report the image tag in `version` and the digest in `attributes.digest`. |
| `rules_jvm_external` Maven installation | `maven.install` preserves each literal artifact coordinate in `raw` and stores optional packaging and classifier in `attributes.type` and `attributes.classifier`. |

In `WORKSPACE`, `WORKSPACE.bazel`, and `.bzl` macros, deplens reads the same Maven coordinates from `maven_install` loaded from `@rules_jvm_external//:defs.bzl`.
For GitHub archives in `http_archive`, deplens records the repository as `owner/repository`, the URL in `attributes.source_url`, and the revision in `attributes.source_ref`.
In macros, the file must load `http_archive` by name from `@bazel_tools//tools/build_defs/repo:http.bzl`.
deplens reports declarations even when the macro never runs.

For `git_repository` and `new_git_repository`, load the rule by name from `@bazel_tools//tools/build_defs/repo:git.bzl` in a workspace or macro.
In a module, bind the rule with `use_repo_rule`.
deplens reads a literal GitHub HTTPS URL and either a tag or a 40-digit hexadecimal commit.
It stores the repository as `owner/repository`, the URL in `attributes.source_url`, and the pin in `attributes.source_ref`.
`attributes.source_ref_kind` identifies a `tag` or `commit`.
deplens skips branches and computed pins.

### .NET tools and SDKs

deplens reports three-part versions, including prerelease suffixes, in `version_constraint`.
The `source_group` field identifies the declaration.

| `source_group` | Dependency | `scope` |
| --- | --- | --- |
| `sdk.version` | The .NET SDK as `dotnet-sdk` with package type `generic`. | `build` |
| `msbuild-sdks` | A NuGet SDK constraint with `relationship: "inconclusive"`. | `build` |
| `Project.Sdk`, `Sdk`, `Import.Sdk`, `DotNetCliToolReference` | A direct NuGet dependency. `attributes.condition` records the build condition when present. | `build` |
| `tools` | The NuGet package name from `dotnet-tools.json`. | `development` |

### Conan recipe revisions

In `conanfile.txt` and `conanfile.py`, deplens separates the recipe revision from the version constraint.
For example, `lib/1.0@org/stable#abc123` sets `version_constraint` to `1.0` and `attributes.recipe_revision` to `abc123`.
`attributes.user` and `attributes.channel` keep `org` and `stable`.
Python class attributes can contain multiline lists and tuples of literal requirements.

### JavaScript replacements

For [JavaScript replacements](formats/javascript.md#overrides), `selector` keeps the original selector when it differs from the package name.
A Yarn patch stores its patch fragment in `patch` and an alias in `declared_name`.
A pinned esy Git resolution stores the manifest filename in `manifest`, the repository in `source_url`, and the commit in `source_ref`.

### Cloud Build, Woodpecker, and Drone images

deplens reports each literal image as a direct Docker dependency with `scope` set to `build`.
The `source_group` field identifies the image by its YAML path, such as `steps[0].name` in Cloud Build, `clone.git.image` in Woodpecker, or `build.image` in Drone.
For an image with both a tag and a digest, deplens keeps the tag in `version` and the digest in `attributes.digest`.

### Ansible and Puppet

Galaxy roles and collections use `roles`, `collections`, or `dependencies` as the `source_group`.
Puppet Forge modules use `mod`.
Both store registry constraints in `version_constraint`.
For explicit Ansible Git sources, `attributes.source_url` holds the repository URL without the `git+` prefix.
For SSH, deplens accepts `git@github.com:org/repo.git` and `ssh://git@github.com/org/repo.git`.
A revision sets `attributes.source_ref` and sets `attributes.source_ref_kind` to `revision`.

### Flux and Rancher

Flux Git repositories store the URL in `attributes.source_url` and selectors in `git_branch`, `git_tag`, `git_commit`, `git_name`, or `git_semver`.
Flux resource references use `origin_kind: "workspace"` with `resource_kind` and an optional `namespace`.
Flux charts record the Helm repository in `repository_name`.
Rancher charts use `source_url` for the repository or `origin_kind: "url"` for a direct chart URL.

### Kustomize and Ansible images

Kustomize uses `newName` when present and otherwise keeps `name`.
The `newTag` and `digest` values set `version` and `attributes.digest`.
The `source_group` identifies the entry, such as `images[0]`.
Ansible task images use the module field path, such as `tasks[0].docker_container.image`.

### Kubernetes and Skaffold images

For [Kubernetes workloads](formats/containers-and-ci.md#kubernetes-workload-images), `source_group` identifies the image field, including list indexes and enclosing manifest fields.
For example, `spec.template.spec.initContainers[0].image` identifies the first init container.
The tag goes in `version` and the digest goes in `attributes.digest`.

For [Skaffold inputs](formats/containers-and-ci.md#skaffold-images), `origin_kind` is `workspace` when the image matches a local build artifact.
The `scope` distinguishes build, test, and runtime uses of the same image.

## Dart, Flutter, and Unity build requirements

deplens reports these tools as direct build dependencies.
It keeps the constraint in `version_constraint` and the field name in `source_group`.

| File | Field | Dependency | Accepted values |
| --- | --- | --- | --- |
| `pubspec.yaml` | `environment.sdk` | `dart` | An exact version, a caret constraint, or a comparison such as `>=3.0.0 <4.0.0`. |
| `.fvmrc` | `flutter` | `flutter/flutter` | A three-part version or a channel (`stable`, `beta`, `dev`, or `master`). |
| `.fvm/fvm_config.json` | `flutterSdkVersion` | `flutter/flutter` | The same values as `.fvmrc`. |
| `ProjectSettings/ProjectVersion.txt` | `m_EditorVersion` | `unity-editor` | An editor version such as `2022.3.11f1`. |

A Dart requirement alone counts as a dependency in a pubspec.
For a hosted or Git package, deplens keeps the sibling `version` in `version_constraint`.
For a Git package, it also records `git.tag_pattern` in `attributes.tag_pattern`.
When FVM sets `flutterUrl`, deplens records the Git URL in `attributes.source_url`.
For a GitHub URL, the owner and repository replace `flutter/flutter` in `name`.
deplens skips Flutter flavor overrides and leaves channels unresolved.
For Unity, deplens records `attributes.revision` when `m_EditorVersionWithRevision` repeats the editor version followed by 12 lowercase hexadecimal digits in parentheses.

## Package names and version constraints

In `meson.build`, deplens reads a dependency name from a top-level string assignment such as `pkg = 'zlib'` before `dependency(pkg)`.
In `Package.swift`, `from:` and `exact:` can refer to a literal constant such as `let release: Version = "1.2.3"` at the start of the file after imports.
If deplens cannot resolve the name or version, it reports incomplete extraction.

In `pubspec.yaml`, an empty dependency entry or a declaration with only a `version` uses the default registry.
In a Cabal `build-depends` field, a version set such as `^>= {1.2, 1.3}` stays together in one `version_constraint`.

## XcodeGen Swift packages

In `project.yml` or `project.yaml`, deplens looks for a project name, a `targets` map, and a `packages` map.
Each package key names a direct Swift dependency.
deplens stores local paths in `attributes.source_path` and Git URLs in `attributes.source_url`.

For remote packages, `attributes.requirement` identifies the field, such as `exactVersion`, `branch`, or `revision`.
The value appears in `version_constraint`.
For paired `minVersion` and `maxVersion` fields, deplens sets `attributes.requirement` to `range` and joins the bounds as in `2.0.0 - 3.0.0`.

## Dev Containers

In `devcontainer.json` and `.devcontainer.json`, deplens reads the top-level `image` and enabled registry entries in `features`.
It accepts comments and trailing commas.
These direct development dependencies use package type `docker`.
The tag appears in `version` and the digest in `attributes.digest`.
Dynamic images and local feature paths produce diagnostics.

For Node.js, Python, Go, and Ruby features under `ghcr.io/devcontainers/features/`, an explicit `version` can add a separate `generic` dependency.
Its `version_constraint` holds a numeric version or `latest`. Node.js also accepts `lts`.
The feature tag only sets the version of the feature itself.

## Devbox

In `devbox.json`, deplens reads direct development dependencies from the `packages` list or object.
The list entry `python@3.12` and the object entry `"python": {"version": "3.12"}` both produce `python` with `version_constraint` set to `3.12`.
An empty or omitted object version leaves the constraint unset.
Literal `path:` and `github:` flake selectors keep the output fragment in `name`.
The source before the fragment appears in `attributes.source_path` or `attributes.source_url`.
deplens runs no flakes or shell hooks.

## Podman Quadlet

deplens reads the last `Image=` assignment in the matching `[Container]`, `[Image]`, or `[Volume]` section.
Volumes require `Driver=image`. The section and field form the `source_group`, for example `Container.Image`.
Tags appear in `version` and digests in `attributes.digest`.
Dynamic and multiline images produce diagnostics.

A local unit such as `cache.build` or `base.image` produces a generic runtime dependency with path origin and `attributes.source_path`.
deplens does not follow the link or infer an image from it.

## Babashka tasks

In `bb.edn`, deplens gives top-level `:deps` the `runtime` scope.
For a task named `check`, it reports `:extra-deps` with `source_group` set to `tasks.check.extra-deps` and `scope` set to `build`.
It skips task bodies.

## Maven tasks in Ant builds

In `build.xml`, deplens reads tasks in the `antlib:org.apache.maven.artifact.ant` namespace directly under the project or a target.
It reports each `dependency` under `pom` or `dependencies` as `direct`.
For entries under `pom` in `dependencyManagement`, it sets `source_group` to `dependencyManagement` and `relationship` to `inconclusive`.

The group and artifact IDs must be literals.
For a version like `${codec.version}`, deplens uses a unique top-level property with a literal value and keeps the expression in `raw`.
For example, a value of `2.4.0` gives a `version_constraint` of `[2.4.0]`.
deplens does not run targets or load external properties.

## CI tools and Renovate presets

| Input | Dependency fields |
| --- | --- |
| Travis CI `node_js` | `name` is `node`. The `raw` field keeps the selector text, including trailing zeros. The `version_constraint` field drops the leading `v` on numeric versions. |
| Jenkins plugin | `name` holds the plugin ID. A literal string selector sets `version_constraint`. A download URL sets `origin_kind` to `url`. deplens omits URLs with embedded credentials from both `raw` and `attributes.source_url`. Other URLs appear in both fields. |
| Buildkite plugin | `name` holds the GitHub repository, such as `buildkite-plugins/docker-buildkite-plugin` for `docker#v5.12.0`. The attributes include `alias`, `source_url`, and `source_ref`. The ref also sets `version_constraint`. |
| Renovate repository preset | `name` holds the repository. The `platform` attribute holds `github`, `gitlab`, or `local`. The optional `preset`, `source_path`, and `source_ref` attributes hold the parts after `:`, `//`, and `#`. |

## Pulumi projects

For inline YAML resources, `pulumi-project` reports the provider package in `name` and the resource type in `raw`.
For example, a resource named `pet` with type `random:RandomPet` has `name` set to `random` and `source_group` set to `resources.pet`.
For an explicit provider such as `pulumi:providers:aws`, the package is `aws`.
Only a literal string in `options.version` supplies `version`.

Deplens identifies projects that use other runtimes without running their code.
It skips separate package declarations, plugins, and function calls.

## Typst imports and includes

In `.typ` files, deplens reads literal paths and package names from lines that start with `#import` or `#include`.
It reports each reference as a direct build dependency with package type `generic`.
The `raw` field holds the text inside the quotes, and `source_group` identifies the directive.

- For `#import "@preview/example:1.2.3"`, deplens sets `name` to `preview/example` and `version` to `1.2.3`.
- For `#import "lib.typ"` and `#include "chapters/intro.typ"`, deplens sets `origin_kind` to `path` and stores the path in `attributes.source_path`.

deplens skips comments, raw examples and computed paths.
It does not resolve files or download packages.

## Use the fields

- The `schema_version` of the JSON document applies to the dependency object.
- A new value in an open field, or a new `attributes` key, does not change the object shape. Keep and accept values that you do not know.
- Compare and write policies on the normalized fields. Use `raw` for display and tracing.
- Do not guess a missing field. deplens did not have that fact for this dependency.

## Related topics

- [JSON output](json-output.md), for the source object and the analysis states
- [Lockfile version compatibility](lockfile-version-compatibility.md), for lockfile versions that deplens supports
