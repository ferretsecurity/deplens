# Dependency source generation

deplens finds dependencies, but it does not check them for known vulnerabilities.
For that, teams run a software composition analysis (SCA) scanner, such as Snyk or Socket.
An SCA scanner reads only the file formats it knows, such as `requirements.txt` or `pom.xml`.
Some projects declare dependencies somewhere else, for example as Python modules in the Terraform file of an AWS Glue job.
The SCA scanner does not see those dependencies, so nothing checks them.

With `--generate`, deplens copies those dependencies into a new requirements file or `pom.xml` file next to the original file.
You then point your SCA scanner at the new file.
One file can hold separate sets of dependencies, for example the runtime dependencies and each extra in `setup.cfg`.
deplens calls each set a [dependency group](../GLOSSARY.md#coverage) and writes one file per group, so that the SCA scanner does not mix them.
A scan without `--generate` writes no files.
For where generation fits in a scan, see [How a scan works](how-a-scan-works.md#generate-dependency-sources).

For example, this `setup.cfg` has runtime dependencies, build dependencies, and three extras:

```ini
[options]
setup_requires = wheel>=0.42; setuptools_scm>=8
install_requires =
    requests[security,socks]>=2.31,<3; python_version >= "3.9"
    urllib3<2
[options.extras_require]
modern =
    urllib3>=2,<3; python_version >= "3.10"
legacy = urllib3<2
empty =
```

`deplens --generate python-requirements .` prints:

```plaintext
Generated 4 requirements files:
  setup.cfg (options.extras_require.empty) skipped: empty dependencies
  setup.cfg (options.extras_require.legacy) -> setup.cfg-options.extras_require.legacy.generated-requirements.txt
  setup.cfg (options.extras_require.modern) -> setup.cfg-options.extras_require.modern.generated-requirements.txt
  setup.cfg (options.install_requires) -> setup.cfg-options.install_requires.generated-requirements.txt
  setup.cfg (options.setup_requires) -> setup.cfg-options.setup_requires.generated-requirements.txt
```

`setup.cfg-options.install_requires.generated-requirements.txt` contains:

```plaintext
requests[security,socks]>=2.31,<3; python_version >= "3.9"
urllib3<2
```

To write the files, see [Generate files](#generate-files).

## Sources that can generate

| Source | Detector | Formats | One group is |
|--------|----------|---------|--------------|
| `setup.cfg` | `python-setup-cfg` | `python-requirements` | One declaration key. See [setup.cfg](#setupcfg). |
| Terraform `.tf` file | `terraform.aws_glue_job.python` | `python-requirements` | One `aws_glue_job` resource. |
| TypeScript CDK `.ts` file | `typescript.cdk.aws_glue_job.python` | `python-requirements` | One Glue `CfnJob`. |
| Python CDK `.py` file | `python.cdk.aws_glue_job.python` | `python-requirements` | One `aws_glue.CfnJob`. |
| Databricks bundle `.yaml` or `.yml` file | `databricks.bundle.task.python` | `python-requirements`, `maven-pom` | One task, in the base or in one target. |
| Your own YAML file | Your custom rule | `python-requirements` | One node that your group query selects. See [Generate from your own file](#generate-from-your-own-file). |

Other sources do not generate, for example Poetry and uv files, or files that deplens generated earlier.

## Generate files

Prerequisites:

- A source from [Sources that can generate](#sources-that-can-generate).

To generate files:

1. Run deplens with `--generate` and a format:

   ```shell
   deplens --generate python-requirements .
   ```

   For the Maven coordinates in a Databricks bundle, use `--generate maven-pom`. One command writes one format.

1. Point your SCA scanner at each generated file on its own.

deplens prints the usual scan report, then a generation report like the one in the example above.
With `--json`, the `generation` object lists each written path, relative to the scan `root`. See [Generation fields](json-output.md#generation-fields).

The files go beside their source:

- A requirements file is `<source>-<group>.generated-requirements.txt`.
- A Maven file is `<source>-<group>.generated-maven/pom.xml`. Each group gets its own directory. deplens does not write a parent POM that collects them.

deplens changes characters that are not safe in file names to `-`.
When a group has no name, or two names are the same after that change, deplens adds the group's location, for example `job.py-duplicate-at-line-32-column-8.generated-requirements.txt`.
The reports keep the original group name.

deplens writes only inside the scanned folder.
If a symbolic link leads a generated file outside that folder, deplens reports an error and writes no files for that source.

## Generate files again

If a destination already exists, deplens reports an error and writes no files for that source.
To replace the files, for example in CI where an earlier run left them, add `--overwrite-generated`:

```shell
deplens --generate python-requirements --overwrite-generated .
```

deplens replaces only the files that it writes in this run.
It does not delete old generated files, for example the file of a group that you removed.
It does not replace a symbolic link or a directory.

A later scan reports each generated file as a requirements source, so its dependencies appear twice in the report.
To avoid this, delete the generated files after your other tool reads them.

## What a generated file contains

- The declarations of one group, as the source writes them: names, version constraints, extras, and environment markers.
- Nothing from other groups. An extra does not include the runtime dependencies, and a Databricks target task does not include the base settings.

A generated file is not a lockfile, and not a full install environment.
deplens does not resolve versions, install packages, run code, or access the network.

For each source, deplens checks all groups in the requested format before writing any files for that source.
If a check fails, deplens leaves that source's files untouched and continues with other sources.
For example, an unsupported declaration in `setup.cfg` does not prevent generation for a Glue job in `jobs.py`.

If any source fails, deplens reports the errors on standard error and exits with status `1`.
With `--json`, read [Generation fields](json-output.md#generation-fields) to see which files deplens wrote and which sources failed.
If a write fails, deplens keeps files it already wrote.

A group with no dependency field, or with an empty list, is not an error.
deplens skips it and reports `skipped: missing dependencies` or `skipped: empty dependencies`.

## setup.cfg

Each declaration key is a group:

| Declaration | Group and file name suffix |
|-------------|----------------------------|
| `[options] install_requires` | `options.install_requires` |
| `[options] setup_requires` | `options.setup_requires` |
| `[options.extras_require] dev` | `options.extras_require.dev` |

In a one-line value, `;` separates requirements, as in `setup_requires = wheel>=0.42; setuptools_scm>=8`.
To keep an environment marker, write the value on several lines, one requirement per line.

The following declarations prevent generation for this file.

- `file:` directives.
- Interpolation, such as `%(base_deps)s` or `${base_deps}`.
- URL or path requirements, and malformed requirements.
- An extra name that contains `:`, `%`, or `$`, such as `dev:python_version<"3.8"`.

A scan without `--generate` skips `file:` directives and `%(...)` interpolation without a warning.

## Terraform Glue jobs

Each `aws_glue_job` resource is a group, named after the resource.
deplens reads `--additional-python-modules` from `default_arguments` and `non_overridable_arguments`. When both set it, `non_overridable_arguments` wins.
A job without `--job-language` is a Python job. A job with `--job-language` set to `scala` is not a group.

deplens does not evaluate variables or other expressions.
The following values and options prevent generation for this file.

- A variable or expression as the value of `--job-language` or `--additional-python-modules`, or as the whole `default_arguments` or `non_overridable_arguments` map. Expressions in other arguments are fine.
- `--python-modules-installer-option`.
- Git, URL, wheel, path, requirements file, and custom repository modules.

## AWS CDK Glue jobs

deplens reads the CDK source text. It never runs it.
Each Glue `CfnJob` call is a group, in TypeScript and in Python.
deplens names the group after the construct ID when the ID is a fixed string, and after the call location when it is not.
Each call is a separate group, even when two calls have the same ID.
When deplens cannot read a job's properties or its Python modules from the source text, generation fails for that file.

## Databricks bundles

deplens finds a bundle by its content, whatever the file name. See [Databricks](formats/containers-and-ci.md#databricks-bundles).

Each task in the base, and each task in a target, is a separate group.
The group name has the scope, the job key, and the task key, for example `target-production-analytics-ingest`.
For `python-requirements`, deplens reads fixed values of `libraries[].pypi.package`.
For `maven-pom`, it reads fixed values of `libraries[].maven.coordinates`, and keeps `groupId:artifactId` exclusions.
deplens does not follow bundle includes, resolve variables, or merge base and target settings.

For example, in a copy of `testdata/databricks/bundle-renamed`, the job `analytics` has two tasks in the base and one in the `production` target:

```shell
deplens --generate maven-pom .
```

Example output, trimmed to the generation report:

```plaintext
Generated 2 Maven POM files:
  config/anything.yaml (base-analytics-ingest) -> config/anything.yaml-base-analytics-ingest.generated-maven/pom.xml
  config/anything.yaml (base-analytics-no-libraries) skipped: missing dependencies
  config/anything.yaml (target-production-analytics-ingest) -> config/anything.yaml-target-production-analytics-ingest.generated-maven/pom.xml
```

Git, wheel, URL, path, custom repository, variable, requirements file, JAR, and malformed entries prevent generation for the bundle.
If deplens recognizes a bundle but cannot parse its YAML, generation fails for either format.
A library that stops one format does not stop the other. For example, a malformed Maven coordinate stops `maven-pom` but not `python-requirements`.

## Generate from your own file

To generate from a YAML file that no built-in detector reads, write a [custom rule](custom-rules.md) with `generate: [python-requirements]` and a `yaml` analyzer with `groups`.

For example, a `workflow.yaml` has a `workflows` list. Each workflow has a `name` and a list of Python requirements under `configuration.python.dependencies`.
To write one requirements file per workflow:

1. Save this rule as `company.yaml`:

   ```yaml
   rules:
     - id: company-workflows
       package-type: pypi
       form: automation-definition
       roles: [declaration, constraint]
       filename-regex: '^workflow\.yaml$'
       generate: [python-requirements]
       analyzer:
         type: yaml
         groups:
           query: '.workflows[]'
           name-query: '.name // $key'
           dependencies-query: '.configuration.python.dependencies'
   ```

1. Run deplens with the rule:

   ```shell
   deplens --extend-rules company.yaml --generate python-requirements .
   ```

Example output, trimmed to the generation report:

```plaintext
Generated 2 requirements files:
  workflow.yaml (daily) -> workflow.yaml-daily.generated-requirements.txt
  workflow.yaml (legacy) -> workflow.yaml-legacy.generated-requirements.txt
```

For the `groups` keys, see [yaml](analyzer-types.md#yaml).
The rule reads each entry as a Python requirement, so `maven-pom` does not work here.

## Related topics

- [Generation fields](json-output.md#generation-fields), for the `generation` object in JSON output
- [Custom rules](custom-rules.md)

## Troubleshooting

### `error: generated destination already exists: <file>`

An earlier run wrote this file. To replace it, add `--overwrite-generated`. See [Generate files again](#generate-files-again).

### `error: cannot generate from <source> (<detector>) group at <group>: ...`

A group has a declaration that deplens cannot write, for example a `file:` directive in `setup.cfg`.
The message ends with the declaration.
To fix it, write the dependency as a plain requirement, such as `requests>=2.31`.
The section for your source lists the declarations that prevent generation for that source.
