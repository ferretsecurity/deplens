# Go

deplens reads these Go files.
For the fields of each dependency, see [Dependency reference](../dependency-reference.md).

| File | Detector | What deplens reports |
|------|----------|----------------------|
| Go binaries | `go-build-info` | Module dependencies in [embedded build information](#embedded-build-information). |
| `go.mod` | `go-mod` | Module requirements, the minimum Go version, and the suggested toolchain. See [go.mod](#gomod). |
| `go.sum` | `go-sum` | Each module version that has a checksum. See [go.sum](#gosum). |
| `Gopkg.toml` | `go-gopkg-toml` | Each `[[constraint]]` and `[[override]]`, with its version constraint. |
| `Gopkg.lock` | `go-gopkg-lock` | Each `[[projects]]` entry, with its revision. |
| `glide.yaml` | `go-glide-yaml` | Each `import`, `testImport`, and `testImports` entry, with its version constraint. |
| `glide.lock` | `go-glide-lock` | Each `imports` and `testImports` entry, with its revision. |
| `go.work` | `go-work` | The file only, as `identified only`. |
| `Godeps/Godeps.json` | `go-godep` | The file only, as `identified only`. |

`identified only` means that deplens found the file but does not read it.

## Embedded build information

deplens checks extensionless files, `.exe` and `.bin` files, and platform suffixes such as `-linux-amd64`.
It reads the build information without running the program.
A Go release recorded in `GoVersion` gives the runtime dependency `stdlib`, even when the binary has no external modules.
For example, `go1.24.4` gives version `1.24.4`.

Each external dependency has its module path in `name`, the recorded version in `version`, and `deps` in `source_group`.
The relationship is `inconclusive` because the binary does not distinguish direct and indirect requirements.
deplens skips the main module and keeps replacements in the same attributes as for `go.mod`.

## go.mod

deplens reports Go build requirements as `generic` dependencies named `go` with `scope: "build"`.
The `source_group` field identifies the directive.

- `go 1.23` sets the minimum Go version. Its `version_constraint` is `>= 1.23`.
- `toolchain go1.23.4` suggests a toolchain. Its `version` is `1.23.4`. `toolchain default` adds no dependency.

A placeholder such as `{{project}}` or `${PROJECT}` in the module path can prevent Go from parsing the file.
In that case, deplens skips the module line and tries to parse the rest of the file.
If the rest parses and contains a `require` entry, deplens reports the requirements with `partial` extraction and the original parse error.
The `go-sum-missing` check still needs a valid module file.

For other parse errors, deplens checks for literal directives immediately after an unquoted, single-line `module` declaration.
When it recovers a build requirement, deplens reports partial extraction and includes the parse error in a warning.
It skips all module requirements in that file.

Each `require` entry is one dependency with `package_type: "golang"`.
`name` and `raw` hold the module path, and `version` holds the required version.
Go has no lockfile. In a tidy module, `go.mod` names the version that the build uses, so deplens puts it in `version`, not in `version_constraint`.
A requirement marked `// indirect` has `source_group: "indirect"`.

For example, `testdata/go/mod-direct-only/go.mod` has:

```plaintext
require (
    github.com/google/uuid v1.6.0
    golang.org/x/text v0.25.0 // indirect
)

replace github.com/google/uuid => ../uuid
```

deplens reports:

```json
[
  {
    "package_type": "golang",
    "raw": "github.com/google/uuid",
    "name": "github.com/google/uuid",
    "version": "v1.6.0",
    "attributes": {"replacement_path": "../uuid"}
  },
  {
    "package_type": "golang",
    "raw": "golang.org/x/text",
    "name": "golang.org/x/text",
    "version": "v0.25.0",
    "source_group": "indirect"
  },
  {
    "package_type": "generic",
    "raw": "go 1.25.0",
    "name": "go",
    "version_constraint": ">= 1.25.0",
    "source_group": "go",
    "relationship": "direct",
    "scope": "build"
  }
]
```

A `replace` directive adds attributes to the requirement it matches. The requirement keeps its own `name` and `version`.

- A module target sets `replacement_name` and `replacement_version`.
- A local directory target sets `replacement_path`, as the file writes it.
- When a directive for one version and a directive for all versions both match, the one for the version wins.
- A directive that matches no requirement adds nothing.

## go.sum

`go.sum` holds checksums, not a list of dependencies.
deplens reports one dependency for each module path and version in it.
`name` is the module path, `version` is the version, and `raw` has both, separated by a space.
A line for `<version>/go.mod` counts as the same version.
deplens does not report or verify the checksums.

For example, this `go.sum`:

```plaintext
example.com/lib v1.0.0 h1:archive
example.com/lib v1.0.0/go.mod h1:mod
example.com/lib v1.1.0/go.mod h1:only-mod
example.com/lib/v2 v2.0.0 h1:archive
```

gives three dependencies, with these `raw` values:

```plaintext
example.com/lib v1.0.0
example.com/lib v1.1.0
example.com/lib/v2 v2.0.0
```

The three dependencies are not the versions that the build uses. `go.sum` also lists versions that Go read only while it chose versions, such as `v1.1.0` here, which has only a `/go.mod` line. It does not say which modules are direct. For the versions that the build uses, read `go.mod`.

## dep and Glide files

- In `Gopkg.lock` and `glide.lock`, `version` is the commit revision. `Gopkg.lock` keeps the tag or branch in `attributes.source_tag` or `attributes.source_branch`.
- Lockfile entries and `[[override]]` entries have `relationship: "inconclusive"`, because these files do not say which dependencies are direct.
- `testImport` and `testImports` entries have `scope: "test"`.

## Related topics

- [Dependency reference](../dependency-reference.md), for the fields of each dependency
- [Checks](../checks.md), for `go-sum-missing`, which reports a Go module with external dependencies and no `go.sum`
- [Dependency coverage](../dependency-coverage.md), for every built-in detector
