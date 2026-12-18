# Containers, infrastructure, and CI

deplens reads these container, infrastructure, and CI files.
For the fields of each dependency, see [Dependency reference](../dependency-reference.md).

| File | Detector | What deplens reports |
|------|----------|----------------------|
| `Dockerfile`, `Containerfile`, and their variants | `docker-dockerfile` | Each base image, and each package that a `RUN` command installs. See [Dockerfile](#dockerfile). |
| `compose.yaml`, `compose.yml`, `docker-compose.yaml`, `docker-compose.yml` | `docker-compose` | The image of each service. See [Docker Compose](#docker-compose). |
| `Chart.yaml` | `helm-chart` | Each chart dependency, with its version constraint. See [Helm](#helm). |
| `Chart.lock` | `helm-chart-lock` | Each chart dependency, with its locked version. |
| `*.tf`, `*.tofu` | `terraform-providers` | Each provider, with its version constraint. See [Terraform and OpenTofu](#terraform-and-opentofu). |
| `.terraform.lock.hcl` | `terraform-lock` | Each provider, with its locked version. |
| `requirements.yml`, `requirements.yaml` | `ansible-requirements` | Only whether the file has `roles` or `collections`, as `references present, not extracted`. |
| `snapcraft.yaml` | `snapcraft` | Each Debian package of each part. See [Snapcraft](#snapcraft). |
| `.github/workflows/*.yml`, `.github/workflows/*.yaml` | `github-actions-workflow` | Each action, reusable workflow, Docker image, and package that a `run` step installs. See [GitHub Actions](#github-actions). |
| `action.yml`, `action.yaml` | `github-actions-action` | Each action and package in the steps of a composite action. |
| `.github/workflows/actions.lock` | `github-actions-lock` | Each pinned action, with its commit hash. See [GitHub Actions lockfile](#github-actions-lockfile). |
| `.gitlab-ci.yml` and other GitLab CI names | `gitlab-ci` | Each image, service, and package that a script installs. See [GitLab CI](#gitlab-ci). |
| `*.yml` and `*.yaml` under `.gitlab/` | `gitlab-ci-fragment` | The same as `gitlab-ci`. |
| `.travis.yml`, `.travis.yaml` | `travis-ci` | Each npm package that a command installs. |
| `Makefile`, `makefile`, `GNUmakefile`, `*.mk` | `makefile-go-install` | Each Go package that `go install` installs. |
| Databricks bundle `*.yml`, `*.yaml` | `databricks.bundle.task.python` | Each Python and Maven library of each task. See [Databricks bundles](#databricks-bundles). |
| Terraform `*.tf` | `terraform.aws_glue_job.python` | The Python modules of each `aws_glue_job`. See [Terraform Glue jobs](../generation.md#terraform-glue-jobs). |
| AWS CDK `*.ts`, `*.py` | `typescript.cdk.aws_glue_job.python`, `python.cdk.aws_glue_job.python` | The Python modules of each Glue `CfnJob`. See [AWS CDK Glue jobs](../generation.md#aws-cdk-glue-jobs). |

For the packages that commands install in Dockerfiles, CI files, and Makefiles, see [Install commands](#install-commands).

Each Docker image in these files is one dependency with `package_type: "docker"`.
The image tag is in `version`, and the digest is in `attributes.digest`.
An image with a variable or an expression, such as `${REGISTRY}/app` or `${{ matrix.image }}`, gives a `dependency-extraction-incomplete` warning.
A value that is not an image name gives the same warning.
deplens still reports the other images of the file.

## Dockerfile

deplens reads a file named `Dockerfile` or `Containerfile`, alone or followed by `.`, `_`, or `-` and a suffix.
It also reads `*.Dockerfile`.
Case does not matter.
deplens skips `.dockerignore` files, such as `Dockerfile.dockerignore`.

Each image in a `FROM` line or a `COPY --from` option is one dependency.
A stage name, such as `builder` in `COPY --from=builder`, is not a dependency.
The image of the last stage has `scope: "runtime"`.
The images of the other stages have `scope: "build"`.
A named stage has its name in `attributes.stage`.

For example, this Dockerfile has two stages:

```dockerfile
FROM golang:1.26 AS builder
RUN apt-get install -y git=1:2.43.0-1
FROM alpine:3.20
COPY --from=builder /out /app
```

deplens reports the first image as:

```json
{
  "package_type": "docker",
  "raw": "golang:1.26",
  "name": "golang",
  "version": "1.26",
  "source_group": "FROM",
  "origin_kind": "registry",
  "relationship": "direct",
  "scope": "build",
  "attributes": {
    "stage": "builder"
  }
}
```

deplens also reports `alpine` with `scope: "runtime"`, and `git` with `version_constraint: "=1:2.43.0-1"`.

deplens ignores heredoc data, such as `COPY <<EOF` content and text that `cat <<EOF` writes to a file.
It reads the script of a `RUN <<EOF` heredoc as commands.

## Docker Compose

Each service `image` is one dependency with `scope: "runtime"`.
The `source_group` is `services.<service>.image`.
deplens ignores the `version` key.

A file with no `services` key and no `version` key is a format 1 file.
In it, deplens reads each top-level mapping that has an `image` key, and skips `x-*` keys.
The `source_group` is `<service>.image`.

A service with `build` and no `image` adds no dependency.

## Helm

deplens reads a `Chart.yaml` only when it has `name` and `version`.
Each entry in `dependencies` is one dependency with `source_group: "dependencies"`.
The `raw` value is `<name>@<version>`, and the version is in `version_constraint`.
In `Chart.lock`, the version is in `version`.

The `repository` sets the origin:

| `repository` | `origin_kind` | Attribute |
|--------------|---------------|-----------|
| A URL, such as `https://charts.example.com` | `registry` | `attributes.source_url` holds the URL. |
| `file://../redis` | `path` | `attributes.source_path` holds `../redis`. |

### API v1 charts

A chart with `apiVersion: v1` can list its dependencies in a `requirements.yaml` next to `Chart.yaml`.
deplens reports these dependencies on `Chart.yaml`, and uses them in place of the `dependencies` in `Chart.yaml`.
deplens reads a `Chart.yaml` without `apiVersion` only when it has a `requirements.yaml`.

deplens does not report that `requirements.yaml` as an Ansible file, unless the file also has `roles` or `collections`.

deplens reads `requirements.yaml` only inside the scan root.
A symbolic link that points outside gives a `source-analysis-failed` error.

## Terraform and OpenTofu

Each entry in `required_providers` is one dependency with `source_group: "required_providers"`.
`name` is the `source` address in lowercase, with its registry host if the address has one.
An entry without `source` has the name `hashicorp/<local name>`.

For example:

```hcl
terraform {
  required_providers {
    vcs = {
      source  = "integrations/github"
      version = "~> 6.0"
    }
  }
}
```

gives `raw: "integrations/github@~> 6.0"`, `name: "integrations/github"`, `version_constraint: "~> 6.0"`, and `attributes.declared_name: "vcs"`.

### Implied providers

A `provider` block, a `resource`, or a `data` source also names a provider.
For example, `resource "aws_s3_bucket"` names the `aws` provider.
If no `required_providers` entry in the same directory declares that provider, deplens reports it with `source_group: "implied_providers"`.
`raw` is the local name, such as `aws`, and `name` is `hashicorp/aws`.

The built-in `terraform` provider has the name `terraform.io/builtin/terraform` and no `origin_kind`.

deplens reads only the modules in the scanned directory.
It does not download modules.

## Snapcraft

Each literal package in the `build-packages` or `stage-packages` of a part is one dependency with `package_type: "deb"`.
Packages in `build-packages` have `scope: "build"`, and packages in `stage-packages` have `scope: "runtime"`.
The `source_group` is the field path, such as `parts.app.build-packages`.

A conditional entry, such as `- on amd64: [libfoo]`, gives a `dependency-extraction-incomplete` warning.

## GitHub Actions

deplens reads workflows and composite actions.
Each `uses` value in a step or a job is one dependency.

| `uses` value | `origin_kind` | Fields |
|--------------|---------------|--------|
| `actions/checkout@v4` | `git` | The ref is in `version_constraint` and `attributes.source_ref`. The repository URL is in `attributes.source_url`. |
| `org/repo/sub/path@abc123` | `git` | The same, and `attributes.source_path` holds `sub/path`. |
| `./.github/actions/setup` | `path` | `raw` and `attributes.source_path` hold the `./` path, with no version. |
| `docker://alpine:3.20` | `registry` | A Docker image. |

A ref that is a commit hash can have a comment, such as `actions/checkout@<hash> # v4.1.1`.
`attributes.version_comment` holds the comment text, such as `v4.1.1`.
deplens does not check that the comment matches the commit.

deplens reports a local reusable workflow only when it is directly under `./.github/workflows/`.

deplens also reports the image of `jobs.<id>.container` and of each service in `jobs.<id>.services`.

The `source_group` is the field that holds the value:

- `jobs.<id>.steps` for a step.
- `jobs.<id>.uses` for a reusable workflow.
- `runs.steps` for a step of a composite action.
- The field path for an image, such as `jobs.build.container.image` or `jobs.build.services.db.image`.

## GitHub Actions lockfile

deplens reads `.github/workflows/actions.lock` versions v0.0.1 to v0.0.3 with the [GitHub Go parser](https://github.com/github/actions-lockfile).
If the parser rejects the file, deplens reports the error and no pins.

Each pin is one dependency.
`raw` is the pin in its standard form, such as `actions/checkout@v7.0.1`.
The parser writes the owner and repository in lowercase, and removes old digest suffixes.
`version` is the commit hash.
`attributes.source_ref` holds the ref that the lockfile records, which can be different from the ref in the pin.

In v0.0.1 and v0.0.2, the host is always `github.com`.
In v0.0.3, `attributes.source_url` is set only when the entry has a host.

When several workflows use the same pin, deplens reports it once.
The pin has no `relationship`, because the lockfile does not say which workflow uses it.

## GitLab CI

The `gitlab-ci` detector reads these names, with `.yml` or `.yaml`:

- `.gitlab-ci.yml`
- A name that ends in `.gitlab-ci.yml`, such as `deploy.gitlab-ci.yml`.
- `gitlab-ci-<suffix>.yml`, such as `gitlab-ci-windows.yml`.

The `gitlab-ci-fragment` detector reads every YAML file under `.gitlab/`.
For other file locations, write a custom rule with `analyzer.type: gitlab-ci`.
See [Custom rules](../custom-rules.md).

deplens reports the `image` and `services` of each job, hidden job such as `.template`, `default`, and the top level.
An image is a string or a mapping with `name`.
The `source_group` is the field path, such as `.template.image` or `services[0]`.

deplens reads each file alone.
It does not fetch `include` files, expand variables or `parallel: matrix`, or apply `extends`.
A job that gets its image from `extends` reports no image.

## Install commands

deplens reads the packages that these commands install:

| Command | `package_type` | Read in |
|---------|----------------|---------|
| `apt install`, `apt-get install` | `deb` | Dockerfile |
| `apk add` | `apk` | Dockerfile |
| `pip install`, `pip3 install`, `python -m pip install` | `pypi` | Dockerfile, GitLab CI |
| `npm install`, `npm i`, `npm add`, `npx`, `corepack prepare`, `corepack use`, `corepack install` | `npm` | Dockerfile, GitHub Actions, GitLab CI, Travis CI |
| `go install` | `golang` | GitLab CI, Makefiles |

deplens reads the commands in these places:

| File | Commands |
|------|----------|
| Dockerfile | `RUN`, in shell form and in JSON array form |
| GitHub Actions | `run` steps in the default shell, `sh`, or `bash` |
| GitLab CI | `script`, `before_script`, and `after_script` of jobs, hidden jobs, `default`, and the top level |
| Travis CI | Lifecycle commands, such as `install` and `script`, and `jobs.include` and `matrix.include` entries |
| Makefile | Recipe lines that start with a tab |

Each package has `relationship: "direct"` and `scope: "build"`.
The `source_group` is the command field, such as `RUN`, `jobs.build.steps[2].run`, `test.before_script[0]`, or `recipe line 2`.

The version is in `version_constraint`, as the command wrote it.
For example, `npm install -g eslint@"<9.0"` gives `eslint` with `<9.0`.
`go install golang.org/x/vuln/cmd/govulncheck@latest` gives `latest`.
For an npm alias, such as `lodash@npm:lodash-es@4`, `name` is the target package, `lodash-es`.
`npx cowsay` gives the package `cowsay`, because deplens does not map command names to packages.

### What deplens does not read

deplens does not run commands. It skips:

- `npm ci`, and `npm install` without package names.
- Requirement files, such as `pip install -r requirements.txt`.
- Local paths, such as `go install ./cmd/tool`.
- Other scripts that a command runs.

For an npm command, a variable, an unknown option, an unsupported package specifier, or a shell syntax error gives a `dependency-extraction-incomplete` warning.
A GitHub Actions step with another shell, such as `pwsh`, gives the same warning for its npm commands.
For other commands, deplens skips the command without a diagnostic.

## Databricks bundles

deplens finds a Databricks bundle by its content, `resources.jobs.*.tasks`, whatever the file name or directory.
For what deplens reports, see [Databricks bundles](../generation.md#databricks-bundles).

A YAML file that does not parse is a failed source only when it has the keys `resources:`, `jobs:`, and `tasks:`.
deplens does not report other YAML files that do not parse, such as Helm templates.

## Related topics

- [Dependency reference](../dependency-reference.md), for the fields of each dependency
- [Generate dependency sources](../generation.md), to write a requirements file from Glue jobs and Databricks bundles
- [Custom rules](../custom-rules.md), to read GitLab CI files in other locations
- [Dependency coverage](../dependency-coverage.md), for every built-in detector
