# Dependency coverage

This inventory is derived from `internal/analyze/default_rules.yaml`. It describes the 253 built-in dependency-source detectors using source forms, roles, analyzers, and derived capabilities. Of these, 217 have content analyzers and 36 are selector-only. The YAML file remains the source of truth for selectors and analyzer configuration.

MSBuild files also expose [versioned SDKs and CLI tools](docs/dependency-reference.md#nuget-msbuild-files).

Capabilities are `select`, `recognize`, `assess-presence`, `extract`, `normalize`, and `relate`. Relationship fields are available in the shared model but are only populated when an analyzer has that information.

`ruby-gemfile` also reads literal [Ruby runtime requirements](docs/dependency-reference.md#bundler-ruby-runtime) from a Gemfile.

`ruby-gemfile-lock` extracts resolved gems from both `Gemfile.lock` and `Gemfile.next.lock`. Each lockfile is reported at its own path. The analyzer records a platform suffix separately from the gem version and retains the full spec in `raw`.

`py-requirements` reads UTF-8 and BOM-marked UTF-16 in either byte order, including files loaded through `-r` directives.

The `python-compiled-requirements-lock` fallback scans `.lock` files after
the other built-in detectors and all extension rules. It requires supported
pip syntax throughout the file and a registry pin with a pip-compile or
`uv pip compile` header, or a pin carrying a pip SHA-256 hash. The source
uses the existing pip requirements parser.

`python-setup-py` extracts fixed package names with formatted versions and literal requirements returned by simple local helpers. It follows module lists used by invoked setup functions, literal additions, platform-dependent return lists, filtered requirement groups and unchanged literals passed through supported local version maps.

`python-setup-cfg` reads inline semicolon-separated requirements and indented continuation values. It normalizes supported package names, constraints, extras, and multiline environment markers. It does not expand `file:` directives or interpolation.

`python-uv` and `dotnet-deps-json` report [project identities](docs/dependency-reference.md#project-identities) separately from dependencies. These include versioned uv editable roots, virtual projects, explicit workspace entries and .NET project libraries. An editable root also appears as a path dependency when a resolved edge from another package uniquely selects it.

Babashka `bb.edn` shares the Clojure EDN detector for top-level dependencies and task-specific extra dependencies.

Groovy Gradle catalogs support nested dependency maps, lists of Maven coordinates and literal extra-property versions. Catalog entries have an inconclusive relationship because usage can vary by subproject.

Gradle recognizes Maven BOM imports in Spring dependency management blocks in Groovy and Kotlin scripts. It inventories conventional catalogs and recognizes `*.versions.toml` elsewhere by their library or plugin declarations. It reads Maven coordinates assigned to Groovy extra properties, dependency maps and scoped `ext` blocks, including nested entries exported through `ext.deps`. It also recognizes `rootProject.ext` catalogs and local maps exported to dependency properties. It resolves simple literal version variables in these maps. Indexed versions can come from an earlier literal map in the same top-level `ext` block. It also retains literal Maven names when the version is a variable in a standard dependency configuration. Included Groovy modules can inherit root version properties through literal project directory mappings. Gradle resolution strategies expose forced Maven versions as constraints. Kotlin DSL builds can also reference versions in an adjacent extra properties block. See [shared Gradle scripts](docs/dependency-reference.md#shared-gradle-scripts).

Terraform and OpenTofu scans recognize static Helm chart names and optional version constraints in `helm_release` resources with HTTP(S) or OCI repositories. They also extract static image references from Docker containers, image pulls, registry lookups, services and Kubernetes pod specifications.

The gemspec detector reads literal dependency names including Ruby `%q` forms and skips commands and file globs. See [Ruby gemspec literals](docs/dependency-reference.md#ruby-gemspec-literals).

Deplens recognizes `*.Containerfile` and attached uppercase or numeric suffixes such as `DockerfileBuilder` and `Containerfile2` when they contain a build stage. Deplens keeps [literal image names and package declarations](docs/dependency-reference.md#partial-dockerfile-declarations) when some Dockerfile values are dynamic. The Dockerfile detector reports literal BuildKit syntax images as build dependencies and accepts instruction-level check directives. Files ending in `.go` with a Go package declaration are skipped even when their names match a Dockerfile pattern.

For GitHub Actions files with multiple YAML documents, deplens analyzes the first workflow normally and reports literal step actions from later documents with a partial extraction warning.

If workflow YAML fails to parse, deplens can skip trigger and input blocks and the body of a named step whose first `run` or `working-directory` field is over-indented. Recovered literal step actions carry a partial extraction warning.

When workflow YAML fails to parse, deplens can recover literal step actions from Cookiecutter templates, Qute workflow templates (`.tpl.qute.yml` or `.tpl.qute.yaml`), Handlebars raw blocks around a whole workflow, and workflows with unquoted `{{ secrets.NAME }}` placeholders. It reports partial extraction and does not evaluate templates or infer which branch will run.

GitHub Actions workflows and composite actions extract literal tool versions from supported setup steps separately from the GitHub action reference. See [setup tools](docs/dependency-reference.md#github-actions-setup-tools).

The `js` detector distinguishes registry requirements like `npm:^2` from aliases like `npm:other@^2`. It reads known runtime, plugin host and build tool requirements in `engines`, `devEngines` and `volta`, exact and partial numeric `packageManager` versions, Yarn `resolutions` (including nested same-name patches of versions, ranges, tags and local files), and `pnpm.overrides` from `package.json`. Supported `engines` keys include `bb`, `bbPluginSdk`, `azdata`, `kitten`, `hydrooj`, `sigmaFileManager`, `install-node` and `git`. Exact vlt manager pins and legacy Corepack SHA-1 suffixes are supported. Manager redirects are skipped. These constraints alone do not require a lockfile.

JavaScript scans also resolve used `package.json` catalog references through the owning pnpm workspace configuration, Yarn `.yarnrc.yml`, or Bun root `package.json`, independently of policy checks. Default and named catalogs enrich the manifest references with normalized targets and catalog provenance. Explicit workspace membership and nested project boundaries constrain ownership. Yarn members can inherit a catalog through a settings-only `.yarnrc.yml`. Missing, ambiguous, malformed, or unsupported targets produce partial extraction and diagnostics. The `js-pnpm-workspace` detector extracts explicit overrides, including pnpm convergence selectors ending in `@`. Catalog references in workspace overrides, `pnpm.overrides` and `resolutions` use the owning catalog. Yarn resolutions and pnpm overrides recognize local links and simple workspace requirements. Yarn also supports portal paths. Neither it nor `js-yarnrc` emits unused catalog definitions as dependencies.

The `js-npm-shrinkwrap` analyzer supports legacy `npm-shrinkwrap.json` files without `lockfileVersion`, as well as versions 1, 2, and 3. It also supports Meteor versions 4 and 5 for `npm-shrinkwrap.json` files inside a `.npm` directory with a nested `dependencies` tree and no `packages` map. Legacy files, v1 lockfiles, and these Meteor files include transitive dependencies from that tree, deduplicated by name and version. The `js-npm-lock` analyzer supports explicit versions 1, 2, and 3.

The npm v2/v3 lockfile analyzers also extract non-root local package records outside `node_modules` when they have an explicit `name` and are not targets of installed links. This includes records marked `extraneous`. These references preserve recorded versions and have no root dependency group. They are lockfile evidence, not proof of installation or direct dependency status. Unnamed directory keys and root identity are excluded.

The npm v1 dependency tree extracts exact registry aliases as the target name and selected version. The original alias entry is preserved in `raw`, and `attributes.declared_name` records a differing install name.

For v2 and v3 npm lockfiles, installed entries with `link: true` use the name and version from their `resolved` target in the same `packages` map. Missing targets retain the installed entry's fields. For an unnamed target, an in-scope, regular `package.json` read by the scan can supply the name when its exact version equals the lock version. Otherwise the install name is retained. Differing target names use the existing alias convention in `raw` and `attributes.declared_name`.

The `js-pnpm-lock` analyzer extracts package-store references using lockfile schema v5 `/name/version`, v6 `/name@version`, and v9 `name@version` keys. In v5 and v6 it also normalizes registry-qualified keys using their matching package-store name and exact version. Scoped names remain intact. Importer references retain the explicit registry host. Deduplicated store references retain it when all keys agree. Root importer and legacy top-level resolutions separate selected versions from peer context, normalize alias target names while retaining declared names, and classify link/file paths without a selected version. Workspace declarations resolved through links retain workspace origin. Package-store references are deduplicated against normalized root dependency identities.

The `js-bun-lock` analyzer extracts package tuples from Bun text lockfiles with an explicit `lockfileVersion` from 0 through 3. It reads names and selected versions from the first tuple value, including scoped names and nested package keys. Workspace and tarball references retain their locator in the version field. Root workspace declarations supply source groups. Binary `bun.lockb` files are selector-only.

In [sbt project files](docs/dependency-reference.md#sbt-project-files), Deplens can recognize JVM AutoPlugin settings and name build plugins whose versions come from system properties. In sbt builds, plugin files and `project/Dependencies.scala`, a dependency version can refer to an earlier literal `val` in the same file. Module declarations with symbolic versions retain their literal Maven names. In `build.sbt`, literal Scala 2 version settings identify the implicit Scala library when no custom library or distribution setting is present.

The Clojure reader treats regex literals as opaque values and skips forms discarded with `#_`. It reads annotated dependency forms while ignoring the metadata itself.

The `java` analyzer reads `pom.xml`, named `*.pom.xml` files and published `*.pom` files. It reports the declared parent POM as a build dependency. It inventories dependencies, managed dependencies, build plugins, managed plugins, and reporting plugins at the project and profile level. It also reads dependencies declared inside build and managed plugins, and project build extensions. It reads annotation processor paths from the Maven Compiler Plugin and artifact items from the Maven Dependency Plugin, including execution configurations. Direct dependencies can take their version from matching project or profile dependency management. Directory scans include dependencies inherited from local parent POMs, record where each was declared, and apply local dependency management and inherited properties. Profile references retain their ID and activation declarations without evaluating profile activity. See [Maven profiles](docs/dependency-reference.md#maven-profiles) for groups, attributes, and property handling.

Maven core extensions in `.mvn/extensions.xml`, Animal Sniffer API signatures and Maven Site report plugins contribute build dependencies.

Spring Boot Maven plugin image configuration contributes builder images, run images and external buildpacks as build dependencies. Output images and buildpacks bundled in the builder are excluded.

POMs and their local parents also support Maven's built-in HTML 4 named entities, such as `&ndash;` and `&copy;`. Unknown entity references still produce a parse error.

The `python-pyproject` analyzer records the interpreter constraints from `project.requires-python` and `tool.poetry.dependencies.python`. It reads development requirements from uv, PDM and Hatch environments. It extracts named Poetry dependencies from the main table, named groups, and the legacy development table. It also follows explicit setuptools dynamic dependency files within the scan root. Unreadable or unsupported dynamic declarations produce incomplete extraction diagnostics. The `python-setup-py` and `python-skbuild` analyzers identify build and test dependencies from `setup_requires` and `tests_require`. The `python-setup-py` analyzer extracts literal lists and tuples, plus explicit list conversions of locally bound sets and set unions. It can recover requirements from unpacked sets, literal dictionary lookups and simple extra groups built from dictionary items. The analyzer also reads selected entries from static requirement tables and independently readable extras alongside combined groups. It can also recover literal parts of concatenated lists and local setup option dictionaries. These nested expressions retain partial extraction diagnostics. See [Python declarations](docs/extraction-notes.md#python-declarations) for supported syntax and limits.

For `setup.py`, Deplens can recover dependency lists selected from literal dictionaries and lists assigned to fields of a local `setup(**options)` dictionary. It can also follow conditional, pipe-separated requirement tables through tuple returns and list additions. These partial results retain a diagnostic for unresolved expressions.

The `go-mod` analyzer reports Go language requirements and toolchain suggestions in build scope. It records matching module or local directory replacements on the declared requirement. If full parsing fails, valid header requirements can still be reported with a diagnostic.

The `haskell-stack-lock` analyzer extracts resolved Hackage versions from plain package coordinates and coordinates with a SHA-256 digest and size in `stack.yaml.lock`. See [Stack lockfile packages](docs/dependency-reference.md#stack-lockfile-packages) for the output fields.

The `go-sum` analyzer emits one Go reference per distinct module path and version. Archive and `/go.mod` checksum records collapse into the same reference, including versions with only a `/go.mod` record. Module path suffixes and distinct versions remain intact. These references provide integrity evidence, not the selected build list.

The `kubernetes-images` analyzer extracts literal runtime images from Kubernetes workloads and PodTemplates, OpenShift Templates and DeploymentConfigs, agent Sandboxes and SandboxTemplates, Argo Rollouts and workflow templates, KubeVela applications, NVIDIA Dynamo deployments and Grove pod cliques in YAML or JSON. For custom KubeVela components it follows direct image bindings in local Deployment, CloneSet and Argo Rollout definitions. It recognizes KubeVela workflow images and Nocalhost development presets. It reads literal images from KubeVela component and trait outputs, rendered KubeVela workloads and standalone resource lists. It reads SparkApplication images in Airflow SparkKubernetesOperator templates. It reads kind node images, operator ClusterServiceVersion images and Talos machine and component images. It also extracts Tekton step, sidecar and StepAction images as build dependencies.

For templated workloads, a supported default kind or two supported branches with the same pod path can identify a source even when all container images are supplied at runtime.
It detects runtime images in kOps, Agones, MinIO, Ray, Numaflow, Numaplane, KServe, Knative, Spark, Rook Ceph and NemoClaw resources. It also reads KubeVirt container disks and pinned OpenSandbox release images. Operator Framework Scorecard images have test scope.
The detector reads one level of YAML in kOps manifest tasks, Argo resource templates, Katib configuration and KRM function annotations. It also reads required workload objects in Open Cluster Management policies.

Supported workloads also include OpenKruise CloneSet, DaemonSet, StatefulSet and SidecarSet, OpenSandbox Pool and BatchSandbox, SpotDeployment, StrimziPodSet, Fission Environment and DevWorkspace. KubeVela sidecar and init-container traits can declare additional images.

The detector also reads Crossplane Provider OCI packages, Flux ImageRepository names, CloudNativePG ClusterImageCatalog entries and images for Prometheus, Alertmanager, HumioCluster, RabbitmqCluster and ax.io Task. Supported Pod templates include KEDA ScaledJob, OpenKruise BroadcastJob and AdvancedCronJob, Grafana and Argo Experiment.

Skaffold v2–v4 configurations support local build, test and Helm image references, including directly required local modules. Skaffold v4 also supports custom action and verification containers.

Kubernetes Pod specs support Go build imports in `ko://` images. GitOps detection includes Flux buckets and recognizes templated Flux Git and Rancher Helm URLs as unresolved sources.

Kubernetes images with a literal repository and a variable tag or an incomplete SHA-256 digest retain the repository name without a resolved version.

Kubernetes template recovery supports standalone Helm block comments and conditional CronJob API headers. The Istio proxy placeholder `auto` remains unresolved.

The Kubernetes detector reads OceanBase OBCluster and RunwayKubernetesService images. It preserves literal image names when a dotted template field supplies the tag and leaves the version unresolved.

The Kubernetes detector recognizes Argo executor plugins, artifact drivers and direct workflow label references. It also reads images in Pods and Deployments created or applied by Chainsaw tests.

The Kubernetes detector reads k3d node images, Jib base images, KubeVirt kernel and disk images, JobSet pods, legacy OpenShift templates and image fields in Carvel, Couchbase, RedisFailover, Knative, Spark, Flink, Envoy, Prometheus, Crossplane, CloudNativePG, OpenSandbox, SQL Server, Opstrace, Fairway, Argo Dataflow and gRPC load tests.

For custom KubeVela components the scanner checks nearby ComponentDefinition files for a direct mapping from an image parameter to a Deployment container.

The Kubernetes detector also reads operator images and nested pod templates for KServe, MLService, Elasticsearch, Dynamo, Cloud Run, Traefik, MilvusCluster, Tailscale, Infinispan, Volcano, Argo AnalysisRun, SandboxPool, ax.io Workspace, TFJob, Framework, Crossplane, LeaderWorkerSet, AgentgatewayParameters, GovernedAgent, RunnerDeployment, RedisFailover and RunwayService.

The Kubernetes detector reads OCI URLs from Higress WasmPlugin and Flux OCIRepository, plus images in PodList, legacy OpenShift DeploymentConfig, CloudNativePG, OpenTelemetry, OLM catalogs (including ConfigMap entries), OpenShift templates with parameterized workload kinds, ClickHouse, Milvus, KServe, Kanister, Zeabur, KubeVela applications and revisions (including task, daemon, statefulset, embedded workloads and explicit Nocalhost development images), ax.io task profiles, Chaos Mesh and Argo inline workflows.

The detector can recover Pod and workload images in `templates/` directories or manifests starting with `apiVersion` or `kind`. It handles single-line template actions and uppercase bracket placeholders such as `[PROJECT]`. It marks recovered literal images as partial and assigns test scope to Helm test hooks. When all images are templated, it reports the source with an extraction warning and no package references.

The `snapcraft` analyzer reads literal Debian packages in each named part of `snapcraft.yaml`. The source group records the full field path. Entries in `build-packages` have build scope and entries in `stage-packages` have runtime scope. Conditional entries produce an incomplete extraction diagnostic.

| Detector ID | Form | Roles | Analyzer | Capabilities |
| --- | --- | --- | --- | --- |
| `python-requirements` | `requirements` | `declaration, constraint` | `py-requirements` | select, recognize, extract, normalize |
| `python-requirements-dir` | `requirements` | `declaration, constraint` | `py-requirements` | select, recognize, extract, normalize |
| `python-compiled-requirements-lock` | `lockfile` | `resolution, integrity` | `py-requirements` | select, recognize, extract, normalize |
| `python-uv` | `lockfile` | `resolution, integrity` | `uv-lock` | select, recognize, extract, normalize |
| `python-poetry-lock` | `lockfile` | `resolution, integrity` | `poetry-lock` | select, recognize, extract, normalize |
| `python-pipfile-lock` | `lockfile` | `resolution, integrity` | `pipfile-lock` | select, recognize, extract, normalize |
| `python-pdm-lock` | `lockfile` | `resolution, integrity` | `pdm-lock` | select, recognize, extract, normalize |
| `python-pylock` | `lockfile` | `resolution, integrity` | `pylock` | select, recognize, extract, normalize |
| `python-pixi` | `manifest` | `declaration, constraint` | `pixi-manifest` | select, recognize, extract Conda and PyPI declarations |
| `python-pixi-lock` | `lockfile` | `resolution, integrity` | `pixi-lock` | select, recognize, extract selected PyPI artifacts (schema 7), normalize |
| `python-conda-lock` | `lockfile` | `resolution, integrity` | `yaml` | select, recognize, assess-presence |
| `python-conda-env-alt` | `manifest` | `declaration, constraint` | `conda-environment` | select, recognize, extract, normalize, relate |
| `home-assistant` | `manifest` | `declaration, constraint` | `home-assistant` | select, recognize, extract, normalize, relate |
| `python-pyproject` | `manifest` | `declaration, constraint` | `python-pyproject` | select, recognize, extract, normalize |
| `python-conda-environment` | `manifest` | `declaration, constraint` | `conda-environment` | select, recognize, extract, normalize, relate |
| `python-pipfile` | `manifest` | `declaration, constraint` | `pipfile` | select, recognize, extract, normalize, relate |
| `python-setup-py` | `manifest` | `declaration, constraint` | `python` | select, recognize, extract, normalize |
| `python-skbuild` | `manifest` | `declaration, constraint` | `python` | select, recognize, extract, normalize |
| `python-setup-cfg` | `manifest` | `declaration, constraint` | `ini` | select, recognize, extract, normalize |
| `python-constraints` | `constraint-file` | `constraint` | `py-requirements` | select, recognize, extract, normalize |
| `js` | `manifest` | `declaration, constraint` | `package-json` | select, recognize, extract, normalize, relate |
| `js-bower` | `manifest` | `declaration, constraint` | `bower` | select, recognize, extract, normalize, relate |
| `js-npm-shrinkwrap` | `lockfile` | `resolution, integrity` | `package-lock` | select, recognize, extract, normalize |
| `js-npm-lock` | `lockfile` | `resolution, integrity` | `package-lock` | select, recognize, extract, normalize |
| `js-yarn` | `lockfile` | `resolution, integrity` | `yarn-lock` | select, recognize, extract, normalize |
| `js-pnpm-lock` | `lockfile` | `resolution, integrity` | `pnpm-lock` | select, recognize, extract, normalize |
| `js-bun-lock` | `lockfile` | `resolution, integrity` | `bun-lock` | select, recognize, extract, normalize |
| `js-bun-lockb` | `lockfile` | `resolution, integrity` | — | select |
| `deno-lock` | `lockfile` | `resolution, integrity` | `deno-lock` | select, recognize, extract, normalize, relate |
| `deno-json` | `manifest` | `declaration, constraint` | `deno-json` | select, recognize, assess-presence, extract, normalize, relate |
| `deno-jsonc` | `manifest` | `declaration, constraint` | `deno-jsonc` | select, recognize, assess-presence, extract, normalize, relate |
| `js-pnp` | `vendored-file` | `inventory, resolution` | — | select |
| `js-pnpm-workspace` | `workspace-definition` | `workspace, configuration` | `pnpm-workspace` | select, recognize, extract, normalize, relate |
| `js-npmrc` | `tool-config` | `configuration` | — | select |
| `js-yarnrc` | `tool-config` | `configuration` | — | select |
| `js-importmap` | `manifest` | `declaration, constraint` | `importmap` | select, recognize, extract, normalize, relate |
| `java` | `manifest` | `declaration, constraint` | `maven-pom` | select, recognize, extract, normalize, relate |
| `java-gradle-lockfile` | `lockfile` | `resolution, integrity` | `gradle-lock` | select, recognize, extract, normalize, relate |
| [`java-gradle`](docs/dependency-reference.md#gradle-version-variables) | `build-definition` | `declaration, constraint, configuration` | `gradle-build` | select, recognize, extract, normalize, relate |
| [`java-gradle-kts`](docs/dependency-reference.md#gradle-version-variables) | `build-definition` | `declaration, constraint, configuration` | `gradle-build` | select, recognize, extract, normalize, relate |
| `java-gradle-settings` | `workspace-definition` | `workspace, configuration` | `gradle-build` | select, recognize, extract, normalize, relate |
| `java-gradle-settings-kts` | `workspace-definition` | `workspace, configuration` | `gradle-build` | select, recognize, extract, normalize, relate |
| `java-gradle-script` | `build-definition` | `declaration, constraint, configuration` | `gradle-script` | select, recognize, extract, normalize, relate |
| `java-gradle-verification-metadata` | `checksum-file` | `integrity, configuration` | `gradle-verification-metadata` | select, recognize, extract, normalize |
| `java-gradle-properties` | `version-catalog` | `constraint` | `gradle-project-properties` | select, recognize, extract, normalize, relate |
| `java-gradle-buildsrc` | `version-catalog` | `declaration, constraint` | `gradle-buildsrc` | select, recognize, extract, normalize, relate |
| `java-gradle-version-catalog` | `version-catalog` | `declaration, constraint` | `gradle-version-catalog` | select, recognize, extract, normalize, relate |
| `java-gradle-wrapper` | `tool-config` | `configuration` | `gradle-wrapper` | select, recognize, extract, normalize, relate |
| `java-maven-extensions` | `manifest` | `declaration, constraint` | `maven-extensions` | select, recognize, extract, normalize, relate |
| `java-maven-wrapper` | `tool-config` | `configuration` | `maven-wrapper` | select, recognize, extract Maven repository, Apache archive and wrapper URLs and literal wrapper versions, normalize, relate |
| `java-maven-wrapper-script` | `tool-config` | `configuration` | `maven-wrapper-script` | select, recognize, extract Maven Wrapper script version |
| `meteor-package` | `manifest` | `declaration, constraint` | `meteor-package` | select, recognize, extract npm dependencies from Meteor package definitions |
| `kotlin-script` | `manifest` | `declaration, constraint` | `kotlin-script` | select, recognize, extract Maven dependencies from Kotlin script annotations |
| `scala-sbt-build` | `build-definition` | `declaration, constraint, configuration` | `scala-sbt-build` | select, recognize, extract, normalize, relate |
| `scala-sbt-plugins` | `build-definition` | `declaration, constraint, configuration` | `scala-sbt-build` | select, recognize, extract, normalize, relate |
| `scala-sbt-dependencies` | `build-definition` | `declaration, constraint, configuration` | `scala-sbt-build` | select, recognize, extract, normalize, relate |
| `scala-sbt-auto-plugin` | `build-definition` | `configuration, constraint` | `scala-sbt-auto-plugin` | select, recognize |
| `scala-sbt-build-props` | `tool-config` | `configuration` | `scala-sbt-properties` | select, recognize, extract, normalize, relate |
| `scala-mill` | `build-definition` | `declaration, constraint, configuration` | `scala-mill` | select, recognize, extract, normalize, relate |
| `java-ant-build` | `build-definition` | `declaration, constraint, configuration` | `java-ant` | select, recognize, extract, normalize, relate |
| `java-ivy` | `manifest` | `declaration, constraint` | `java-ivy` | select, recognize, extract, normalize, relate |
| `java-ivy-settings` | `tool-config` | `configuration` | — | select |
| `ruby-gemfile` | `manifest` | `declaration, constraint` | `gemfile` | select, recognize, extract, normalize, relate |
| `ruby-gemfile-lock` | `lockfile` | `resolution, integrity` | `gemfile-lock` | select, recognize, extract, normalize, relate |
| `ruby-gemspec` | `manifest` | `declaration, constraint` | `gemspec` | select, recognize, extract, normalize, relate |
| `ruby-appraisal` | `manifest` | `declaration, constraint` | — | select |
| `xcodegen` | `manifest` | `declaration, constraint` | `xcodegen` | select, recognize, extract local and Git Swift packages |
| `swift-package` | `manifest` | `declaration, constraint` | `swift-package` | select, recognize, assess-presence, extract, normalize, relate |
| `ios-podfile` | `manifest` | `declaration, constraint` | `ios-podfile` | select, recognize, extract, normalize, relate |
| `ios-cartfile` | `manifest` | `declaration, constraint` | `ios-cartfile` | select, recognize, assess-presence, extract, normalize, relate |
| `ios-podspec` | `manifest` | `declaration, constraint` | `ios-podspec` | select, recognize, extract, normalize, relate |
| `ios-cartfile-resolved` | `lockfile` | `resolution, integrity` | `ios-cartfile-resolved` | select, recognize, assess-presence, extract, normalize, relate |
| `php-composer` | `manifest` | `declaration, constraint` | `composer-manifest` | select, recognize, extract, normalize, relate |
| `php-composer-lock` | `lockfile` | `resolution, integrity` | `composer-lock` | select, recognize, extract, normalize |
| `dart-pubspec` | `manifest` | `declaration, constraint` | `dart-pubspec` | select, recognize, assess-presence, extract, normalize, relate, including Dart SDK constraints |
| `dart-pubspec-lock` | `lockfile` | `resolution, integrity` | `dart-pubspec-lock` | select, recognize, assess-presence, extract, normalize, relate |
| `erlang-rebar-config` | `manifest` | `declaration, constraint` | `erlang-rebar-config` | select, recognize, extract, normalize, relate |
| `erlang-rebar-lock` | `lockfile` | `resolution, integrity` | `erlang-rebar-lock` | select, recognize, extract, normalize, relate |
| `clojure-deps-edn` | `manifest` | `declaration, constraint` | `clojure-deps-edn` | select, recognize, extract, normalize, relate |
| `clojure-project-clj` | `manifest` | `declaration, constraint` | `clojure-project-clj` | select, recognize, extract, normalize, relate |
| `clojure-boot` | `manifest` | `declaration, constraint` | `clojure-boot` | select, recognize, extract, normalize, relate |
| `haskell-stack` | `manifest` | `declaration, constraint` | `haskell-stack` | select, recognize, extract, normalize, relate |
| `haskell-stack-lock` | `lockfile` | `resolution, integrity` | `haskell-stack-lock` | select, recognize, extract, normalize, relate |
| `haskell-cabal-project` | `manifest` | `declaration, constraint` | — | select |
| `haskell-cabal-project-freeze` | `lockfile` | `resolution, integrity` | `haskell-cabal-project-freeze` | select, recognize, extract, normalize, relate |
| `haskell-cabal` | `manifest` | `declaration, constraint` | `haskell-cabal` | select, recognize, extract, normalize, relate |
| `haskell-package-yaml` | `manifest` | `declaration, constraint` | `haskell-package-yaml` | select, recognize, extract, normalize, relate |
| `dotnet-packages-config` | `manifest` | `declaration, constraint` | `dotnet-packages-config` | select, recognize, extract, normalize, relate |
| `dotnet-packages-lock` | `lockfile` | `resolution, integrity` | `dotnet-packages-lock` | select, recognize, extract, normalize, relate |
| `dotnet-deps-json` | `manifest` | `resolution, inventory` | `dotnet-deps-json` | select, recognize, extract, normalize |
| `dotnet-directory-packages-props` | `version-catalog` | `declaration, constraint` | `dotnet-central-packages` | select, recognize, extract, normalize, relate |
| `dotnet-paket-dependencies` | `requirements` | `declaration, constraint` | `dotnet-paket-dependencies` | select, recognize, extract, normalize, relate |
| `dotnet-paket-lock` | `lockfile` | `resolution, integrity` | `dotnet-paket-lock` | select, recognize, extract, normalize, relate |
| `dotnet-fsproj` | `build-definition` | `declaration, constraint, configuration` | `dotnet-project` | select, recognize, extract, normalize, relate |
| `dotnet-vbproj` | `build-definition` | `declaration, constraint, configuration` | `dotnet-project` | select, recognize, extract, normalize, relate |
| `dotnet-directory-build` | `build-definition` | `declaration, constraint, configuration` | `dotnet-project` | select, recognize, extract, normalize, relate |
| `dotnet-msbuild-packages` | `build-definition` | `declaration, constraint, configuration` | `dotnet-central-packages` | select, recognize, extract, normalize, relate |
| `dotnet-paket-references` | `requirements` | `declaration, constraint` | `dotnet-paket-references` | select, recognize, extract, normalize, relate |
| [`dotnet-global-json`](docs/dependency-reference.md#dotnet-globaljson) | `tool-config` | `configuration, constraint` | `dotnet-global-json` | extract .NET SDK and MSBuild SDK constraints |
| [`dotnet-tools-manifest`](docs/dependency-reference.md#dotnet-local-tools) | `manifest` | `declaration, constraint` | `dotnet-tools-manifest` | extract local NuGet tool constraints |
| `go-mod` | `manifest` | `declaration, constraint, resolution` | `go-mod` | select, recognize, extract, normalize |
| `go-sum` | `checksum-file` | `integrity` | `go-sum` | select, recognize, extract, normalize |
| `go-work` | `workspace-definition` | `workspace, configuration` | — | select |
| `go-gopkg-toml` | `manifest` | `declaration, constraint` | `go-gopkg-toml` | select, recognize, extract, normalize, relate |
| `go-glide-yaml` | `manifest` | `declaration, constraint` | `go-glide-yaml` | select, recognize, assess-presence, extract, normalize, relate |
| `go-godep` | `manifest` | `declaration, constraint` | — | select |
| `rust-cargo` | `manifest` | `declaration, constraint` | `cargo-manifest` | select, recognize, extract, normalize, relate |
| `rust-cargo-lock` | `lockfile` | `resolution, integrity` | `cargo-lock` | select, recognize, extract, normalize |
| `rust-cargo-config` | `tool-config` | `configuration` | — | select |
| `go-gopkg-lock` | `lockfile` | `resolution, integrity` | `go-gopkg-lock` | select, recognize, assess-presence, extract, normalize, relate |
| `go-glide-lock` | `lockfile` | `resolution, integrity` | `go-glide-lock` | select, recognize, extract, normalize, relate |
| `dotnet-csproj` | `build-definition` | `declaration, constraint, configuration` | `dotnet-project` | select, recognize, extract, normalize, relate |
| `cpp-conanfile` | `manifest` | `declaration, constraint` | `conanfile` | select, recognize, extract, normalize, relate |
| `cpp-conan-lock` | `lockfile` | `resolution, integrity` | `conan-lock` | select, recognize, extract, normalize, relate |
| `cpp-vcpkg` | `manifest` | `declaration, constraint` | `vcpkg` | select, recognize, extract, normalize, relate |
| `cpp-cmake` | `build-definition` | `declaration, constraint, configuration` | — | select |
| `cpp-conanfile-py` | `manifest` | `declaration, constraint` | `conanfile-py` | select, recognize, extract, normalize, relate |
| `cpp-vcpkg-config` | `tool-config` | `configuration` | `vcpkg-configuration` | select, recognize, extract, normalize, relate |
| `cpp-meson` | `build-definition` | `declaration, constraint, configuration` | `meson` | select, recognize, extract, normalize, relate |
| `cpp-autotools` | `build-definition` | `declaration, constraint, configuration` | — | select |
| `cpp-cmake-modules` | `build-definition` | `declaration, constraint, configuration` | — | select |
| `cpp-meson-wrap` | `build-definition` | `declaration, constraint, configuration` | — | select |
| `swift-package-resolved` | `lockfile` | `resolution, integrity` | `swift-package-resolved` | select, recognize, assess-presence, extract, normalize, relate |
| `ios-podfile-lock` | `lockfile` | `resolution, integrity` | `ios-podfile-lock` | select, recognize, assess-presence, extract, normalize, relate |
| `elixir-mix` | `manifest` | `declaration, constraint` | `elixir-mix` | select, recognize, extract, normalize, relate |
| `elixir-mix-lock` | `lockfile` | `resolution, integrity` | `elixir-mix-lock` | select, recognize, assess-presence, extract, normalize |
| `julia-project` | `manifest` | `declaration, constraint` | `julia-project` | select, recognize, assess-presence, extract, normalize, relate |
| `julia-manifest` | `lockfile` | `resolution, integrity` | `julia-manifest` | select, recognize, assess-presence, extract, normalize |
| `perl-cpanfile` | `manifest` | `declaration, constraint` | `perl-cpanfile` | select, recognize, extract, normalize, relate |
| `perl-cpanfile-snapshot` | `lockfile` | `resolution, integrity` | `perl-cpanfile-snapshot` | select, recognize, assess-presence, extract, normalize, relate |
| `perl-makefile-pl` | `build-definition` | `declaration, constraint, configuration` | `perl-makefile-pl` | select, recognize, assess-presence, extract, normalize, relate |
| `perl-build-pl` | `build-definition` | `declaration, constraint, configuration` | `perl-build-pl` | select, recognize, assess-presence, extract, normalize, relate |
| `perl-meta` | `manifest` | `declaration, constraint` | — | select |
| `perl-dist-ini` | `tool-config` | `configuration` | — | select |
| `raku-meta` | `manifest` | `declaration, constraint` | `raku-meta` | select, recognize, extract, normalize, relate |
| `r-renv-lock` | `lockfile` | `resolution, integrity` | `r-renv-lock` | select, recognize, extract, normalize |
| `r-packrat-lock` | `lockfile` | `resolution, integrity` | — | select |
| `lua-rockspec` | `manifest` | `declaration, constraint` | `lua-rockspec` | select, recognize, extract, normalize, relate |
| `zig-build-zon` | `manifest` | `declaration, constraint` | `zig-build-zon` | select, recognize, extract, normalize, relate |
| `zig-build` | `build-definition` | `declaration, constraint, configuration` | — | select |
| `nim-nimble` | `manifest` | `declaration, constraint` | — | select |
| `ocaml-opam` | `manifest` | `declaration, constraint` | `ocaml-opam` | select, recognize, extract, normalize, relate |
| `ocaml-opam-locked` | `lockfile` | `resolution` | — | select |
| `ocaml-dune-project` | `workspace-definition` | `workspace, configuration` | `ocaml-dune-project` | select, recognize, extract, normalize, relate |
| `ocaml-esy` | `manifest` | `declaration, constraint` | `ocaml-esy` | select, recognize, extract, normalize, relate |
| `crystal-shard` | `manifest` | `declaration, constraint` | `crystal-shard` | select, recognize, assess-presence, extract, normalize, relate |
| `crystal-shard-lock` | `lockfile` | `resolution, integrity` | `crystal-shard-lock` | select, recognize, extract, normalize, relate |
| `gleam` | `manifest` | `declaration, constraint` | `gleam` | select, recognize, assess-presence, extract, normalize, relate |
| [`gleam-manifest`](docs/dependency-reference.md#gleam-lockfiles) | `lockfile` | `resolution, integrity` | `gleam-manifest` | extract locked Hex versions |
| `fortran-fpm` | `manifest` | `declaration, constraint` | `fortran-fpm` | select, recognize, extract, normalize, relate |
| `vlang` | `manifest` | `declaration, constraint` | `vlang` | select, recognize, extract, normalize, relate |
| `helm-chart` | `deployment-definition` | `declaration, configuration` | `helm-chart` | select, recognize, extract, normalize, relate |
| `helm-requirements` | `requirements` | `declaration, constraint` | `helm-requirements` | select, recognize, extract, normalize, relate |
| [`ansible-tasks`](docs/dependency-reference.md#ansible-task-images) | `automation-definition` | `configuration, usage` | `ansible-tasks` | extract Docker and AWX task images |
| `ansible-requirements` | `requirements` | `declaration, constraint` | `ansible-galaxy` | select, recognize, extract Galaxy names and explicit Git sources, normalize, relate |
| `ansible-galaxy` | `manifest` | `declaration, constraint` | `ansible-galaxy` | select, recognize, extract, normalize, relate |
| `buf` | `manifest` | `declaration, constraint` | `buf` | select, recognize, extract, normalize, relate |
| [`homebrew-formula`](docs/dependency-reference.md#homebrew-formulae) | `manifest` | `declaration, constraint` | `homebrew-formula` | select, recognize, extract, normalize, relate |
| `homebrew-brewfile` | `manifest` | `declaration, constraint` | `homebrew-brewfile` | select, recognize, extract, normalize, relate |
| `jsonnet-bundler` | `manifest` | `declaration, constraint` | `jsonnet-bundler` | select, recognize, extract, normalize, relate |
| `google-cloud-build` | `automation-definition` | `configuration, usage` | `google-cloud-build` | select, recognize, extract literal step images, normalize |
| `devcontainer` | `tool-config` | `configuration, usage` | `devcontainer` | select, recognize, extract images, OCI features and explicit tool versions |
| [`fvm`](docs/dependency-reference.md#flutter-version-manager) | `tool-config` | `configuration, constraint` | `fvm` | select, recognize, extract Flutter SDK versions and channels |
| [`scalafmt`](docs/dependency-reference.md#scalafmt) | `tool-config` | `configuration, constraint` | `scalafmt` | select, recognize, extract Scalafmt tool version |
| `unity-editor` | `tool-config` | `configuration, constraint` | `unity-editor` | select, recognize, extract Unity Editor version and matching revision |
| `tool-version-file` | `tool-config` | `configuration, constraint` | `tool-version-file` | select, recognize, extract numeric Node, Python, Ruby, Bun, Terraform and Bazel versions plus Rust toolchain channels |
| [`jenkins-plugins`](docs/dependency-reference.md#jenkins-plugins) | `manifest` | `declaration, constraint` | `jenkins-plugins` | select, recognize and extract Jenkins plugin lists |
| [`asdf-tools`](docs/dependency-reference.md#asdf-tools) | `tool-config` | `configuration, constraint` | `asdf-tools` | select, recognize and extract literal tool selectors |
| [`mise-lock`](docs/dependency-reference.md#mise-tools) | `lockfile` | `resolution` | `mise-lock` | extract backend identities and locked tool versions |
| [`mise-tools`](docs/dependency-reference.md#mise-tools) | `tool-config` | `configuration, constraint` | `mise-tools` | select, recognize and extract literal string and table version selectors |
| [`mise-config`](docs/dependency-reference.md#mise-tools) | `tool-config` | `configuration, constraint` | `mise-tools` | extract tool selectors from `mise/config.toml` |
| [`mise-dot-config`](docs/dependency-reference.md#mise-tools) | `tool-config` | `configuration, constraint` | `mise-tools` | extract tool selectors from `.mise/config.toml` |
| `terraform-lock` | `lockfile` | `resolution, integrity` | `terraform-lock` | select, recognize, extract, normalize, relate |
| `unity-packages-manifest` | `manifest` | `declaration, constraint` | `json` | select, recognize, assess-presence |
| `unity-packages-lock` | `lockfile` | `resolution, integrity` | — | select |
| `snapcraft` | `build-definition` | `declaration, configuration` | `snapcraft` | select, recognize, extract, normalize, relate |
| `docker-dockerfile` | `deployment-definition` | `declaration, configuration` | `dockerfile` | select, recognize, extract, normalize, relate |
| `kustomize-images` | `deployment-definition` | `declaration, configuration` | `kustomize-images` | select, recognize, extract, normalize, relate |
| `pulumi-project` | `deployment-definition` | `declaration, configuration` | `pulumi-project` | select, recognize, extract, relate |
| `gitops-sources` | `deployment-definition` | `declaration, configuration` | `gitops-sources` | select, recognize, extract, normalize, relate |
| `skaffold-images` | `deployment-definition` | `declaration, configuration` | `skaffold-images` | select, recognize, extract, normalize, relate |
| [`cloudformation-images`](docs/dependency-reference.md#cloudformation-container-images) | `deployment-definition` | `declaration, configuration` | `cloudformation-images` | extract literal container images in supported AWS resource properties |
| `kubernetes-images` | `deployment-definition` | `declaration, configuration` | `kubernetes-images` | select, recognize, extract, normalize, relate |
| `helm-values` | `deployment-definition` | `declaration, configuration` | `helm-values` | select, recognize, extract, normalize, relate |
| [`renovate-config`](docs/dependency-reference.md#renovate-presets) | `tool-config` | `configuration, declaration` | `renovate-config` | extract Git repository presets from extends in JSON, JSONC and a JSON5 subset |
| [`devbox`](docs/dependency-reference.md#devbox) | `tool-config` | `configuration, constraint` | `devbox` | extract Devbox packages and literal flake selectors |
| [`quadlet`](docs/dependency-reference.md#podman-quadlet) | `deployment-definition` | `declaration, configuration` | `quadlet` | extract container images and local unit references |
| `docker-compose` | `deployment-definition` | `declaration, configuration` | `docker-compose` | extract images from modern and legacy top-level services and [conditional defaults](docs/dependency-reference.md#compose-variants) |
| `docker-compose-directory` | `deployment-definition` | `declaration, configuration` | `docker-compose` | extract images and [conditional defaults](docs/dependency-reference.md#compose-variants) |
| `github-actions-action` | `automation-definition` | `configuration, usage` | `github-actions-action` | select, recognize, extract, normalize, relate |
| `forgejo-actions-workflow` | `automation-definition` | `configuration, usage` | `github-actions-workflow` | select, recognize, extract, normalize, relate |
| `gitea-actions-workflow` | `automation-definition` | `configuration, usage` | `github-actions-workflow` | select, recognize, extract, normalize, relate |
| `github-actions-example` | `automation-definition` | `configuration, usage` | `github-actions-workflow` | select, recognize, extract, normalize, relate |
| `github-actions-template` | `automation-definition` | `configuration, usage` | `github-actions-workflow` | select, recognize, extract, normalize, relate |
| `github-actions-nested` | `automation-definition` | `configuration, usage` | `github-actions-workflow` | select, recognize, extract, normalize, relate |
| `github-actions-workflow` | `automation-definition` | `configuration, usage` | `github-actions-workflow` | select, recognize, extract, normalize, relate |
| `github-actions-lock` | `lockfile` | `resolution, integrity` | `github-actions-lock` | select, recognize, extract, normalize |
| [`droneci`](docs/dependency-reference.md#drone-ci) | `automation-definition` | `configuration, usage` | `droneci` | extract pipeline container images |
| [`woodpecker`](docs/dependency-reference.md#woodpecker-ci) | `automation-definition` | `configuration, usage` | `woodpecker` | extract workflow container images |
| [`woodpecker-workflow`](docs/dependency-reference.md#woodpecker-ci) | `automation-definition` | `configuration, usage` | `woodpecker` | extract images from files in `.woodpecker/` |
| `buildkite-pipeline` | `automation-definition` | `configuration, usage` | `buildkite-pipeline` | select, recognize, extract GitHub plugin references |
| `circleci` | `automation-definition` | `configuration, usage` | `circleci` | select, recognize, extract Docker images and external orbs in main and nested CircleCI configs |
| `travis-ci` | `automation-definition` | `configuration, usage` | `travis-ci` | select, recognize, extract npm commands and Node.js selectors |
| `gitlab-ci` | `automation-definition` | `configuration, usage` | `gitlab-ci` | select, recognize, extract images, installs and [project and component includes](docs/dependency-reference.md#gitlab-ci-components), normalize, relate |
| `gitlab-ci-fragment` | `automation-definition` | `configuration, usage` | `gitlab-ci` | select, recognize, extract images, installs and [project and component includes](docs/dependency-reference.md#gitlab-ci-components), normalize, relate |
| `gitlab-ci-directory` | `automation-definition` | `configuration, usage` | `gitlab-ci` | extract images, installs and includes under `gitlab-ci/` |
| `gitlab-ci-hidden-directory` | `automation-definition` | `configuration, usage` | `gitlab-ci` | extract images, installs and includes under `.gitlab-ci/` |
| `gitlab-ci-parts` | `automation-definition` | `configuration, usage` | `gitlab-ci` | extract images, installs and includes under `.gitlab-ci.d/` |
| `gitlab-ci-config` | `automation-definition` | `configuration, usage` | `gitlab-ci` | require a valid component under `gitlab-ci-config/`, extract images, installs and [project and component includes](docs/dependency-reference.md#gitlab-ci-components), normalize, relate |
| `gitlab-ci-components` | `automation-definition` | `configuration, usage` | `gitlab-ci` | require a valid component under `ci/`, extract images, installs and [project and component includes](docs/dependency-reference.md#gitlab-ci-components), normalize, relate |
| `bazel-workspace` | `workspace-definition` | `workspace, configuration` | `bazel-workspace` | select, recognize, extract literal GitHub archives and Maven artifacts |
| `bazel-module` | `manifest` | `declaration, constraint` | `bazel-module` | select, recognize, extract, normalize, relate |
| `bazel-module-lock` | `lockfile` | `resolution, integrity` | — | select |
| `bazel-build-file` | `build-definition` | `declaration, constraint, configuration` | — | select |
| `bazel-archive-macro` | `build-definition` | `declaration, constraint, configuration` | `bazel-archive-macro` | recognize and extract literal GitHub archives and Maven artifacts in Starlark macros |
| `bazel-third-party-bzl` | `build-definition` | `declaration, constraint, configuration` | — | select |
| `js-nx` | `tool-config` | `configuration` | — | select |
| `js-lerna` | `tool-config` | `configuration` | — | select |
| `js-rush` | `tool-config` | `configuration` | — | select |
| `rush-common-versions` | `constraint-file` | `constraint` | — | select |
| `js-turbo` | `tool-config` | `configuration` | — | select |
| `pants-config` | `tool-config` | `configuration` | `pants-config` | select, recognize, assess-presence, extract, normalize, relate |
| `pants-jvm-build` | `build-definition` | `declaration, constraint, configuration` | — | select |
| `git-submodules` | `manifest` | `declaration, constraint` | `git-submodules` | select, recognize, extract, normalize, relate |
| `nix-default-shell` | `manifest` | `declaration, constraint` | `nix-default-shell` | select, recognize, extract, normalize, relate |
| `nix-flake` | `manifest` | `declaration, constraint` | `nix-flake` | select, recognize, extract, normalize, relate |
| `nix-flake-lock` | `lockfile` | `resolution, integrity` | `nix-flake-lock` | select, recognize, extract, normalize, relate |
| `helm-chart-lock` | `lockfile` | `resolution, integrity` | `helm-chart-lock` | select, recognize, extract, normalize, relate |
| `homebrew-brewfile-lock` | `lockfile` | `resolution, integrity` | `homebrew-brewfile-lock` | select, recognize, extract, normalize, relate |
| `buf-lock` | `lockfile` | `resolution, integrity` | `buf-lock` | select, recognize, extract, normalize, relate |
| `puppet-puppetfile` | `manifest` | `declaration, constraint` | `puppet-puppetfile` | select, recognize, extract, normalize, relate |
| `chef-berksfile` | `manifest` | `declaration, constraint` | `chef-berksfile` | select, recognize, extract, normalize, relate |
| `chef-berksfile-lock` | `lockfile` | `resolution, integrity` | `chef-berksfile-lock` | select, recognize, extract, normalize, relate |
| `chef-metadata` | `manifest` | `declaration, constraint` | `chef-metadata` | select, recognize, extract, normalize, relate |
| `chef-policyfile` | `manifest` | `declaration, constraint` | `chef-policyfile` | select, recognize, extract, normalize, relate |
| `chef-policyfile-lock` | `lockfile` | `resolution, integrity` | `chef-policyfile-lock` | select, recognize, extract, normalize, relate |
| `jsonnet-lock` | `lockfile` | `resolution, integrity` | `jsonnet-lock` | select, recognize, extract, normalize, relate |
| `emacs-cask` | `manifest` | `declaration, constraint` | `emacs-cask` | select, recognize, extract, normalize, relate |
| `unreal-uproject` | `manifest` | `declaration, constraint` | — | select |
| `unreal-uplugin` | `manifest` | `declaration, constraint` | — | select |
| `godot-plugin-cfg` | `tool-config` | `configuration` | — | select |
| `foundry-toml` | `tool-config` | `configuration` | `foundry-toml` | select, recognize, extract, normalize, relate |
| `foundry-remappings` | `constraint-file` | `constraint` | — | select |
| `soldeer-lock` | `lockfile` | `resolution, integrity` | `soldeer-lock` | select, recognize, extract, normalize, relate |
| `js-banner-block-start` | `source-code` | `usage, inventory` | `banner-regex` | select, recognize, extract, normalize |
| `js-banner-plain-block-start` | `source-code` | `usage, inventory` | `banner-regex` | select, recognize, extract, normalize |
| `js-banner-multiline-preserved` | `source-code` | `usage, inventory` | `banner-regex` | select, recognize, extract, normalize |
| `js-banner-line-comment` | `source-code` | `usage, inventory` | `banner-regex` | select, recognize, extract, normalize |
| `js-banner-version-tagged` | `source-code` | `usage, inventory` | `banner-regex` | select, recognize, extract, normalize |
| [`html-external-scripts`](docs/dependency-reference.md#cdnjs-assets-in-html) | `markup` | `usage` | `html` | select, recognize, extract, normalize, relate |
| [`azure-bicep`](docs/dependency-reference.md#azure-bicep-resources) | `manifest` | `declaration, constraint` | `azure-bicep` | select, recognize and extract literal resource types, API versions and container images |
| [`terragrunt`](docs/dependency-reference.md#terragrunt-modules) | `manifest` | `declaration, constraint` | `terragrunt` | select, recognize, extract, normalize, relate |
| [`terraform-providers`](docs/dependency-reference.md#terraform-and-opentofu-providers-modules-and-tools) | `manifest` | `declaration, constraint` | `terraform-providers` | select, recognize, extract, normalize, relate, extract literal container images |
| [`typst-imports`](docs/dependency-reference.md#typst-imports) | `source-code` | `usage, inventory` | `typst-imports` | extract literal preview package imports and local file imports and includes |
| `terraform.aws_glue_job.python` | `source-code` | `usage, inventory` | `terraform-glue-python` | select, recognize, extract, normalize |
| `typescript.cdk.aws_glue_job.python` | `source-code` | `usage, inventory` | `typescript` | select, recognize, extract, normalize |
| `python.cdk.aws_glue_job.python` | `source-code` | `usage, inventory` | `python` | select, recognize, extract, normalize |

Homebrew formulae identify generic release archives when the class, formula filename and package name in the archive agree, including case variants and source archive suffixes. They can identify a name alone for dated releases, prereleases and matching Apache, Codeberg, SourceHut and PyPI archives with a declared SHA-256 checksum. They also recognize pinned HTTPS Git sources and GitHub archive tags containing slashes. The [formula reference](docs/dependency-reference.md#homebrew-formulae) describes the version rules.

Auxiliary Gradle scripts that declare only local dependencies can still be dependency sources. Deplens recognizes direct calls such as `implementation project(':core')` and `api(files("libs/client.jar"))` in a `dependencies` block. It reports dependency presence without treating local projects or JAR and AAR paths as Maven packages.

[Applied Gradle scripts](docs/dependency-reference.md#applied-gradle-scripts) can supply literal Maven versions through Groovy maps, shared dependency lists and Kotlin extra properties. A Groovy build can also supply literal project properties to a shared script, with separate versions for each caller.

Groovy project dependencies can read literal `ext.key` versions from an earlier `buildscript` block in the same file. Gradle property consumers include interpolated plugin versions in top-level Groovy `plugins` blocks, Kotlin platform coordinates delegated with `by project`, Groovy `project` references, `ext.deps` maps and Kotlin `by properties` delegates. Explicitly included Gradle subprojects can inherit a root version property across intervening `gradle.properties` files when a direct dependency declaration uses the key and no intervening file overrides it.

Explicitly included Groovy subprojects can inherit literal version variables from root extra properties, including those in a directly applied sibling script. Directory scans report the defining root build or applied script as a constraint source for the Maven packages that use those versions. Groovy consumers can concatenate a coordinate with a literal version from `rootProject`. Directory scans identify literal dependency versions in a build’s root `gradle.properties` when a Gradle script uses the property in a Maven coordinate. Supported uses include Kotlin Multiplatform source sets, Groovy dependency management and forced versions. Directory scans match Kotlin object constants under `buildSrc/src/main/java` and `buildSrc/src/main/kotlin` to qualified references in Gradle dependency blocks. This includes interpolated Maven versions and qualified constant aliases across Kotlin files in the same build. Gradle version catalogs normalize simple version strings. Rich version tables retain their fields in `raw` and `attributes` with partial extraction; they do not produce a shared version constraint or VERS.
Directory scans also link settings plugin markers, Kotlin `properties["key"]` versions and Groovy platform coordinates to root project properties. A literal platform group and artifact can identify a package even when the version is missing.

Deplens reads Maven names and exact versions from the component records in `gradle/verification-metadata.xml`. Each component contributes one reference across its artifacts and checksums. Trust rules apply only to verification configuration.

Gradle builds can have both a project lockfile (`gradle.lockfile`) and a buildscript lockfile (`buildscript-gradle.lockfile`). Deplens extracts dependencies from both and lists each local lockfile on the build definition. It skips the `empty=` entry, which lists configurations with no locked dependencies.

Deplens recognizes legacy `Cargo.lock` files without a top-level `version` when at least one `[[package]]` entry has a name and a version.

The `julia-manifest` analyzer extracts package names, optional selected versions,
and UUIDs from legacy `[[Package]]` and modern `[[deps.Package]]` records.
Scalar manifest metadata, ordinary tables, and array records without a package
UUID do not produce dependency references. It does not infer origin, scope,
or direct versus transitive relationships.

Gradle resolves [literal version variables](docs/dependency-reference.md#gradle-version-variables) in dependency blocks and nested constraints.

Gradle scripts support [local dependency variables, quoted lists and add calls](docs/dependency-reference.md#gradle-dependency-arguments). Gradle scripts read [tool version settings](docs/dependency-reference.md#gradle-tool-versions) in eight plugin blocks. They identify Maven artifacts for the Protobuf compiler and named code generators. Gradle build, settings and custom scripts support literal versioned plugin IDs in top-level and `pluginManagement` plugin blocks. Kotlin DSL scripts also support versioned `kotlin("…")` requests. Versions may also come from a preceding local Kotlin `val` or Groovy `def` with a literal value in the same plugin block. When a version is unresolved, Deplens can still name Kotlin shorthand plugins with double-brace placeholders and Groovy settings plugins with interpolated version properties. Deplens reads Groovy and Kotlin declarations without running Gradle.

Deplens reads `git_repository` and `new_git_repository` loaded from Bazel’s `@bazel_tools//tools/build_defs/repo:git.bzl` in workspaces and macros, or bound with `use_repo_rule` in modules. A literal GitHub HTTPS remote and a tag or full 40-digit commit produce a Git reference named `owner/repo`. The attributes `source_url`, `source_ref` and `source_ref_kind` preserve the remote and pin. Branches and computed pins are skipped.

In `conanfile.txt` and `conanfile.py`, a requirement such as `lib/1.0@org/stable#abc123` keeps `1.0` as its version constraint and stores `abc123` in `recipe_revision`, separately from `user` and `channel`. Python class attributes can use multiline lists and tuples of literal requirements.

In `MODULE.bazel` and `*.MODULE.bazel` fragments, Deplens reads direct `bazel_dep` requests, Rust crate specifications and OCI image pulls through known Bazel bindings. Each file is analyzed independently. It does not evaluate Starlark, follow includes or resolve overrides.

In Dockerfile variants ending in `.template` or `.erb`, a shell `RUN` with one simple ERB `if` or `unless` around a single package word is analyzed with and without that word. Deplens keeps dependencies common to both commands and marks extraction partial. It skips more complex ERB commands and never runs Ruby.

Dockerfile `FROM` resolves [quoted and nested global build argument defaults](docs/dependency-reference.md#partial-dockerfile-declarations) in declaration order.

Dockerfile `RUN` reads fixed APT package names in compound version expressions and in `xargs apt-get install` commands without xargs options. It recognizes Bash login shells, grouped shell flags and literal apt or apk packages following archive globs. It also checks simple shell helpers called immediately after their definition.

Dockerfile RUN recognizes `sudo` with optional `-E` and literal assignments, `eatmydata`, `chronic` and `env` with literal assignments before supported apt, apt-get, apk and pip commands. Dockerfile apt extraction supports literal package names with simple version variables, unquoted trailing version globs, quoted version patterns and Bash shell settings such as `-euo pipefail -c`. APK repository tags are retained in the raw operand. For apt and apk, a variable or wildcard in a package name with a fixed prefix leaves that operand unresolved while later literal names remain visible. After a bare variable in an apt or apk install command, Deplens skips a possible flag value and resumes at later literal packages. Alpine ash supports grouped shell options such as `-eo pipefail -c`. Standalone backquoted comments in shell commands leave subsequent literal packages visible. An optional apt flag set by a leading shell test can precede literal package names. For Dockerfiles selecting an architecture stage with `FROM base-${TARGETARCH}`, extraction can continue past a variable when every matching stage defines it as a single pinned Debian package.
