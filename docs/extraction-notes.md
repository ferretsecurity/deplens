# Scan and extraction notes

Each file format has its own rules for what deplens reads, what it extracts, and where extraction stops.
Use these notes to check why a dependency reference is or is not in the scan output.

## Files and output

Scans skip named pipes, sockets, devices, and symlinks to these files before reading them or using them as project evidence. Symlinks to regular files keep their scan-relative paths, and broken matching symlinks retain read-failure diagnostics. Scans do not traverse symlink directories. CODEOWNERS policy inputs keep their separate rules and require a regular file, rejecting symlinks.

For the fields of `--json` output, including `lockfiles` and the exit status, see [JSON output](json-output.md).

## Project identities

`python-uv` and `dotnet-deps-json` report [project identities](dependency-reference.md#project-identities) separately from dependencies. These include versioned uv editable roots, virtual projects, explicit workspace entries and .NET project libraries. An editable root also appears as a path dependency when a resolved edge from another package uniquely selects it.
