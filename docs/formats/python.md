# Python

deplens reads these Python files.
For the fields of each dependency, see [Dependency reference](../dependency-reference.md).

| File | Detector | What deplens reports |
|------|----------|----------------------|
| `requirements.txt`, and `.txt` or `.in` files whose name has the word `requirements`, such as `requirements-dev.in` | `python-requirements` | Each requirement. See [Requirements files](#requirements-files). |
| `requirements/*.txt` | `python-requirements-dir` | Each requirement, as in a requirements file. |
| `constraints.txt` | `python-constraints` | Each constraint, as in a requirements file. |
| `.lock` files in pip format | `python-compiled-requirements-lock` | Each requirement, as in a requirements file. See [Compiled requirements locks](#compiled-requirements-locks). |
| `pyproject.toml` | `python-pyproject` | Python runtime constraints, package dependencies, development groups, and [Pixi manifests](#pixi-manifests) under `tool.pixi`. See [pyproject.toml](#pyprojecttoml). |
| `setup.py` | `python-setup-py` | `install_requires` and `extras_require`. See [setup.py](#setuppy). |
| `setup.cfg` | `python-setup-cfg` | `install_requires`, `setup_requires`, and extras. See [setup.cfg](#setupcfg). |
| `.python-version` | `python-version` | Each numeric interpreter selector, such as `3.12.5` or `3.13t`, as a build constraint. |
| `Pipfile` | `python-pipfile` | Registry package names and version constraints in standard and custom categories. Path and Git entries stay in `raw`. |
| `uv.lock` | `python-uv` | Each package, with its version. See [uv.lock](#uvlock). |
| `poetry.lock` | `python-poetry-lock` | Each package, with its version. See [poetry.lock](#poetrylock). |
| `Pipfile.lock` | `python-pipfile-lock` | Each package in `default` and `develop`, with its version. |
| `pdm.lock` | `python-pdm-lock` | Each package, with its version. |
| `pylock.toml` and `pylock.<name>.toml` | `python-pylock` | Each package, with its version when it has one. See [pylock.toml](#pylocktoml). |
| `manifest.json` | `home-assistant` | Python packages in `requirements`. The integration must have a nonempty `name` and a `domain` that matches its directory name. deplens ignores integration names in `dependencies`. |
| `pixi.toml` | `python-pixi` | Conda and PyPI packages. See [Pixi manifests](#pixi-manifests). |
| `pixi.lock` | `python-pixi-lock` | Each selected PyPI package, with its version. See [pixi.lock](#pixilock). |
| `environment.yml` and `environment.yaml` | `python-conda-environment` | Each Conda dependency, and each entry under `pip:`. |
| `conda.yml` and `conda.yaml` | `python-conda-env-alt` | The same as `environment.yml`. |
| `conda-lock.yml` | `python-conda-lock` | Only whether the file has packages, as `references present, not extracted`. |
| Python CDK files with AWS Glue jobs | `python.cdk.aws_glue_job.python` | The Python modules of each job. See [Dependency source generation](../generation.md). |

In a `Pipfile`, `[packages]` sets the scope to `runtime` and `[dev-packages]` sets it to `development`.
For a custom category such as `[docs]`, deplens keeps the category in `source_group` and omits `scope`.
A wildcard (`*`) allows any version and gives `vers:pypi/*`.
For a `Pipfile` registry entry with a version, deplens also keeps the extras, index name, and environment marker when present.
See the [Pipfile example](../../testdata/toml/pipfile-inline/Pipfile).

In `.python-version`, deplens skips blank lines and comments.
If a file mixes numeric selectors with names such as `system`, deplens reports the numeric selectors and marks extraction as `partial`.
It skips files with no supported selector.

## Requirements files

These rules apply to requirements files, `requirements/*.txt`, `constraints.txt`, and compiled requirements locks.
Each requirement is one dependency with `package_type: "pypi"`.
When a line ends in a backslash, deplens joins the next line without adding a space.
The `raw` field keeps the joined text, including any spaces around the line break.
`origin_kind` says where the package comes from:

| Line | `origin_kind` | `name` and `version_constraint` | Attributes |
|------|---------------|---------------------------------|------------|
| `requests==2.31.0 --hash=sha256:aaa` | `registry` | `requests` and `==2.31.0` | `hashes`. Also `extras` and `marker` when the line has them. |
| `httpx @ https://example.test/httpx-0.27.0.zip` | `url` | `httpx` only | `source_url` |
| `-e git+https://example.test/requests.git@v2.31.0#egg=requests` | `git` | `requests` only | `editable: "true"`, `source_url`, `source_ref` |
| `./dist/demo-1.0.whl` | `path` | None | `source_path` |
| `https://example.test/dist/archive.whl` | `url` | None | `source_url` |

deplens does not guess a name or a version for a local path or a URL without a name.
Repeated `--hash` values join in `hashes`, separated by commas.
deplens reads local files that a `-r` or `--requirement` line includes, with paths relative to the file that includes them.
It reads an included file only when it is [inside the scanned folder and not in a skipped folder](../dependency-coverage.md#files-that-deplens-does-not-read).
Both `-r base.in` and `-rbase.in` include `base.in`.
If files include each other in a loop, deplens reads each file once and adds an `included-requirement-unreadable` warning, so the source shows `partial`.
Pip options, such as `--index-url`, are not dependencies.

A line that deplens cannot read stays in `raw`, without a name.
deplens adds an `unsupported-python-requirement` warning, and the source shows `partial`.
A file can be UTF-8, or UTF-16 with a byte order mark.

## pyproject.toml

`python-pyproject` reads `[project] dependencies`, `[project.optional-dependencies]`, `[build-system] requires`, `[dependency-groups]`, and the Poetry tables.

In `[dependency-groups]`, `{include-group = "coverage"}` adds the requirements from `coverage` at that point in the list.
Each copy has the receiving group in `source_group` and the group that declared it in `attributes.included_from`.
Repeated includes keep repeated requirements.
deplens reports missing groups, ambiguous names, and cycles.

To limit repeated work, deplens stops expanding includes after 10,000 visits to included groups and their entries per file.
It reports a diagnostic and keeps reading direct requirements.

deplens reports `project.requires-python` and `tool.poetry.dependencies.python` as separate runtime constraints on `python`.
It reads development requirements from these arrays and keeps each array path in `source_group`:

- `tool.uv.dev-dependencies`
- `tool.pdm.dev-dependencies.<group>`
- `tool.hatch.envs.<name>.dependencies` and `extra-dependencies`

When deplens checks for a missing `uv.lock`, it counts `tool.uv.dev-dependencies` only if it can read at least one requirement.
For example, `requests (>=2.0)`, `requests [security]>=2.0`, and `requests>=2.0,` each count as a requirement.
See the [development groups example](../../testdata/python-tool-groups/pyproject.toml).

### Dynamic dependencies

When `project.dynamic` lists `dependencies` or `optional-dependencies`, deplens reads the files that `[tool.setuptools.dynamic]` names.
A `file` value can be one path or a list of paths, and each optional group can have its own file.
Paths are relative to `pyproject.toml`. Each file must be a regular file inside the scan root and outside skipped folders.
This also applies to the target of a link.
See the [dynamic fixture](../../testdata/python/pyproject-dynamic-files/pyproject.toml) for an example.

These files can have package names, extras, version constraints, environment markers, comments, and blank lines.
Pip options, `-r` includes, direct URLs, dynamic declarations of other build backends, missing files, and malformed lines each give a diagnostic.
deplens keeps the references it can read and reports `partial`, or `failed` when it can read none.

### Poetry tables

deplens reads `[tool.poetry.dependencies]`, `[tool.poetry.group.<name>.dependencies]`, and the old `[tool.poetry.dev-dependencies]`.
Only the main table supplies a Python runtime constraint.
See the [dev-dependencies fixture](../../testdata/python/pyproject-poetry-dev/pyproject.toml) for an example.

Each entry has the whole assignment in `raw`, the table path in `source_group`, and `relationship: "direct"`.
`scope` depends on the table:

| Table | `scope` |
|-------|---------|
| `[tool.poetry.dependencies]` | `runtime` |
| Group `test` or `tests` | `test` |
| Group `build` | `build` |
| Other groups, and `[tool.poetry.dev-dependencies]` | `development` |
| An entry or a group with `optional = true` | `optional` |

`version_constraint` keeps the Poetry value as written.
`vers` is set only for plain comparisons, such as `>=3.0`, and for `*`. It is not set for `^2.31`, `~1.2`, or `7.*`.

Attributes:

- `source` gives `attributes.registry`.
- `markers`, `python`, and `platform` give `attributes.marker`, `attributes.python`, and `attributes.platform`. deplens does not evaluate them.
- A `git`, `url`, `path`, or `file` entry sets `origin_kind`, and `attributes.source_url` or `attributes.source_path`.
- A Git `rev`, `branch`, or `tag` gives `attributes.source_ref`, and `attributes.source_ref_kind` set to `revision`, `branch`, or `tag`.

These stay only in `raw`:

- A `version` beside a Git or path locator.
- A list of alternative declarations.
- An invalid name or constraint.
- An entry with a malformed or conflicting source.

## setup.py

deplens follows local requirement lists, keyword mappings and simple helper returns when it can identify a fixed package name.
It also reads literal dictionary selections such as `groups["base"] + groups["web"]` and keeps the partial extraction warning.

deplens never runs `setup.py`, imports a package, or runs a build backend.
It reads the text of the `setup()` call for `install_requires` and `extras_require`.
deplens reports `setup_requires` with build scope and `tests_require` with test scope.

deplens can follow:

- Lists, tuples, and dictionaries of plain strings.
- The built-in `list()` applied to a named list, tuple, set, or union of named sets, as in the [setup example](../../testdata/python/setup-collections/setup.py).
- An extra whose value is one quoted, single-line requirement, such as `"docs": "sphinx"`.
- Names assigned earlier at module level, for the lists and for the extras dictionary, including list names inside that dictionary.
- `extras_require=dict(test=deps, docs=["sphinx"])` with keyword arguments, when `dict` is the built-in.
- An import such as `from setuptools import (find_packages, setup as declare)`, also across lines, followed by a call to `declare(...)`.
- A `setup()` call as the first statement inside `if __name__ == "__main__":`.
- Extras built in steps from a dictionary of plain lists: assignments to new keys, such as `extras["dev"] = extras["test"] + ["ruff"]`.
- An empty list that a loop extends with each value of that dictionary, then assigned to a new extra, such as `extras["all"] = all_deps`. This adds no new requirements.

deplens cannot follow:

- A positional mapping or unpacked arguments in `dict(...)`, or a `dict` that the file might redefine.
- Other function calls, comprehensions, and lists or dictionaries that the file changes in ways deplens cannot track.
- Overwritten keys, and loops with other bodies.

For each expression that deplens cannot follow, it adds a diagnostic and reports `partial`, or `failed` when it can read nothing.
It still reports the plain values it can read.
Empty lists and dictionaries give `no dependency references`.

Each requirement keeps its text in `raw`.
A registry requirement also has `name`, and `version_constraint`, `attributes.extras`, and `attributes.marker` when it has them.
For example, `requests[socks]>=2` gives `name: "requests"`, `version_constraint: ">=2"`, and `attributes.extras: "socks"`.
Another requirement, such as a direct URL, has `raw` only.

## setup.cfg

deplens reads `install_requires` and `setup_requires` in `[options]`, and each key in `[options.extras_require]`.

- In a one-line value, `;` separates requirements.
- In a value on several lines, each line is one requirement, and environment markers are kept.
- A comma inside a version constraint stays, as in `requests>=2.31,<3`.
- `raw` keeps the requirement text, and deplens fills `name`, `version_constraint`, and `extras` from it.

deplens skips these without a warning: a one-line value that separates requirements with commas, `file:` directives, and `%(...)` interpolation.
For writing one requirements file per key, see [Dependency source generation](../generation.md#setupcfg).

## Pixi manifests

In `pixi.toml` and under `tool.pixi` in `pyproject.toml`, deplens reads `dependencies`, `pypi-dependencies`, `host-dependencies`, and `build-dependencies`.
It also reads these tables under features and targets.
Under `package` and its targets, deplens reads `run-dependencies`, `host-dependencies`, and `build-dependencies`.
The `pypi-dependencies` table lists PyPI packages. The other tables list Conda packages.

deplens keeps the table path in `source_group` and sets `scope` to `build` for host and build dependencies.
Other packages have `runtime` scope.
For inline tables, deplens keeps `channel`, `build`, `index`, `git`, `url`, and `path` in `attributes` when present.

## Lockfiles

### uv.lock

Each package is one dependency, with `origin_kind` from its source.
A registry package has `raw` in `name==version` form.

A project of the lockfile itself, with an `editable`, `workspace`, or `virtual` source, goes in `projects`. See [Project identities](../dependency-reference.md#project-identities).
An editable project at `.` or `./` also goes in `dependencies` when it has a version and a dependency of another package selects only it.
That dependency can come from a package's dependency list, optional dependencies, or development groups. deplens matches the normalized name and any exact version or source on it.
The reference has `origin_kind: "path"`, `raw` in `name==version` form, and any resolution markers.

### poetry.lock

Each package is one dependency, with `version` from its `version` entry.
For a Git package:

- `origin_kind` is `git`, and `attributes.source_url` has the repository URL.
- A `resolved_reference` gives `attributes.source_ref`, with `attributes.source_ref_kind` set to `revision`.
- The requested `reference` goes in `attributes.source_requested_ref`.
- Without a resolved revision, `version` is omitted, and the requested reference goes in `attributes.source_ref`.

### pylock.toml

deplens reads `pylock.toml`, and `pylock.<name>.toml` where `<name>` has no dots, as the [PyPA lockfile specification](https://packaging.python.org/en/latest/specifications/pylock-toml/) names them.
Each named entry in the top-level `packages` list is one dependency, in file order.
It has the package name in `raw` and `name`, `source_group: "packages.name"`, and `version` when the entry has one.
A repeated name keeps each version.
deplens does not report markers, hashes, sources, scope, relationship, nested dependency links, or artifacts.

An empty `packages` list gives no source.
A major version other than 1 gives an `unsupported-lockfile-version` warning. The source shows `partial` when deplens can still read packages, and `identified only` when it cannot.
In a newer minor version of 1, deplens reads the fields it knows.
Invalid TOML gives `analysis failed`.

### pixi.lock

deplens reads schema 7 `pixi.lock` files.
Each environment selects PyPI packages for each platform.
A selected package must link to exactly one `pypi` record in the top-level `packages` list, with the same artifact URL.
That record gives the name and version of a remote wheel or source archive over HTTP or HTTPS.
The version keeps its YAML spelling, including trailing zeros. YAML aliases work.
deplens skips local and editable projects, Git sources, Conda packages, and records that no environment selects.

Each name and version is one dependency per lockfile, even when several platforms select it. `raw` is in `name==version` form.
A selection that deplens cannot read gives a diagnostic, and the source shows `partial`, or `references present, not extracted` when nothing is left.
Invalid YAML, and duplicate keys in the root, environment, platform, or package records, give `analysis failed`.

### Compiled requirements locks

`python-compiled-requirements-lock` reads `.lock` files that no other detector recognizes. It runs after all other built-in detectors and your custom rules.
The whole file must use pip syntax. It also needs a registry pin with a header from `pip-compile` or `uv pip compile`, or a pin with a pip SHA-256 hash.
deplens then reads it as a [requirements file](#requirements-files).
In custom rules, the [`require-compiled-lock`](../analyzer-types.md#py-requirements) key turns on this check.

## Related topics

- [Dependency reference](../dependency-reference.md), for the fields of each dependency
- [Checks](../checks.md), for `python-uv-lockfile-missing`
- [Dependency source generation](../generation.md), to write `setup.cfg` groups into requirements files
- [Lockfile version compatibility](../lockfile-version-compatibility.md), for the lockfile versions that deplens reads
- [Dependency coverage](../dependency-coverage.md), for every built-in detector
