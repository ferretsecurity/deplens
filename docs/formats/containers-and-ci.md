# Containers, infrastructure, and CI

deplens reads these container, infrastructure, and CI files.
For the fields of each dependency, see [Dependency reference](../dependency-reference.md).

| File | Detector | What deplens reports |
|------|----------|----------------------|
| `devcontainer.json`, `.devcontainer.json` | `devcontainer` | [Images, features, and explicit runtime versions](../dependency-reference.md#dev-containers). |
| `*.container`, `*.image`, `*.volume` | `quadlet` | [Podman Quadlet images and local units](../dependency-reference.md#podman-quadlet). |
| `Dockerfile`, `Containerfile`, and their variants | `docker-dockerfile` | Each base image, and each package that a `RUN` command installs. See [Dockerfile](#dockerfile). |
| `compose.yaml`, `compose.yml`, `docker-compose.yaml`, `docker-compose.yml`, and their variants | `docker-compose` | The image of each service. See [Docker Compose](#docker-compose). |
| Other YAML files directly inside a `compose` directory | `docker-compose-directory` | Images under `services` in files with Compose keys. |
| Kubernetes YAML and JSON manifests | `kubernetes-images` | [Workload images](#kubernetes-workload-images) and their field paths. |
| `Pulumi.yaml`, `Pulumi.yml` | `pulumi-project` | Project files with a name and runtime. For the YAML runtime, deplens reads [inline providers](../dependency-reference.md#pulumi-projects). |
| Skaffold Config YAML | `skaffold-images` | [Build, test, and deployment inputs](#skaffold-images). |
| `*.bicep` | `bicep-images` | Resource API versions and literal images. See [Azure Bicep](#cloudformation-and-azure-bicep). |
| `Chart.yaml` | `helm-chart` | Each chart dependency, with its version constraint. See [Helm](#helm). |
| `Chart.lock` | `helm-chart-lock` | Each chart dependency, with its locked version. |
| `*.tf`, `*.tofu` | `terraform-providers` | Providers, modules, tool requirements, images, and Helm charts. See [Terraform and OpenTofu](#terraform-and-opentofu). |
| `terragrunt.hcl` | `terragrunt` | Relative paths and registry modules in `terraform.source`. |
| `.terraform.lock.hcl` | `terraform-lock` | Each provider, with its locked version. |
| `requirements.yml`, `requirements.yaml` | `ansible-requirements` | Galaxy roles and collections, including explicit Git sources and revisions. |
| `galaxy.yml`, `galaxy.yaml` | `ansible-galaxy` | Collection dependencies when the file has `namespace` and `name`. |
| YAML files under `tasks/` | `ansible-tasks` | Literal Docker container, Swarm service, and AWX execution environment images, including those in `block`, `rescue`, and `always`. |
| `Puppetfile` | `puppet-puppetfile` | Literal Forge modules such as `mod 'saz/sudo'` and their optional versions. |
| `kustomization.yaml`, `kustomization.yml`, `Kustomization` | `kustomize-images` | Image names after replacements, tags, and digests. |
| Flux and Rancher YAML and JSON manifests | `gitops-sources` | Flux repositories, charts, and resource references, and Rancher Helm charts. |
| Standalone `requirements.yaml` | `helm-requirements` | [Legacy Helm chart dependencies](#helm). |
| `snapcraft.yaml` | `snapcraft` | Each Debian package of each part. See [Snapcraft](#snapcraft). |
| `.github/workflows/*.yml`, `.github/workflows/*.yaml` | `github-actions-workflow` | Each action, reusable workflow, Docker image, and package that a `run` step installs. See [GitHub Actions](#github-actions). |
| YAML files in `workflow-templates/` | `github-actions-template` | Workflows with an `on` trigger and a job with steps or `uses`. |
| YAML files in subdirectories of `.github/workflows/` | `github-actions-nested` | The same as `github-actions-template`. |
| YAML files in `.forgejo/workflows/` | `forgejo-actions-workflow` | Actions, tools, images, and packages in Forgejo jobs. |
| YAML files in `.gitea/workflows/` | `gitea-actions-workflow` | Actions, tools, images, and packages in Gitea jobs. |
| `action.yml`, `action.yaml` | `github-actions-action` | Composite action steps and Docker registry images in `runs.image`. |
| `.github/workflows/actions.lock` | `github-actions-lock` | Each pinned action, with its commit hash. See [GitHub Actions lockfile](#github-actions-lockfile). |
| YAML files under `.circleci/` | `circleci` | Docker images and external orbs. See [CircleCI](#circleci). |
| YAML files under `ci/` | `gitlab-ci-components` | GitLab CI dependencies if the file includes a component. |
| YAML files under `gitlab-ci-config/` | `gitlab-ci-config` | GitLab CI dependencies if the file includes a component. |
| YAML files under `gitlab-ci/` | `gitlab-ci-directory` | The same as `gitlab-ci`. |
| YAML files under `.gitlab-ci/` | `gitlab-ci-hidden-directory` | The same as `gitlab-ci`. |
| YAML files under `.gitlab-ci.d/` | `gitlab-ci-parts` | The same as `gitlab-ci`. |
| `.gitlab-ci.yml` and other GitLab CI names | `gitlab-ci` | Images, services, packages from install commands, and component and project includes. See [GitLab CI](#gitlab-ci). |
| `*.yml` and `*.yaml` under `.gitlab/` | `gitlab-ci-fragment` | The same as `gitlab-ci`. |
| `cloudbuild.yaml`, `cloudbuild.yml` | `google-cloud-build` | Builder images in `steps[].name`. The top-level `images` list names build outputs, which deplens skips. |
| `.woodpecker.yml`, `.woodpecker.yaml` | `woodpecker` | Images in `steps`, `pipeline`, `services`, and `clone` jobs. |
| YAML files directly inside `.woodpecker/` | `woodpecker-workflow` | The same as `woodpecker`. |
| `.drone.yml`, `.drone.yaml` | `droneci` | Images in pipeline steps and services, and in legacy `pipeline`, `compose`, `build`, and `clone` jobs. |
| `.travis.yml`, `.travis.yaml` | `travis-ci` | Each npm package that a command installs. |
| `.travis.yml`, `.travis.yaml` | `travis-ci` | npm packages in commands and `node_js` selectors at the top level, in `jobs.include`, and in `matrix.include`. |
| YAML files under `.buildkite/` | `buildkite-pipeline` | Plugins in pipeline steps, nested groups, and Backstage resources with `initial_step_plugins`. |
| `plugins.txt`, `plugins.yml`, `plugins.yaml` | `jenkins-plugins` | Jenkins plugin IDs with selectors or download URLs in text, and `plugins[].artifactId` with optional `source` in YAML. |
| `renovate.json`, `renovate.jsonc`, `renovate.json5`, `.renovaterc` with or without these extensions | `renovate-config` | Repository presets in the top-level `extends` array. The `.json5` files can use unquoted identifier keys and single-quoted strings. |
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

deplens keeps literal image names and unconditional package names around template fields and skips conditional ERB packages.

deplens follows literal install commands in shell helpers and login shells.

For APT and APK installs, deplens reads fixed package names around options and shell comments. It also reads fixed arguments to `xargs apt-get install`.

deplens reads a file named `Dockerfile` or `Containerfile`, alone or followed by `.`, `_`, or `-` and a suffix.
It also reads `*.Dockerfile`.
Case does not matter.
deplens skips `.dockerignore` files, such as `Dockerfile.dockerignore`.

Each image in a `FROM` line or a `COPY --from` option is one dependency.
For every `FROM` line, deplens uses only `ARG` defaults set before the first stage.
Each global `ARG` default can refer to an earlier default, including inside double quotes. Later assignments do not change earlier values.
A stage name, such as `builder` in `COPY --from=builder`, is not a dependency.
The external base image of the last stage has `scope: "runtime"`.
If the last stage starts with `FROM builder`, deplens follows the named stages back to their external base image.
Other stage images have `scope: "build"`, including those used only by `COPY --from`.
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

deplens also checks variants such as `compose.dev.yaml`, `docker-compose-override.yml`, `compose2.yml`, and `compose(1).yaml`.
A variant must have a `services` mapping or top-level service mappings with at least one image.
For other filenames such as `compose/cache.yaml`, the detector requires a nonempty service image under `services`.
It skips files with unknown top-level keys, except for `x-*` extensions.

Each service `image` is one dependency with `scope: "runtime"`.
The `source_group` is `services.<service>.image`.
deplens ignores the `version` key.

A file with no `services` key and no `version` key is a format 1 file.
In it, deplens reads each top-level mapping that has an `image` key, and skips `x-*` keys.
The `source_group` is `<service>.image`.

For `${IMAGE:-redis:7}` and `${IMAGE-redis:7}`, deplens reports `redis` with `relationship: "inconclusive"` and `version_constraint: "7"`.
It keeps the interpolation warning because the environment can override the default.
The default must contain a complete literal image reference.

A service with `build` and no `image` adds no dependency.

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
`skaffold.yaml` within the scan root and outside skipped folders. It skips requirements with config
selectors and does not apply patches, activate imported profiles, follow
transitive requirements, or fetch remote modules. In v4, custom action
containers use build scope and verification containers use test scope.
Those containers have registry origin if no workspace artifact matches.

## Flux charts in Git

When a Flux `HelmRelease` or `HelmChart` names a `GitRepository`, deplens reports the repository as a workspace reference.
For example, `chart: ./charts/podinfo` gives `attributes.source_path` of `./charts/podinfo`.
Flux ignores the chart version for Git sources.

## Kubernetes workload images

deplens reads conditional CronJobs in chart templates and skips Istio proxy placeholders.

deplens reads images in KubeVela workload objects and Nocalhost development configurations.

deplens reads image fields in cluster and virtual machine definitions, Argo plugins, Chainsaw tests and Airflow Spark workloads.

When only a tag or digest is unresolved, deplens keeps the literal image name and reports incomplete extraction.

deplens reads Crossplane provider packages, operator pod templates, OCI imports and inline workflow containers.

If a YAML file contains both a workload and a Flux repository, deplens reports two sources at the same path.
For example, a Pod and a Flux `GitRepository` give one `kubernetes-images` source and one `gitops-sources` source.
The CODEOWNERS check reports an unowned file once.

The `kubernetes-images` detector reads Pod, Deployment, ReplicaSet, DaemonSet,
StatefulSet, ReplicationController, Job, and CronJob manifests in YAML or JSON. It supports
multi-document YAML files and v1 Lists. Each literal image in a container, init
container or ephemeral container is a direct runtime Docker dependency.
The tag goes in `version` and the digest goes in `attributes.digest`.
The `source_group` gives the field path within the document, for example
`spec.template.spec.containers[0].image`. Unresolved image values produce
an incomplete extraction diagnostic.

In a ConfigMap, deplens reads `data.clusterServiceVersions` as a single YAML list.
For `operators.coreos.com/v1alpha1` entries of kind `ClusterServiceVersion`, it reports deployment images and `spec.relatedImages`.

Embedded manifests retain their parent field in `source_group`. kOps file tasks
use `contents` or `Contents`. Argo resource templates use
`spec.templates[i].resource.manifest` for create, apply and replace actions.
Katib ConfigMaps use `data.katib-config.yaml.runtime`. KRM function annotations
use `metadata.annotations.config.kubernetes.io/function.container.image`
with build scope. Only single YAML documents are decoded, one level deep.
Open Cluster Management policies include workload objects marked `musthave`
or `mustonlyhave`.

If YAML parsing fails before any images are found in a `templates/` directory,
the detector retries with single-line Go template actions masked. It reads
literal images from Pods, Deployments, StatefulSets, DaemonSets, ReplicaSets,
Jobs and CronJobs. It reports partial extraction because conditions and values
are unresolved. Images with templated names or tags are skipped. If all images
are templated, the file has `present` presence and `unsupported` extraction.
No package names or versions are inferred. Recovered
workloads annotated with `helm.sh/hook` set to `test`, `test-success` or
`test-failure` have test scope. The detector never executes templates.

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
| RayCluster, RayJob and RayService | Head and worker pod templates under `spec` (RayCluster), `spec.rayClusterSpec` (RayJob), and `spec.rayClusterConfig` (RayService) |
| Numaflow MonoVertex and Pipeline, including Numaplane rollouts | Container images under `source.udsource`, `source.transformer`, `sink.udsink` and `udf` in the vertex specification |
| kOps Cluster | `spec.etcdClusters[].image`, `spec.etcdClusters[].manager.image`, `spec.hooks[].execContainer.image`, `spec.networking.kindnet.image` |
| KServe ServingRuntime and ClusterServingRuntime | `spec.containers[].image` |
| Knative Service | Pod containers under `spec.template.spec` |
| Knative cache Image and SparkApplication | `spec.image` |
| Rook CephCluster | `spec.cephVersion.image` |
| NemoClaw ServingRecipe | `spec.runtime.image` |

For kind clusters (`kind.x-k8s.io/v1alpha4`), only explicit `nodes[].image`
values count. For ClusterServiceVersion (`operators.coreos.com/v1alpha1`),
the detector reads `spec.relatedImages[].image`. When `spec.install.strategy`
is `deployment`, it also reads container images in each pod template under
`spec.install.spec.deployments[]`. These images have runtime scope.

The detector also reads PodTemplate (`v1`) at `template.spec` and OpenShift
DeploymentConfig (`apps.openshift.io/v1`) at `spec.template.spec`. In an
OpenShift Template (`template.openshift.io/v1`), it reads supported workload
objects directly under `objects` and prefixes each field path with its object
index. It does not substitute template parameters.

For Argo Workflows (`argoproj.io/v1alpha1`), the detector reads
`spec.templates` in Workflow, WorkflowTemplate and ClusterWorkflowTemplate,
and `spec.workflowSpec.templates` in CronWorkflow. It extracts images from
`container`, `script`, `initContainers`, `sidecars` and
`containerSet.containers`. Template expressions remain unresolved.
The scanner never runs scripts or fetches referenced templates.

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
reads `spec.components[i].properties.image` for `webservice` and `worker`
components. Custom component definitions are left unresolved.

For NVIDIA Dynamo, the detector reads service main containers in
`nvidia.com/v1alpha1` DynamoGraphDeployment resources. In `nvidia.com/v1beta1`
it reads pod templates in graph components, component roles and
DynamoComponentDeployment resources. For Grove `grove.io/v1alpha1`
PodCliqueSet resources it reads each clique's `spec.podSpec`.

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

For a standalone `requirements.yaml`, deplens checks for one document with only a `dependencies` list.
At least one entry must have a name, version, and repository URL, alias, or `file://` path.
Otherwise, deplens checks the file for Ansible requirements.

### API v1 charts

A chart with `apiVersion: v1` can list its dependencies in a `requirements.yaml` next to `Chart.yaml`.
deplens reports these dependencies on `Chart.yaml`, and uses them in place of the `dependencies` in `Chart.yaml`.
deplens reads a `Chart.yaml` without `apiVersion` only when it has a `requirements.yaml`.

deplens does not report that `requirements.yaml` as an Ansible file, unless the file also has `roles` or `collections`.

deplens reads `requirements.yaml` only inside the scan root and outside skipped folders.
A symbolic link that points outside the root or into a skipped folder gives a `source-analysis-failed` error.

## CloudFormation and Azure Bicep

deplens reads literal container image fields in Terraform, CloudFormation and Azure Bicep files.

In CloudFormation YAML and JSON, deplens checks known resource properties such as `ContainerDefinitions[].Image` in an ECS task.
In Bicep, it reads literal image strings in multiline container app and container group declarations.
It skips interpolated image names.

For a [Bicep resource](../../testdata/bicep-images/resources.bicep), deplens also reports the qualified type and API version as a build constraint.
For example, `Microsoft.Network/virtualNetworks@2024-01-01` gives the name `Microsoft.Network/virtualNetworks` and the `version_constraint` value `2024-01-01`.
The package type is `generic` and the source group is `resource.<symbol>`.
deplens accepts dates, dates with `-preview`, and versions such as `v1.0`.
It skips relative child types and computed versions.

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

A literal `version` in a legacy `provider` block gives a `version_constraint` on the implied provider.
If `required_providers` also names that provider in the same directory, deplens uses its source address and keeps both declarations.

The built-in `terraform` provider has the name `terraform.io/builtin/terraform` and no `origin_kind`.

### Modules and tool requirements

deplens reads literal module sources without downloading modules.
For a `module` block, `attributes.declared_name` holds the block label.
The `origin_kind` field distinguishes local paths, registry addresses, Git repositories, and URLs.
For Git sources, `attributes.source_ref` holds the `ref` query parameter.
For registry modules, `version_constraint` holds the declared version.

In `terragrunt.hcl`, deplens reads relative paths and `tfr://` registry addresses from the top-level `terraform` block.
For example, `source = "tfr:///acme/network/aws?version=1.2.3"` gives `name: "acme/network/aws"` and `version_constraint: "1.2.3"`.

A registry module can also set `version` in the same block as `source`.
When both the query and the block set a version, deplens reports partial extraction and leaves the constraint unset.

The `required_version` field gives a build dependency on `hashicorp/terraform` in `.tf` files or `opentofu/opentofu` in `.tofu` files.

### Images and Helm charts

deplens reads literal images from these declarations:

- Docker containers, image pulls, registry data sources, and service container specifications. It skips Docker build outputs.
- Containers and init containers in supported Kubernetes pod specifications.
- Container fields in AWS, Google Cloud Run, and Azure resources, including ECS task definitions that use `jsonencode`.

For a `helm_release` resource, deplens reads the chart name, remote repository, and optional version constraint.
It stores the repository in `attributes.source_url`.
deplens reports incomplete extraction for dynamic image expressions and keeps the literal images in the same file.

## Snapcraft

Each literal package in the `build-packages` or `stage-packages` of a part is one dependency with `package_type: "deb"`.
Packages in `build-packages` have `scope: "build"`, and packages in `stage-packages` have `scope: "runtime"`.
The `source_group` is the field path, such as `parts.app.build-packages`.

A conditional entry, such as `- on amd64: [libfoo]`, gives a `dependency-extraction-incomplete` warning.

## GitHub Actions

deplens reads workflows and action metadata.
For Forgejo and Gitea, deplens keeps explicit HTTPS hosts and leaves the host unspecified for shorthand action names.
Each `uses` value in a step or a job is one dependency.

| `uses` value | `origin_kind` | Fields |
|--------------|---------------|--------|
| `actions/checkout@v4` | `git` | The ref is in `version_constraint` and `attributes.source_ref`. The repository URL is in `attributes.source_url`. |
| `org/repo/sub/path@abc123` | `git` | The same, and `attributes.source_path` holds `sub/path`. |
| `./.github/actions/setup` | `path` | `raw` and `attributes.source_path` hold the `./` path, with no version. |
| `docker://alpine:3.20` | `registry` | A Docker image. |

A ref that is a commit hash can have a comment, such as `actions/checkout@<hash> # v4.1.1`.
`attributes.version_comment` holds the comment text, such as `v4.1.1`.
For a comment such as `# tag=v3`, deplens records `v3`.
deplens does not check that the comment matches the commit.

For supported setup actions, deplens also reports literal tool requirements.
For example, `actions/setup-node@v4` with `node-version: 22.x` adds `node@22.x` with `version_constraint` set to `22.x`.
The tool reference points to the input, such as `jobs.build.steps[0].with.node-version`.
A local composite action under `.github/actions/` can forward a declared Node.js, Go, Python, or Java version input to its setup action.
deplens checks local action metadata from the same scan.
When `.github` is a [linked folder](../dependency-coverage.md#linked-folders), deplens does not add these forwarded versions.
See [GitHub Actions scan results](../verification/github-actions.md) for examples.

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

## CircleCI

For `config.yml` and `config.yaml`, deplens reads versions `2`, `2.0`, and `2.1`.
It reports Docker images from jobs and executors and external orbs from `orbs`.
It skips inline orbs and stores numeric orb selectors in `version_constraint`.
For other YAML files, deplens also requires a dependency and a nonempty `jobs`, `executors`, `commands`, or `workflows` mapping.

## GitLab CI

The `gitlab-ci` detector reads these names, with `.yml` or `.yaml`:

- `.gitlab-<name>-ci.yml`, such as `.gitlab-extra-ci.yml`.
- `.gitlab-ci.yml`
- A name that ends in `.gitlab-ci.yml`, such as `deploy.gitlab-ci.yml`.
- `gitlab-ci-<suffix>.yml`, such as `gitlab-ci-windows.yml`.

The `gitlab-ci-fragment` detector reads every YAML file under `.gitlab/`.
For other file locations, write a custom rule with `analyzer.type: gitlab-ci`.
See [Custom rules](../custom-rules.md).

deplens reports the `image` and `services` of each job, hidden job such as `.template`, `default`, and the top level.
An image is a string or a mapping with `name`.
The `source_group` is the field path, such as `.template.image` or `services[0]`.

For a top-level `include.component`, deplens reports the project path and the selector after `@`.
For `include.project`, deplens requires a literal project path and a nonempty file name or list of file names.
It stores the component selector or literal project `ref` in `version_constraint` and `attributes.source_ref`.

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
- [Dependency source generation](../generation.md), to write a requirements file from Glue jobs and Databricks bundles
- [Custom rules](../custom-rules.md), to read GitLab CI files in other locations
- [Dependency coverage](../dependency-coverage.md), for every built-in detector
