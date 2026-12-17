# deplens documentation

Find every deplens doc here, grouped by what you want to do.

<!-- Add this section only when the repository has an overview page:
## Start here

- [How <name> works](<overview>.md): <one line> -->

## Understand the report

- [Dependency coverage](dependency-coverage.md): which files deplens detects, and what it reads from each
- [Checks](checks.md): what each finding means, and how to fix it
- [JSON output](json-output.md): the fields that `--json` prints, and the exit status

## Work with your scanner

- [Coverage presets](coverage-presets.md): hide the files that your software composition analysis (SCA) scanner already covers, to see the gaps
- [Generate dependency sources](generation.md): write the dependencies that deplens finds into files that your scanner reads
- [Scan generated Python requirements in CI](generated-requirements-vendor-ci.md): pass generated requirements files to a vendor scanner in CI

## Change what deplens reports

- [Custom rules](custom-rules.md): report files that deplens skips, or turn off built-in detectors and checks
- [Analyzer types](analyzer-types.md): the analyzers a custom rule can use to read a file, and their keys

## File formats

- [Go](formats/go.md): what deplens reports for each Go file
- [Python](formats/python.md): what deplens reports for each Python file
- [JavaScript](formats/javascript.md): what deplens reports for npm, Yarn, pnpm, Bun, Bower, Deno, and import map files
- [Java and other JVM languages](formats/java.md): what deplens reports for Maven, Gradle, sbt, Mill, Ivy, Ant, and Clojure files
- [Containers, infrastructure, and CI](formats/containers-and-ci.md): what deplens reports for container, infrastructure, and CI files
- [Ruby, .NET, Haskell, Elixir, Julia, and Buf](formats/other-ecosystems.md): what deplens reports for each file of these ecosystems

## Look up details

- [Dependency reference](dependency-reference.md): the fields of each dependency in JSON output
- [Scan and extraction notes](extraction-notes.md): what deplens reads and extracts from each file format
- [Lockfile version compatibility](lockfile-version-compatibility.md): which lockfile format versions deplens reads
- [Glossary](../GLOSSARY.md): terms used in these docs

## Contribute to deplens

- [Contributing](../CONTRIBUTING.md): build, test, and submit changes
- [Architecture](../ARCHITECTURE.md): how the code is organized
- [Maintainers](../MAINTAINERS.md): who maintains deplens
- [Security](../SECURITY.md): report a vulnerability
