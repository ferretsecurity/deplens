# Scan and extraction notes

## Files and output

Scans skip named pipes, sockets, devices, and symlinks to these files before reading them or using them as project evidence. Symlinks to regular files keep their scan-relative paths, and broken matching symlinks retain read-failure diagnostics. Scans do not traverse symlink directories. CODEOWNERS policy inputs keep their separate rules and require a regular file, rejecting symlinks.

Use `--json` for machine-readable format. JSON output includes the detected sources, extracted dependency references, check runs, findings, and diagnostics. Findings do not change the successful exit status. See the [dependency reference specification](dependency-reference.md) for the dependency object fields, values, and omission rules.

JSON sources also include `lockfiles`, the paths of corresponding candidate lockfiles in the same scan. An empty array means no candidate was found for a supported manifest. `null` means no mapping was established. The mapping includes competing lockfiles and supported workspace relationships. It does not identify the package manager used by a build or prove that a shared lockfile resolves every member dependency.

## Dockerfiles

DepLens recognizes `Dockerfile`, `Dockerfile.*`, `Dockerfile_*`, `Dockerfile-*`, `*.Dockerfile`, `Containerfile`, and the same suffix variants for `Containerfile` in any directory, regardless of case. It skips `.dockerignore` sidecars.

In Dockerfiles, deplens extracts base images, external `COPY --from` images, and literal packages from `RUN apt install`, `apt-get install`, `apk add`, and `pip install`, including `python -m pip install`. It also extracts registry packages from `npm install`, `npx`, and Corepack `prepare`, `use`, and `install` commands. Unresolved npm arguments and unsupported npm options or specifiers produce partial extraction diagnostics. It reads shell commands and JSON argument arrays without running them. Package pins appear in `version_constraint`. Heredoc data is ignored. An unknown option or a shell expansion with ambiguous arguments ends extraction for that command.

## JavaScript

