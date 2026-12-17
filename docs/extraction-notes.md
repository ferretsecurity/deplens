# Scan and extraction notes

Each file format has its own rules for what deplens reads, what it extracts, and where extraction stops.
Use these notes to check why a dependency reference is or is not in the scan output.

## Files and output

Scans skip named pipes, sockets, devices, and symlinks to these files before reading them or using them as project evidence. Symlinks to regular files keep their scan-relative paths, and broken matching symlinks retain read-failure diagnostics. Scans do not traverse symlink directories. CODEOWNERS policy inputs keep their separate rules and require a regular file, rejecting symlinks.

For the fields of `--json` output, including `lockfiles` and the exit status, see [JSON output](json-output.md).

## Project identities

`python-uv` and `dotnet-deps-json` report [project identities](dependency-reference.md#project-identities) separately from dependencies. These include versioned uv editable roots, virtual projects, explicit workspace entries and .NET project libraries. An editable root also appears as a path dependency when a resolved edge from another package uniquely selects it.

## Dockerfiles

deplens recognizes `Dockerfile`, `Dockerfile.*`, `Dockerfile_*`, `Dockerfile-*`, `*.Dockerfile`, `Containerfile`, and the same suffix variants for `Containerfile` in any directory, regardless of case. It skips `.dockerignore` sidecars.

In Dockerfiles, deplens extracts base images, external `COPY --from` images, and literal packages from `RUN apt install`, `apt-get install`, `apk add`, and `pip install`, including `python -m pip install`. It also extracts registry packages from `npm install`, `npx`, and Corepack `prepare`, `use`, and `install` commands. Unresolved npm arguments and unsupported npm options or specifiers produce `dependency-extraction-incomplete` warnings. It reads shell commands and JSON argument arrays without running them. Package pins appear in `version_constraint`. Heredoc data is ignored. An unknown option or a shell expansion with ambiguous arguments ends extraction for that command.

## Docker Compose

The `docker-compose` analyzer extracts service images from modern `services` mappings regardless of the obsolete `version` value. Unversioned format 1 files also support top-level service mappings with an `image` field. Top-level Compose metadata and `x-*` extensions are excluded from this fallback. See [Compose service images](dependency-reference.md#compose-service-images) for source groups and extraction limits.

## JavaScript

The pnpm lockfile analyzer reads root importer declarations, older top-level declarations, and the `packages` store.
It reads lockfile schema v5 `/name/version`, v6 `/name@version`, and v9 and v13 `name@version` keys, and keeps scoped names intact.
In v5 and v6 it also normalizes registry-qualified keys using their matching package-store name and exact version.
Importer references retain the explicit registry host.
Deduplicated store references retain it when all keys agree.
It separates selected versions from peer context, normalizes npm alias target names while keeping declared names, and records `link:` and `file:` resolutions as local paths.
A `workspace:` declaration resolved through `link:` has workspace origin.
Matching store entries are omitted by normalized name and version, while separate importer declarations stay visible.
See [pnpm lockfile attributes](dependency-reference.md#pnpm-lockfile-attributes).

For pnpm v13, deplens reads direct dependencies from `projects["."]` and resolves catalog entries from `settings.catalogs`. It uses named workspace projects to resolve local links. A lockfile can contain a v9 document for pnpm itself and a v13 document for the application. deplens reads both.

The `js-bun-lock` analyzer extracts package tuples from Bun text lockfiles with an explicit `lockfileVersion` from 0 through 3. It reads names and selected versions from the first tuple value, including scoped names and nested package keys. Workspace and tarball references retain their locator in the version field. Root workspace declarations supply source groups. Binary `bun.lockb` files are matched by a detector without an analyzer; see [Analysis states](json-output.md#analysis-states).

deplens reports npm `overrides` in the `package.json` that declares them. Each override has source group `overrides` and relationship `inconclusive`. npm applies these constraints when that manifest is the install project root. An override alone does not install a package or trigger a missing-lockfile finding. Lockfiles report resolved versions separately. For nested or version-qualified selectors, the `override_path` attribute stores the selector chain as a JSON array string. A `$name` replacement keeps the referenced dependency name in `spec_reference`.

JavaScript `package.json` references using `catalog:` resolve through the owning pnpm workspace's `pnpm-workspace.yaml` or `pnpm-workspace.yml`, the owning Yarn project's `.yarnrc.yml`, or the Bun project's root `package.json`. Catalog resolution, candidate lockfile mapping, and checks share the workspace membership rules, and nested project boundaries limit which configuration owns a manifest. A matching exclusion takes precedence over an inclusion regardless of order. Resolution runs even when policy checks are disabled. The scan emits only referenced catalog entries. The `js-pnpm-workspace` and `js-yarnrc` detectors have no analyzer, so these sources do not report catalog definitions as dependencies.

Resolved references keep the original `raw` declaration and add the catalog target's origin, version constraint, and VERS where supported. Their attributes include `catalog_name`, `catalog_source`, and `catalog_specifier`. Catalog path targets remain relative to the catalog configuration. Missing, ambiguous, malformed, or unsupported targets preserve the reference and produce partial extraction with a diagnostic. Bun requires a `workspaces` field. It uses `workspaces.catalog` and `workspaces.catalogs` when either is present, and otherwise reads the top-level catalog fields. Root overrides can also use these catalogs. Bun and pnpm treat `catalog:` and `catalog:default` as aliases. Yarn uses `catalog:` for `catalog` and `catalog:default` for the separate `catalogs.default` table.

For npm v2 and v3 lockfiles, `package-lock.json` and `npm-shrinkwrap.json` entries with an explicit package name use that name as the package identity. When it differs from the installation name, `raw` and `attributes.declared_name` preserve the installation alias. For v2 and v3 npm lockfiles, installed entries with `link: true` use the name and version from their `resolved` target in the same `packages` map. Missing targets retain the installed entry's fields. For an unnamed target, an in-scope, regular `package.json` read by the scan can supply the name when its exact version equals the lock version. Otherwise the install name is retained. Differing target names use the existing alias convention in `raw` and `attributes.declared_name`.

The npm v1 dependency tree extracts exact registry aliases as the target name and selected version. The original alias entry is preserved in `raw`, and `attributes.declared_name` records a differing install name.

The `js-npm-shrinkwrap` analyzer supports legacy `npm-shrinkwrap.json` files without `lockfileVersion`, as well as versions 1, 2, and 3. It also supports Meteor versions 4 and 5 for `npm-shrinkwrap.json` files inside a `.npm` directory with a nested `dependencies` tree and no `packages` map. Legacy files, v1 lockfiles, and these Meteor files include transitive dependencies from that tree, deduplicated by name and version. The `js-npm-lock` analyzer supports explicit versions 1, 2, and 3.

The npm v2 and v3 lockfile analyzers also extract non-root local package records outside `node_modules`. A record qualifies when it has an explicit `name` and is not the target of an installed link. This includes records marked `extraneous`. These references preserve recorded versions and have no root dependency group. They are lockfile evidence, not proof of installation or direct dependency status. Unnamed directory keys and root identity are excluded.

The `js-yarn` analyzer reads Classic numeric header versions 0 and 1, including zero-padded values, and Berry `__metadata.version` schemas 1 through 10. The numbers are lockfile schemas, not Yarn release versions. Other explicit versions produce an `unsupported-lockfile-version` warning. Recoverable references remain `present` with `partial` extraction; without references, presence is `unknown` and extraction is `unsupported`. Missing or null Berry versions retain their existing behavior. See [Yarn lockfile versions](dependency-reference.md#yarn-lockfile-versions) for upstream evidence and compatibility exceptions.

## Maven

The `java` analyzer reads `pom.xml` and published `*.pom` files. It inventories dependencies, managed dependencies, build plugins, managed plugins, and reporting plugins at the project and profile level. It also reads dependencies declared inside build and managed plugins, and project build extensions. Direct dependencies can take their version from matching project or profile dependency management. Directory scans include dependencies inherited from local parent POMs, record where each was declared, and apply local dependency management and inherited properties.

Maven `pom.xml` extraction includes root and profile `dependencies` and `dependencyManagement` sections. Profile source groups include the profile ID, such as `profiles.benchmark.dependencies`. Profile references carry `profile` and `conditional` attributes, plus activation XML when declared. deplens records every profile without deciding which profiles are active. Profile properties override root properties only within that profile. See [Maven profile references](dependency-reference.md#maven-profiles) for the attribute format.

POMs and their local parents also support Maven's built-in HTML 4 named entities, such as `&ndash;` and `&copy;`. Unknown entity references still produce a parse error.

## Gradle

Gradle Groovy and Kotlin builds retain literal `group:artifact` declarations, including dependencies whose versions come from a BOM. These references keep their configuration and scope, with no version or version constraint. deplens does not resolve BOM versions.

Rich `version { ... }` closures are not interpreted, including literal or dynamic `strictly`, `require`, `prefer`, and `reject` declarations. Known dependency coordinates remain in the result, and a warning marks extraction as partial. Strings inside these closures do not become dependency references.

Gradle build definitions preserve dependency constraints separately from direct declarations. References inside `dependencies { constraints { ... } }` have `relationship: "inconclusive"` and a `source_group` such as `constraints.implementation`. A constraint does not establish that the project uses the module. Scope comes from the original configuration, so `constraints.api` retains runtime scope. A matching direct declaration remains a separate reference.

Gradle build files resolve library uses such as `implementation(libs.google.android.material)` through the owning build's default `gradle/libs.versions.toml`. The build file reports the Maven reference with its configuration, scope, and requested version. Versionless entries stay versionless, including when the build imports a BOM. The catalog also reports the declaration. Missing or ambiguous aliases produce a `dependency-extraction-incomplete` warning.

Gradle version catalogs report each `[plugins]` alias as a build-scoped `generic` reference. The plugin ID is the name. A literal version or a shared `version.ref` supplies the requested constraint. The relationship is `inconclusive` because the catalog can contain unused aliases.

Gradle version catalogs retain rich version tables in `raw` and `attributes` and report partial extraction. Rich versions leave `version`, `version_constraint`, and `vers` unset because their semantics cannot be represented as one shared constraint. Version strings keep their existing constraint normalization.

deplens reads Maven names and exact versions from the component records in `gradle/verification-metadata.xml`. Each component contributes one reference across its artifacts and checksums. Trust rules apply only to verification configuration.

Gradle builds can have both a project lockfile (`gradle.lockfile`) and a buildscript lockfile (`buildscript-gradle.lockfile`). deplens extracts dependencies from both and lists each local lockfile on the build definition. It skips the `empty=` entry, which lists configurations with no locked dependencies.

## Python declarations

Python requirements distinguish registry packages, local paths, direct URLs, and Git references through `origin_kind`. Local paths and bare URLs do not invent package names or version constraints. Editable installs retain `attributes.editable: "true"`. Unsupported requirement syntax remains in `raw` with a warning and partial extraction.

The built-in `python-pyproject` detector reads static project, optional, build-system, dependency-group, and Poetry dependencies.

Poetry dependencies are read from `[tool.poetry.dependencies]`, `[tool.poetry.group.<name>.dependencies]`, and the legacy `[tool.poetry.dev-dependencies]` table. The `python` key in these tables describes the interpreter requirement and is excluded. Lists of alternative declarations, invalid names or constraints, and entries with malformed or conflicting sources retain their serialized `raw`. See [Poetry declarations](dependency-reference.md#poetry-declarations) for the output fields and the [legacy fixture](../testdata/python/pyproject-poetry-dev/pyproject.toml) for an example.

The detector also recognizes `project.dynamic` declarations for `dependencies` and `optional-dependencies`. Setuptools `tool.setuptools.dynamic` file declarations accept a path or a list of paths, including separate files for optional groups. Paths resolve from the manifest directory and must stay within the scan root. Referenced files must be regular files. Symlinks cannot escape the root.

These files support package names, extras, version constraints, environment markers, comments, and blank lines. Pip options, recursive includes, direct URLs, unsupported backend declarations, missing files, and malformed declarations produce diagnostics. Usable references remain in the result with partial extraction. If none can be extracted, the source reports unknown presence and failed extraction. See the [dynamic pyproject fixture](../testdata/python/pyproject-dynamic-files/pyproject.toml) for an example.

The `python-setup-py` detector reads literal dependency lists and extra dictionaries.
It recognizes module-level parenthesized imports such as `from setuptools import (find_packages, setup as declare)`, including names split across lines, and follows direct calls to the imported name.
An extra can also contain one quoted, single-line registry requirement such as `"sphinx"` or `"h2==3.*"`.
It also follows earlier module-level names for lists and extra dictionaries, including list names inside those dictionaries.
For inline `extras_require=dict(test=deps, docs=["sphinx"])`, it reads explicit keyword values when it can identify the built-in `dict`.
A positional mapping, unpacked arguments, or a potentially redefined constructor leave the mapping unresolved.
Other computed calls, comprehensions, and collections with ambiguous writes also remain unresolved, and unresolved expressions are reported even when literal extras are readable.
Literal references remain available, and unresolved keywords produce diagnostics and partial or failed extraction.
Empty literal declarations report absent presence and complete extraction.
deplens never executes Python, imports a package, or runs a build backend.

A module can build `extras_require` in steps. deplens reads an initial dictionary of literal lists and assignments to new string keys such as `extras["dev"] = extras["test"] + ["ruff"]`. The setup call can also be the first statement inside a module-level `if __name__ == "__main__":` guard. It also recognizes a fresh empty list followed by a loop whose only statement extends that list with each value in the dictionary. Assigning the list to a new extra immediately before setup adds no new requirements. Overwrites, ambiguous mutations, and other loop bodies leave the updated mapping unresolved.

For Python `setup.cfg`, deplens extracts `install_requires`, `setup_requires`, and all `options.extras_require` entries. It supports inline semicolon-separated lists and indented continuation lines, including an initial inline requirement. Multiline requirements retain PEP 508 environment markers. Supported requirements include normalized names, version constraints, and extras while keeping the original requirement text. Commas stay inside version constraints. Use multiline values for environment markers, following [setuptools configuration syntax](https://setuptools.pypa.io/en/latest/userguide/declarative_config.html#specifying-values). `file:` directives and interpolation are not expanded, and comma-separated package lists are not supported.

Python requirements scans separate pip options from version constraints and resolve local `-r` includes, including lines with trailing comments. Repeated `--hash` values are preserved in the comma-separated `hashes` attribute. Editable requirements retain `editable: "true"`; Git, URL, and local path requirements retain their origin and source attributes. Named direct references in `pyproject.toml` also retain their source rather than becoming version constraints. Declarations that cannot be normalized remain available in `raw` without a guessed name or version constraint. Requirements files can be UTF-8 or UTF-16 with a byte order mark in either byte order, including files loaded through `-r` directives.

The `python-compiled-requirements-lock` fallback scans `.lock` files after
the other built-in detectors and all extension rules. It requires supported
pip syntax throughout the file and a registry pin with a pip-compile or
`uv pip compile` header, or a pin carrying a pip SHA-256 hash. The source
uses the existing pip requirements parser.
The [`require-compiled-lock`](analyzer-types.md#py-requirements) key enables this check.

## Go

The `go-mod` analyzer records matching module or local directory replacements on the declared requirement.

The `go-sum` analyzer emits one Go reference per distinct module path and version. Archive and `/go.mod` checksum records collapse into the same reference, including versions with only a `/go.mod` record. Module path suffixes and distinct versions remain intact. These references provide integrity evidence, not the selected build list.

## Ruby

`ruby-gemfile-lock` extracts resolved gems from both `Gemfile.lock` and `Gemfile.next.lock`. Each lockfile is reported at its own path. The analyzer records a platform suffix separately from the gem version and retains the full spec in `raw`.

## Snapcraft

The `snapcraft` analyzer reads literal Debian packages in each named part of `snapcraft.yaml`. The source group records the full field path. Entries in `build-packages` have build scope and entries in `stage-packages` have runtime scope. Conditional entries produce a `dependency-extraction-incomplete` warning.

## Helm

`helm-chart` reads inline dependencies in `Chart.yaml`. For API v1 charts, it
reads dependencies from a sibling `requirements.yaml` within the scan root.
A chart with a name, version, and a sibling dependency list also supports an
omitted `apiVersion`. Legacy dependencies appear once on `Chart.yaml`.
The sibling remains an Ansible source when it also declares `roles` or
`collections`. API v2 charts keep their inline dependencies.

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

## Haskell

The `haskell-stack-lock` analyzer extracts resolved Hackage versions from plain package coordinates and coordinates with a SHA-256 digest and size in `stack.yaml.lock`. See [Stack lockfile packages](dependency-reference.md#stack-lockfile-packages) for the output fields.

## Julia

The `julia-manifest` analyzer extracts package names, optional selected versions, and UUIDs from legacy `[[Package]]` and modern `[[deps.Package]]` records. Scalar manifest metadata, ordinary tables, and array records without a package UUID do not produce dependency references. It does not infer origin, scope, or direct versus transitive relationships.

## Databricks

`databricks.bundle.task.python` finds a bundle by its content, `resources.jobs.*.tasks`, whatever the file name or directory.
A YAML file that does not parse is reported as a failed source only when it contains the keys `resources:`, `jobs:`, and `tasks:`. Other YAML files that do not parse, such as Helm templates, are not reported.

## Build and CI files

GitHub Actions workflows in `.github/workflows/*.yml` and `*.yaml` report step actions, reusable workflows, and Docker images declared in steps, job containers, and services. Job and service image references identify the declaring field and preserve the image tag and digest when present. Images that depend on expressions produce a diagnostic.

deplens reports external Go packages installed by literal `go install` commands in tab-prefixed recipes in `Makefile`, `makefile`, `GNUmakefile`, and `*.mk` files. It also checks GitLab CI's `script`, `before_script`, and `after_script` commands. Each direct build dependency preserves the package path and any literal version or query, including `latest`. deplens reads each file independently and skips local paths and computed package arguments.

GitLab CI files are files named `.gitlab-ci.yml`, `.gitlab-ci.yaml`, `*.gitlab-ci.yml`, or `*.gitlab-ci.yaml`, and YAML files under `.gitlab/`. The name patterns include suffixed names such as `gitlab-ci-windows.yml`. These files report job and hidden-template images, `default` images and services, and legacy top-level images and services. Images accept a string or a mapping with `name`; service lists accept both forms. Each reference identifies its declaring field and preserves tags and digests. Unresolved variables and unsupported image declarations produce diagnostics, while usable literal images remain in the result.

GitLab files are scanned independently, including local configuration fragments at these paths. deplens does not fetch includes, expand variables or matrices, evaluate `extends`, or compute the effective pipeline. Custom include locations outside these patterns require a custom rule using `analyzer.type: gitlab-ci`. In job and template scripts, deplens reports literal PyPI requirements from `pip install`, `pip3 install`, and `python -m pip install` as direct build dependencies. This includes `before_script` and `after_script` in jobs, defaults, and the legacy top-level fields. Each reference identifies its script field or array entry. The scanner skips computed package names and does not follow requirement files or commands inside other scripts.

Workflow and composite action steps report literal `./` action paths. Workflow jobs also report local reusable workflows directly under `./.github/workflows/`. External GitHub references preserve the repository, any subpath, and the exact ref.

CI job commands in GitLab, Travis, and GitHub Actions report npm registry packages from `npm install` (also `i` and `add`), `npx`, and `corepack prepare`, `use`, and `install`. Travis selects lifecycle commands and `jobs.include` or `matrix.include` entries in `.travis.yml` and `.travis.yaml`. GitHub selects workflow and composite-action `run` steps. References preserve package specifiers, npm alias targets, version constraints, and the declaring script field or array entry, and use direct build scope. For example, `npm install -g eslint@"<9.0"` reports `eslint` with constraint `<9.0`; `corepack prepare pnpm@8.15.9 --activate` reports `pnpm` with constraint `8.15.9`.

Extraction is static. deplens does not execute commands, resolve variables, follow other scripts, or infer packages from `npm ci` and package-free `npm install`. Nonliteral arguments, unknown options, unsupported package specifiers, and shell syntax errors produce `dependency-extraction-incomplete` warnings. Literal packages already extracted remain available. GitHub supports the default shell and explicit `sh` or `bash`; other shell declarations produce diagnostics for npm commands. Versions remain constraints rather than resolved versions. Bare `npx` executables are treated as npm package names without looking up a package's binary aliases.
