# Analyzer types

An analyzer reads each file that a detector selects, and returns its dependency references and its [analysis state](json-output.md#analysis-states): presence and extraction.
In a [custom rule](custom-rules.md), the `analyzer` key sets the analyzer type. Some types take more keys.
When an analyzer does not recognize a file, the next detector that matches the file can take it. See [Rule order and IDs](custom-rules.md#rule-order-and-ids).
For each of these types, the sections below list the keys and give an example.

To try an example, put the detector under `rules:` in `analyzers.yaml`, put the file in `project`, and run:

```shell
deplens --extend-rules analyzers.yaml project
```

## Types with keys

The types in the table below take more keys, in the same mapping as `type`.
Every other type in the Analyzer column of [Dependency coverage](dependency-coverage.md) takes no other keys.

| Type | Keys | Result |
| --- | --- | --- |
| [`yaml`](#yaml) | Exactly one of `query`, `exists`, `exists-any`, or `groups` | Dependency references from `query` and `groups`. Presence only from `exists` and `exists-any`. |
| [`toml`](#toml) | One or more of `queries`, `table-queries`, `exists-any`, and `table-exists-any`. Optional `exclude-keys`. | Dependency references from `queries` and `table-queries`. Presence only from the other keys. |
| [`json`](#json) | `exists-any` | Presence only |
| [`xml`](#xml) | `exists-any` | Presence only |
| [`html`](#html) | `external_scripts: true` | Script URLs and cdnjs stylesheets |
| [`ini`](#ini) | `queries` | Dependency references |
| [`banner-regex`](#banner-regex) | `pattern` | One dependency reference at most |
| [`py-requirements`](#py-requirements) | `require-compiled-lock: true` | Dependency references, only from files that look like a compiled requirements lock |
| [`bicep-images`](formats/containers-and-ci.md#cloudformation-and-azure-bicep) | `resource-apis: true` | Resource API versions and container images. Custom rules default to images alone. |
| [`python`](#python) | Exactly one of `call` or `cdk_construct` | Dependency references from a function call or a construct call |
| [`typescript`](#typescript) | `cdk_construct` | Dependency references from a construct call |
| [`terraform`](#terraform) | `resource_type` and `conditions` | Presence `unknown` and extraction `unsupported` for a matching resource |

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
The analyzer keeps every file that its rule selects, so a later detector never gets the file.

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
The analyzer keeps every file that its rule selects, so a later detector never gets the file.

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

The analyzer also reads cdnjs stylesheet links.
For scripts and stylesheets under `cdnjs.cloudflare.com/ajax/libs/<name>/<version>/`, it reports the library name and version.
The analyzer accepts cdnjs URLs that start with `//` in `src` and `href`.
It keeps the full URL in `raw` and `attributes.source_url` and sets `source_group` to `cdnjs`.

The analyzer reads assets inside Internet Explorer conditional comments such as `<!--[if lt IE 9]>...<![endif]-->`.
It skips ordinary comments.
If the file has no matching URL, the analyzer does not recognize the file.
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

If no query matches, the analyzer does not recognize the file. With `generate: [python-requirements]`, presence is `absent` instead.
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

## py-requirements

`require-compiled-lock: true` makes the analyzer recognize only a file that looks like a compiled requirements lock, for example the output of `pip-compile`.
The key defaults to `false`. Use it when a file name, such as `deps.txt` or `*.lock`, can also belong to a plain requirements file.

The analyzer recognizes the file when all of these hold:

- At least one line is a registry pin of the form `name==version`, without `-e`.
- The file has a `pip-compile` header, a `uv` header followed by its `uv pip compile` command comment, or a `--hash` option with a full SHA-256 digest on a pin.
- Every line is valid pip requirements syntax. Known file options and include directives are allowed. Continuation lines can be indented. A standalone line indented as a Markdown code block is not allowed.

The analyzer reads a recognized file like any requirements file.
The built-in `python-compiled-requirements-lock` detector uses this key for `*.lock` files.

Rule:

```yaml
  - id: compiled-deps
    form: lockfile
    roles: [resolution]
    filename-regex: '^deps\.txt$'
    analyzer:
      type: py-requirements
      require-compiled-lock: true
```

File `deps.txt`:

```plaintext
#
# This file is autogenerated by pip-compile with Python 3.12
#
requests==2.32.3
```

File `b/deps.txt`, which has no header:

```plaintext
requests>=2
```

Output, trimmed. deplens does not report `b/deps.txt`:

```plaintext
deps.txt [lockfile · 1 dependency]
  - requests==2.32.3
```

## python

Set exactly one of `call` or `cdk_construct`.
Both read only calls that the file makes through an import of `module`. These import forms work:

- `import <module>` and `import <module> as <alias>`
- `from <module> import <name>` and `from <module> import <name> as <alias>`
- `from <parent> import <last part of module>`, for a module with dots in its name

If no call matches, the analyzer does not recognize the file.

### call

`call` reads keyword arguments of a function call, for example `setup(install_requires=[...])`.

| Key | Required | Value |
| --- | --- | --- |
| `module` | Yes | The module that defines the function, for example `setuptools`. |
| `function` | Yes | The function name, for example `setup`. |
| `conditions` | Yes | A mapping with `all_of`, `any_of`, or both. Each is a list of conditions. |
| `extract` | No | A list of mappings, each with `keyword` and `literal`. |

A condition has a `keyword` and either `equals` with a string or `present: true`.
A call matches when it meets every `all_of` condition, and at least one `any_of` condition if `any_of` is set.
The analyzer uses the first call that matches.

Without `extract`, the result is presence `unknown` and extraction `unsupported`.
With `extract`, the analyzer reads each `keyword` argument as one of these `literal` values:

- `string_list`: a list of strings, for example `["requests>=2.31"]`.
- `dict_string_lists`: a dictionary of string lists, for example `{"test": ["pytest==8.0.0"]}`.

The argument can also be a name that the file assigns such a literal to before the call.
Each string becomes a dependency reference with only `raw` set.
For any other expression, the analyzer adds a `python-call-incomplete` diagnostic. The built-in `python-setup-py` detector uses `call`.

Rule:

```yaml
  - id: mybuild-package
    form: build-definition
    roles: [declaration]
    filename-regex: '^build\.py$'
    analyzer:
      type: python
      call:
        module: mybuild
        function: package
        conditions:
          all_of:
            - keyword: requires
              present: true
        extract:
          - keyword: requires
            literal: string_list
          - keyword: extras
            literal: dict_string_lists
```

File `build.py`:

```python
from mybuild import package

package(
    name="app",
    requires=["requests>=2.31", "flask==3.0.0"],
    extras={"test": ["pytest==8.0.0"]},
)
```

Output, trimmed:

```plaintext
build.py [build-definition · 3 dependencies]
  - requests>=2.31
  - flask==3.0.0
  - pytest==8.0.0
```

### cdk_construct

`cdk_construct` reads a dictionary argument of a construct call, for example an AWS CDK `CfnJob(self, "id", default_arguments={...})`.

| Key | Required | Value |
| --- | --- | --- |
| `module` | Yes | The module that defines the construct, for example `aws_cdk.aws_glue`. |
| `construct` | Yes | The construct name, for example `CfnJob`. |
| `keyword_argument` | Yes | The keyword argument whose value is a dictionary, for example `default_arguments`. |
| `within` | No | A list of keys of nested dictionaries. The analyzer enters them in order before it checks `conditions`. |
| `conditions` | Yes | A list of mappings, each with a `key` and either `equals` with a string or `present: true`. A call matches when it meets all of them. |
| `extract` | No | A mapping with `key` and `split: comma`. |

For each matching call, the analyzer splits the string value of the `extract` key at commas.
It parses each part as a Python requirement. `source_group` is the second argument of the call, the construct ID.
Without `extract`, the result is presence `absent`.
If the analyzer cannot read a call, it adds a `python-cdk-incomplete` diagnostic.
The built-in `python.cdk.aws_glue_job.python` detector uses `cdk_construct`.

Rule:

```yaml
  - id: mycdk-python-job
    form: source-code
    roles: [usage]
    filename-regex: '^jobs\.py$'
    analyzer:
      type: python
      cdk_construct:
        module: mycdk
        construct: PythonJob
        keyword_argument: settings
        conditions:
          - key: packages
            present: true
        extract:
          key: packages
          split: comma
```

File `jobs.py`:

```python
from mycdk import PythonJob

PythonJob(self, "etl", settings={"packages": "requests==2.31.0,flask==3.0.0"})
```

Output, trimmed:

```plaintext
jobs.py [source-code · 2 dependencies]
  etl:
    - requests==2.31.0
    - flask==3.0.0
```

## typescript

`cdk_construct` is the only key. It reads a properties object of a construct call, for example `new CfnJob(this, "id", {...})`.
Its keys are the same as for [python `cdk_construct`](#cdk_construct), with one difference.
Instead of `keyword_argument`, set `props_argument_index`: the position of the properties object, counting from `0`. For `new CfnJob(this, "id", {...})`, it is `2`.

The properties object can also be a variable that the file defines.
If no call matches, the analyzer does not recognize the file.
If the analyzer cannot read a call, it adds a `typescript-cdk-incomplete` diagnostic.
The built-in `typescript.cdk.aws_glue_job.python` detector uses this type.

Rule:

```yaml
  - id: mycdk-ts-job
    form: source-code
    roles: [usage]
    filename-regex: '^jobs\.ts$'
    analyzer:
      type: typescript
      cdk_construct:
        module: my-cdk-lib
        construct: PythonJob
        props_argument_index: 2
        conditions:
          - key: packages
            present: true
        extract:
          key: packages
          split: comma
```

File `jobs.ts`:

```typescript
import { PythonJob } from "my-cdk-lib";

new PythonJob(this, "etl", { packages: "requests==2.31.0,flask==3.0.0" });
```

Output, trimmed:

```plaintext
jobs.ts [source-code · 2 dependencies]
  etl:
    - requests==2.31.0
    - flask==3.0.0
```

## terraform

`terraform` reports a Terraform file that has a matching resource. It does not extract dependency references.

| Key | Required | Value |
| --- | --- | --- |
| `resource_type` | Yes | The resource type, for example `aws_lambda_function`. |
| `conditions` | Yes | A list of mappings, each with a `path` and either `equals` with a string or `present: true`. A resource matches when it meets all of them. |

A `path` starts with an argument of the resource block, for example `runtime`.
More segments, separated by `.`, select keys of an object or map value. Nested blocks are not supported.
A value that uses a variable, a reference, or a function never matches.

If a resource matches, the result is presence `unknown` and extraction `unsupported`. Otherwise the analyzer does not recognize the file.

The built-in `terraform-providers` detector runs first and takes every `.tf` and `.tofu` file that has a resource.
So a rule with this type takes a file only when you turn off `terraform-providers`.
deplens then does not report Terraform providers.

Rule:

```yaml
  - id: python-lambda
    form: deployment-definition
    roles: [usage]
    filename-regex: '\.tf$'
    analyzer:
      type: terraform
      resource_type: aws_lambda_function
      conditions:
        - path: runtime
          equals: python3.12
```

File `main.tf`:

```hcl
resource "aws_lambda_function" "api" {
  function_name = "api"
  runtime       = "python3.12"
}
```

Command:

```shell
deplens --disable-rule terraform-providers --extend-rules analyzers.yaml project
```

Output, trimmed:

```plaintext
main.tf [deployment-definition · identified only]
```

## Related topics

- [Custom rules](custom-rules.md)
- [Dependency coverage](dependency-coverage.md)
- [Analysis states](json-output.md#analysis-states)
