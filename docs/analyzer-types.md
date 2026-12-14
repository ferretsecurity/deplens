# Analyzer types

An analyzer reads each file that a detector selects, and returns its dependency references, presence, and extraction.
In a [custom rule](custom-rules.md), the `analyzer` key sets the analyzer type. Some types take more keys.
For each of these types, the sections below list the keys and give an example.

To try an example, put the detector under `rules:` in `analyzers.yaml`, put the file in `project`, and run:

```shell
deplens --extend-rules analyzers.yaml project
```

## Types with keys

The types in the table below take more keys, in the same mapping as `type`.
The types `python`, `typescript`, and `terraform` also take keys, which this page does not list.
Every other type in the Analyzer column of [Dependency coverage](dependency-coverage.md) takes no other keys.

| Type | Keys | Result |
| --- | --- | --- |
| [`yaml`](#yaml) | Exactly one of `query`, `exists`, `exists-any`, or `groups` | Dependency references from `query` and `groups`. Presence only from `exists` and `exists-any`. |
| [`toml`](#toml) | One or more of `queries`, `table-queries`, `exists-any`, and `table-exists-any`. Optional `exclude-keys`. | Dependency references from `queries` and `table-queries`. Presence only from the other keys. |
| [`json`](#json) | `exists-any` | Presence only |
| [`xml`](#xml) | `exists-any` | Presence only |
| [`html`](#html) | `external_scripts: true` | Script URLs as dependency references |
| [`ini`](#ini) | `queries` | Dependency references |
| [`banner-regex`](#banner-regex) | `pattern` | One dependency reference at most |

## Detector order

deplens runs the built-in detectors before the detectors of an extension file.
The first detector whose analyzer recognizes a file reports it.
So a custom rule has no effect on a file that a built-in detector recognizes, for example `package.json`.
When an analyzer does not recognize a file and no other detector does, deplens does not report the file.

## Query paths

The `yaml`, `toml`, and `xml` types select values with a query path:

- Separate keys with `.`, starting at the top level of the file, for example `build.packages`.
- To select each item of a list, add `[]` to the key, for example `dependencies[]`. Without `[]`, the path selects the list itself, and `query` and `queries` extract nothing from it.
- In `toml`, a `*` segment selects every key at that level, for example `groups.*`.
- In `xml`, each segment is an element name without its namespace prefix, starting at the root element. `[]` and `*` are not allowed.

A query path cannot select a key that contains a `.`.

## yaml

Set exactly one of these keys:

| Key | Value | Result |
| --- | --- | --- |
| `query` | A query path | Each non-empty string that the path selects becomes a dependency reference with only `raw` set. If the path selects no string, the analyzer does not recognize the file. |
| `exists` | A query path | If the path exists, presence `unknown` and extraction `unsupported`. Otherwise the analyzer does not recognize the file. |
| `exists-any` | A list of query paths | Presence `present` if any path has a non-empty value, otherwise `absent`. Extraction `unsupported`. |
| `groups` | A mapping with `query`, `name-query`, and `dependencies-query` | See the list after the example. |

Rule:

```yaml
  - id: tools-yaml
    form: manifest
    roles: [declaration]
    filename-regex: '^tools\.yaml$'
    analyzer:
      type: yaml
      query: dependencies[]
```

File `tools.yaml`:

```yaml
dependencies:
  - requests==2.31.0
  - flask>=3.0
```

Output, trimmed:

```plaintext
tools.yaml [manifest · 2 dependencies]
  - requests==2.31.0
  - flask>=3.0
```

The `groups` keys use [jq syntax](https://github.com/itchyny/gojq), and all three are required:

- `query` selects each group, for example `.environments[]?`. The `?` stops the query from failing when the key is missing.
- `name-query` runs on each group and must return one string or `null`. `$key` is the key of the group in its parent mapping.
- `dependencies-query` runs on each group and must return a list of strings, or `null`.

deplens parses each string as a Python requirement and sets `source_group` to the group name.
If no group is selected, the analyzer does not recognize the file. If the groups have no dependencies, presence is `absent`.
If a query fails or returns another type, extraction is `failed` with a `source-analysis-failed` diagnostic.

Rule:

```yaml
  - id: envs-yaml
    form: manifest
    roles: [declaration]
    filename-regex: '^envs\.yaml$'
    analyzer:
      type: yaml
      groups:
        query: .environments[]?
        name-query: $key
        dependencies-query: .requirements
```

File `envs.yaml`:

```yaml
environments:
  test:
    requirements:
      - pytest==8.0.0
  docs:
    requirements: []
```

Output, trimmed:

```plaintext
envs.yaml [manifest · 1 dependency]
  test:
    - pytest==8.0.0
```

## toml

Set one or more of these keys:

| Key | Value | Result |
| --- | --- | --- |
| `queries` | A list of query paths | Each selected string becomes a dependency reference. deplens sets `name` and `version_constraint` when the string is a Python requirement. Each selected table gives one reference for each entry, as `key = value`. |
| `table-queries` | A list of query paths that select tables | Each entry of a selected table becomes a dependency reference, as `key = value`. |
| `exclude-keys` | A list of table names | `table-queries` skips the tables with these names. |
| `exists-any` | A list of query paths | Used only when the queries return no reference. Presence `present` if any path has a non-empty value, otherwise `absent`. Extraction `unsupported`. |
| `table-exists-any` | A list of query paths that select tables | Used only when the queries return no reference and `exists-any` is not set. Presence `present` if any table is not empty, otherwise `absent`. |

`source_group` is the path of the matched key, for example `groups.dev`.
If the queries return no reference and neither exists key is set, the analyzer does not recognize the file.

Rule:

```yaml
  - id: deps-toml
    form: manifest
    roles: [declaration]
    filename-regex: '^deps\.toml$'
    analyzer:
      type: toml
      queries: ["requires[]"]
      table-queries: [packages]
```

File `deps.toml`:

```toml
requires = ["requests>=2.31", "flask==3.0.0"]

[packages]
numpy = "*"
```

Output, trimmed:

```plaintext
deps.toml [manifest · 3 dependencies]
  requires:
    - requests>=2.31
    - flask==3.0.0
  packages:
    - numpy = "*"
```

## json

`exists-any` is a list of top-level key names, not query paths.
Presence is `present` if any key has a non-empty object, list, or string, `true`, or a number. Otherwise presence is `absent`.
Extraction is `unsupported`. If the file is not a JSON object, extraction is `failed`.

Rule:

```yaml
  - id: plugins-json
    form: manifest
    roles: [declaration]
    filename-regex: '^plugins\.json$'
    analyzer:
      type: json
      exists-any: [plugins]
```

File `plugins.json`:

```json
{"plugins": {"lint-plugin": "1.4.0"}}
```

Output, trimmed:

```plaintext
plugins.json [manifest · references present, not extracted]
```

## xml

`exists-any` is a list of query paths.
Presence is `present` if an element with any of the paths exists, even an empty one. Otherwise presence is `absent`. Extraction is `unsupported`.

Rule:

```yaml
  - id: modules-xml
    form: manifest
    roles: [declaration]
    filename-regex: '^modules\.xml$'
    analyzer:
      type: xml
      exists-any: [config.modules.module]
```

File `modules.xml`:

```xml
<config>
  <modules>
    <module>auth-module</module>
  </modules>
</config>
```

Output, trimmed:

```plaintext
modules.xml [manifest · references present, not extracted]
```

## html

`external_scripts` must be `true`. The analyzer returns these `http://` and `https://` URLs as dependency references:

- The `src` of each `<script>` element.
- The URLs in the `imports` of a `<script type="importmap">` element.
- The URLs in `import ... from "https://..."` statements of inline scripts.

If the file has no such URL, the analyzer does not recognize the file.
The built-in `html-external-scripts` detector already reads `.html`, `.htm`, `.xhtml`, `.tmpl`, `.gohtml`, `.mustache`, `.hbs`, and `.njk` files.

Rule:

```yaml
  - id: page-templates
    form: markup
    roles: [usage]
    filename-regex: '\.liquid$'
    analyzer:
      type: html
      external_scripts: true
```

File `page.liquid`:

```html
<script src="https://cdn.example.com/chart.min.js"></script>
```

Output, trimmed:

```plaintext
page.liquid [markup · 1 dependency]
  - https://cdn.example.com/chart.min.js
```

## ini

`queries` is a list of mappings, each with a `section` and a `key`. A `key` of `*` selects every key in the section.
Section and key names are not case-sensitive.

The analyzer splits a one-line value at `;`, and a multi-line value at each line.
It parses each entry as a Python requirement. In a one-line value, it skips entries that are not valid requirements.
It also skips entries that start with `file:` or `%(`.

If no query matches, the analyzer does not recognize the file. With `generate: python-requirements`, presence is `absent` instead.
If the matched keys have no entries, presence is `absent`.

Rule:

```yaml
  - id: deps-ini
    form: manifest
    roles: [declaration]
    filename-regex: '^deps\.ini$'
    analyzer:
      type: ini
      queries:
        - section: deps
          key: install
```

File `deps.ini`:

```ini
[deps]
install = requests>=2.31; flask==3.0.0
```

Output, trimmed:

```plaintext
deps.ini [manifest · 2 dependencies]
  - requests>=2.31
  - flask==3.0.0
```

## banner-regex

`pattern` is a Go regular expression with two or more capture groups.
The first group is the dependency name, and the second is its version.
The analyzer reads only the first 4,096 bytes of the file and uses the first match. It returns one dependency reference, as `name@version`.
If nothing matches, the analyzer does not recognize the file. To match `^` at the start of each line, start the pattern with `(?m)`.

Rule:

```yaml
  - id: tool-banner
    form: vendored-file
    roles: [inventory]
    filename-regex: '^tool\.txt$'
    analyzer:
      type: banner-regex
      pattern: '(?m)^# (\S+) v?(\d+\.\d+\.\d+)'
```

File `tool.txt`:

```plaintext
# mytool 1.2.3
```

Output, trimmed:

```plaintext
tool.txt [vendored-file · 1 dependency]
  - mytool@1.2.3
```

## Related topics

- [Custom rules](custom-rules.md)
- [Dependency coverage](dependency-coverage.md)
- [Analysis states](json-output.md#analysis-states)
