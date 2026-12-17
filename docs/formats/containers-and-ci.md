# Containers, infrastructure, and CI

## Dockerfiles

deplens recognizes `Dockerfile`, `Dockerfile.*`, `Dockerfile_*`, `Dockerfile-*`, `*.Dockerfile`, `Containerfile`, and the same suffix variants for `Containerfile` in any directory, regardless of case. It skips `.dockerignore` sidecars.

In Dockerfiles, deplens extracts base images, external `COPY --from` images, and literal packages from `RUN apt install`, `apt-get install`, `apk add`, and `pip install`, including `python -m pip install`. It also extracts registry packages from `npm install`, `npx`, and Corepack `prepare`, `use`, and `install` commands. Unresolved npm arguments and unsupported npm options or specifiers produce `dependency-extraction-incomplete` warnings. It reads shell commands and JSON argument arrays without running them. Package pins appear in `version_constraint`. Heredoc data is ignored. An unknown option or a shell expansion with ambiguous arguments ends extraction for that command.

## Docker Compose

The `docker-compose` analyzer extracts service images from modern `services` mappings regardless of the obsolete `version` value. Unversioned format 1 files also support top-level service mappings with an `image` field. Top-level Compose metadata and `x-*` extensions are excluded from this fallback. See [Compose service images](#compose-service-images) for source groups and extraction limits.

## Helm

`helm-chart` reads inline dependencies in `Chart.yaml`. For API v1 charts, it
reads dependencies from a sibling `requirements.yaml` within the scan root.
A chart with a name, version, and a sibling dependency list also supports an
omitted `apiVersion`. Legacy dependencies appear once on `Chart.yaml`.
The sibling remains an Ansible source when it also declares `roles` or
`collections`. API v2 charts keep their inline dependencies.

## Snapcraft

The `snapcraft` analyzer reads literal Debian packages in each named part of `snapcraft.yaml`. The source group records the full field path. Entries in `build-packages` have build scope and entries in `stage-packages` have runtime scope. Conditional entries produce a `dependency-extraction-incomplete` warning.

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

## Helm chart dependencies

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

## GitHub Actions local references

Local action and reusable workflow references use `origin_kind: path`. Both
`raw` and `attributes.source_path` preserve the literal `./` target relative
to the repository root. The enclosing source identifies the caller file.
`source_group` identifies the workflow job's steps, the composite action's
`runs.steps`, or the reusable workflow call at `jobs.<id>.uses`. Local
references have no version or version constraint.

## GitHub Actions workflow lockfiles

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
