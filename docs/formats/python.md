# Python

## Python declarations

Python requirements distinguish registry packages, local paths, direct URLs, and Git references through `origin_kind`. Local paths and bare URLs do not invent package names or version constraints. Editable installs retain `attributes.editable: "true"`. Unsupported requirement syntax remains in `raw` with a warning and partial extraction.

The built-in `python-pyproject` detector reads static project, optional, build-system, dependency-group, and Poetry dependencies.

Poetry dependencies are read from `[tool.poetry.dependencies]`, `[tool.poetry.group.<name>.dependencies]`, and the legacy `[tool.poetry.dev-dependencies]` table. The `python` key in these tables describes the interpreter requirement and is excluded. Lists of alternative declarations, invalid names or constraints, and entries with malformed or conflicting sources retain their serialized `raw`. See [Poetry declarations](#poetry-declarations) for the output fields and the [legacy fixture](../../testdata/python/pyproject-poetry-dev/pyproject.toml) for an example.

The detector also recognizes `project.dynamic` declarations for `dependencies` and `optional-dependencies`. Setuptools `tool.setuptools.dynamic` file declarations accept a path or a list of paths, including separate files for optional groups. Paths resolve from the manifest directory and must stay within the scan root. Referenced files must be regular files. Symlinks cannot escape the root.

These files support package names, extras, version constraints, environment markers, comments, and blank lines. Pip options, recursive includes, direct URLs, unsupported backend declarations, missing files, and malformed declarations produce diagnostics. Usable references remain in the result with partial extraction. If none can be extracted, the source reports unknown presence and failed extraction. See the [dynamic pyproject fixture](../../testdata/python/pyproject-dynamic-files/pyproject.toml) for an example.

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
The [`require-compiled-lock`](../analyzer-types.md#py-requirements) key enables this check.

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
package arrays produce no source result unless an unsupported major version
is declared. An unsupported major produces an `unsupported-lockfile-version`
warning and reports `present` with `partial` extraction when references can
be read, or `unknown` with `unsupported` extraction otherwise. Newer minor
versions within major 1 retain extraction of known fields. deplens inventories
references rather than installing packages, so it warns instead of aborting
on an unsupported major and does not validate unknown keys in newer minors.
Invalid TOML produces a failed source with a diagnostic.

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

## Compiled Python requirements locks

The `python-compiled-requirements-lock` detector reports pip-format `.lock`
files with the `lockfile` form after other built-in and extension detectors
have had a chance to recognize them. Registry requirements keep the original
`version_constraint` and derive `vers` when possible. The parser preserves
environment markers in `attributes.marker` and pip artifact hashes in
`attributes.hashes` as comma-separated `algorithm:digest` values. Direct
references keep their URL, Git, or local path origin.

## Poetry declarations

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

## Poetry Git lockfile records

For Git packages in `poetry.lock`, `origin_kind` is `git` and
`attributes.source_url` records the repository URL when present. A nonempty
`resolved_reference` is reported as `attributes.source_ref` with
`attributes.source_ref_kind` set to `revision`. The requested `reference`
appears in `attributes.source_requested_ref` when present. The `version` field
comes from the package's explicit `version` entry. With no resolved revision,
`version` is omitted and the requested ref stays in `attributes.source_ref`.