The pnpm lockfile analyzer reads root importer declarations, older top-level declarations, and the `packages` store. It separates selected versions from peer context, normalizes npm alias names, and records `link:` and `file:` resolutions as local paths. A `workspace:` declaration resolved through `link:` has workspace origin. Matching store entries are omitted by normalized name and version, while separate importer declarations stay visible. See [pnpm lockfile attributes](dependency-reference.md#pnpm-lockfile-attributes).

DepLens reports npm `overrides` in the `package.json` that declares them. Each override has source group `overrides` and relationship `inconclusive`. npm applies these constraints when that manifest is the install project root. An override alone does not install a package or trigger a missing-lockfile finding. Lockfiles report resolved versions separately. For nested or version-qualified selectors, the `override_path` attribute stores the selector chain as a JSON array string. A `$name` replacement keeps the referenced dependency name in `spec_reference`.

JavaScript `package.json` references using `catalog:` resolve through the owning pnpm workspace's `pnpm-workspace.yaml` or `pnpm-workspace.yml`, the owning Yarn project's `.yarnrc.yml`, or the Bun project's root `package.json`. Catalog resolution, candidate lockfile mapping, and checks share the workspace membership rules. A matching exclusion takes precedence over an inclusion regardless of order. Resolution runs even when policy checks are disabled. The scan emits only referenced catalog entries.

Resolved references keep the original `raw` declaration and add the catalog target's origin, version constraint, and VERS where supported. Their attributes include `catalog_name`, `catalog_source`, and `catalog_specifier`. Catalog path targets remain relative to the catalog configuration. Missing, ambiguous, malformed, or unsupported targets preserve the reference and produce partial extraction with a diagnostic. Bun requires a `workspaces` field. It uses `workspaces.catalog` and `workspaces.catalogs` when either is present, and otherwise reads the top-level catalog fields. Root overrides can also use these catalogs. Bun and pnpm treat `catalog:` and `catalog:default` as aliases. Yarn uses `catalog:` for `catalog` and `catalog:default` for the separate `catalogs.default` table.

For npm v2 and v3 lockfiles, `package-lock.json` and `npm-shrinkwrap.json` entries with an explicit package name use that name as the package identity. When it differs from the installation name, `raw` and `attributes.declared_name` preserve the installation alias.

## Maven

Maven `pom.xml` extraction includes root and profile `dependencies` and `dependencyManagement` sections. Profile source groups include the profile ID, such as `profiles.benchmark.dependencies`. Profile references carry `profile` and `conditional` attributes, plus activation XML when declared. Deplens records every profile without deciding which profiles are active. Profile properties override root properties only within that profile. See [Maven profile references](dependency-reference.md#maven-profiles) for the attribute format.

## Gradle

Gradle Groovy and Kotlin builds retain literal `group:artifact` declarations, including dependencies whose versions come from a BOM. These references keep their configuration and scope, with no version or version constraint. Deplens does not resolve BOM versions.

Rich `version { ... }` closures are not interpreted, including literal or dynamic `strictly`, `require`, `prefer`, and `reject` declarations. Known dependency coordinates remain in the result, and a warning marks extraction as partial. Strings inside these closures do not become dependency references.

Gradle build definitions preserve dependency constraints separately from direct declarations. References inside `dependencies { constraints { ... } }` have `relationship: "inconclusive"` and a `source_group` such as `constraints.implementation`. A constraint does not establish that the project uses the module. Scope comes from the original configuration, so `constraints.api` retains runtime scope. A matching direct declaration remains a separate reference.

Gradle build files resolve library uses such as `implementation(libs.google.android.material)` through the owning build's default `gradle/libs.versions.toml`. The build file reports the Maven reference with its configuration, scope, and requested version. Versionless entries stay versionless, including when the build imports a BOM. The catalog also reports the declaration. Missing or ambiguous aliases produce an extraction diagnostic.

Gradle version catalogs report each `[plugins]` alias as a build-scoped `generic` reference. The plugin ID is the name. A literal version or a shared `version.ref` supplies the requested constraint. The relationship is `inconclusive` because the catalog can contain unused aliases.

Gradle version catalogs retain rich version tables in `raw` and `attributes` and report partial extraction. Rich versions leave `version`, `version_constraint`, and `vers` unset because their semantics cannot be represented as one shared constraint. Simple version strings keep their existing constraint normalization.

## Python declarations

Python requirements distinguish registry packages, local paths, direct URLs, and Git references through `origin_kind`. Local paths and bare URLs do not invent package names or version constraints. Editable installs retain `attributes.editable: "true"`. Unsupported requirement syntax remains in `raw` with a warning and partial extraction.

The built-in `python-pyproject` detector reads static project, optional, build-system, dependency-group, and Poetry dependencies. It also recognizes `project.dynamic` declarations for `dependencies` and `optional-dependencies`. Setuptools `tool.setuptools.dynamic` file declarations accept a path or a list of paths, including separate files for optional groups. Paths resolve from the manifest directory and must stay within the scan root. Referenced files must be regular files. Symlinks cannot escape the root.

These files support package names, extras, version constraints, environment markers, comments, and blank lines. Pip options, recursive includes, direct URLs, unsupported backend declarations, missing files, and malformed declarations produce diagnostics. Usable references remain in the result with partial extraction. If none can be extracted, the source reports unknown presence and failed extraction. See the [dynamic pyproject fixture](../testdata/python/pyproject-dynamic-files/pyproject.toml) for an example.

The `python-setup-py` detector reads literal dependency lists and extra dictionaries. An extra can also contain one quoted, single-line registry requirement such as `"sphinx"` or `"h2==3.*"`. It also follows earlier module-level names for lists and extra dictionaries, including list names inside those dictionaries. For inline `extras_require=dict(test=deps, docs=["sphinx"])`, it reads explicit keyword values when it can identify the built-in `dict`. A positional mapping, unpacked arguments, or a potentially redefined constructor leave the mapping unresolved. Other computed calls, comprehensions, and collections with ambiguous writes also remain unresolved. Literal references remain available, and unresolved keywords produce diagnostics and partial or failed extraction. Empty literal declarations report absent presence and complete extraction. Deplens never executes Python, imports a package, or runs a build backend.

A module can build `extras_require` in steps. Deplens reads an initial dictionary of literal lists and assignments to new string keys such as `extras["dev"] = extras["test"] + ["ruff"]`. The setup call can also be the first statement inside a module-level `if __name__ == "__main__":` guard. Overwrites, ambiguous mutations, and loops leave the updated mapping unresolved.

For Python `setup.cfg`, deplens extracts `install_requires`, `setup_requires`, and all `options.extras_require` entries. It supports inline semicolon-separated lists and indented continuation lines, including an initial inline requirement. Multiline requirements retain PEP 508 environment markers. Supported requirements include normalized names, version constraints, and extras while keeping the original requirement text. Commas stay inside version constraints. Use multiline values for environment markers, following [setuptools configuration syntax](https://setuptools.pypa.io/en/latest/userguide/declarative_config.html#specifying-values). `file:` directives and interpolation are not expanded, and comma-separated package lists are not supported.

Python requirements scans separate pip options from version constraints and resolve local `-r` includes, including lines with trailing comments. Repeated `--hash` values are preserved in the comma-separated `hashes` attribute. Editable requirements retain `editable: "true"`; Git, URL, and local path requirements retain their origin and source attributes. Named direct references in `pyproject.toml` also retain their source rather than becoming version constraints. Declarations that cannot be normalized remain available in `raw` without a guessed name or version constraint.

## Build and CI files

GitHub Actions workflows in `.github/workflows/*.yml` and `*.yaml` report step actions, reusable workflows, and Docker images declared in steps, job containers, and services. Job and service image references identify the declaring field and preserve the image tag and digest when present. Images that depend on expressions produce a diagnostic.

DepLens reports external Go packages installed by literal `go install` commands in tab-prefixed recipes in `Makefile`, `makefile`, `GNUmakefile`, and `*.mk` files. It also checks GitLab CI's `script`, `before_script`, and `after_script` commands. Each direct build dependency preserves the package path and any literal version or query, including `latest`. DepLens reads each file independently and skips local paths and computed package arguments.

GitLab CI files named `.gitlab-ci.yml`, `.gitlab-ci.yaml`, `*.gitlab-ci.yml`, or `*.gitlab-ci.yaml` (including suffixed names such as `gitlab-ci-windows.yml`), and YAML files under `.gitlab/`, report job and hidden-template images, `default` images and services, and legacy top-level images and services. Images accept a string or a mapping with `name`; service lists accept both forms. Each reference identifies its declaring field and preserves tags and digests. Unresolved variables and unsupported image declarations produce diagnostics, while usable literal images remain in the result.

GitLab files are scanned independently, including local configuration fragments at these paths. DepLens does not fetch includes, expand variables or matrices, evaluate `extends`, or compute the effective pipeline. Custom include locations outside these patterns require a custom rule using `analyzer.type: gitlab-ci`. In job and template scripts, DepLens reports literal PyPI requirements from `pip install`, `pip3 install`, and `python -m pip install` as direct build dependencies. This includes `before_script` and `after_script` in jobs, defaults, and the legacy top-level fields. Each reference identifies its script field or array entry. The scanner skips computed package names and does not follow requirement files or commands inside other scripts.

Workflow and composite action steps report literal `./` action paths. Workflow jobs also report local reusable workflows directly under `./.github/workflows/`. External GitHub references preserve the repository, any subpath, and the exact ref.

CI job commands in GitLab, Travis, and GitHub Actions report npm registry packages from `npm install` (also `i` and `add`), `npx`, and `corepack prepare`, `use`, and `install`. Travis selects lifecycle commands and `jobs.include` or `matrix.include` entries in `.travis.yml` and `.travis.yaml`. GitHub selects workflow and composite-action `run` steps. References preserve package specifiers, npm alias targets, version constraints, and the declaring script field or array entry, and use direct build scope. For example, `npm install -g eslint@"<9.0"` reports `eslint` with constraint `<9.0`; `corepack prepare pnpm@8.15.9 --activate` reports `pnpm` with constraint `8.15.9`.

Extraction is static. DepLens does not execute commands, resolve variables, follow other scripts, or infer packages from `npm ci` and package-free `npm install`. Nonliteral arguments, unknown options, unsupported package specifiers, and shell syntax errors produce incomplete-extraction diagnostics. Literal packages already extracted remain available. GitHub supports the default shell and explicit `sh` or `bash`; other shell declarations produce diagnostics for npm commands. Versions remain constraints rather than resolved versions. Bare `npx` executables are treated as npm package names without looking up a package's binary aliases.
