# Go

## Go

The `go-mod` analyzer records matching module or local directory replacements on the declared requirement.

The `go-sum` analyzer emits one Go reference per distinct module path and version. Archive and `/go.mod` checksum records collapse into the same reference, including versions with only a `/go.mod` record. Module path suffixes and distinct versions remain intact. These references provide integrity evidence, not the selected build list.

## Go module requirements

Each `go.mod` requirement produces one reference with `package_type: "golang"`,
`name` and `raw` set to the module path, and `version` set to the required
version. A requirement marked `// indirect` has `source_group: "indirect"`.
`relationship` is omitted.
Go has no lockfile, and `go.sum` holds only checksums. In a tidy module,
`go.mod` names the version the build uses, so deplens reports it as `version`.

For example, `testdata/go/mod-direct-only/go.mod` contains:

```plaintext
require (
    github.com/google/uuid v1.6.0
    golang.org/x/text v0.25.0 // indirect
)

replace github.com/google/uuid => ../uuid
```

deplens reports these references:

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
  }
]
```

A requirement keeps its declared `name` and `version`. When the same
manifest contains a matching `replace` directive, `attributes.replacement_name`
and `attributes.replacement_version` identify the target module. A local
directory target has only `attributes.replacement_path`, with the path as
written in the manifest. A version-specific match takes precedence over a
replacement for all versions of that module. Unmatched directives add no
dependency entries.

## Go checksum references

`go.sum` sources retain form `checksum-file` and role `integrity`. Each distinct
module path and version produces one reference with `package_type: "golang"`,
`name` set to the module path, and `version` set to the recorded version.
`raw` contains the module path, a space, and the version. A trailing `/go.mod`
on the recorded version is removed before deduplication. Module path suffixes
such as `/v2` remain intact. Checksums are not exported or verified. These
records may include historical versions and do not describe the selected build
list or direct versus indirect requirements.
