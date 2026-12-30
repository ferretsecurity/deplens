# deplens documentation

Find every deplens doc here, grouped by what you want to do.

## Start here

- [How a scan works](how-a-scan-works.md): one example through each step of a scan, with a link to the page for each step

## Understand the report

- [Dependency coverage](dependency-coverage.md): which files deplens detects, and what it reads from each
- [Checks](checks.md): what each finding means, and how to fix it
- [Human output](human-output.md): each line of the default report
- [JSON output](json-output.md): the fields that `--json` prints, and the exit status

## Use deplens with other tools

- [Coverage presets](coverage-presets.md): hide the files that your software composition analysis (SCA) scanner already covers, to see the gaps
- [Dependency source generation](generation.md): write the dependencies that deplens finds into files that your scanner reads
- [Run deplens in CI](ci.md): scan every change, keep the JSON report, and fail the job on findings

## Change what deplens reports

- [Custom rules](custom-rules.md): report files that deplens skips, or turn off built-in detectors and checks
- [Analyzer types](analyzer-types.md): the analyzers a custom rule can use to read a file, and their keys

## Check what deplens reads from your files

- [Go](formats/go.md): `go.mod`, `go.sum`, dep, and Glide files
- [Python](formats/python.md): requirements files, `pyproject.toml`, `setup.py`, `setup.cfg`, `Pipfile`, Conda files, and lockfiles
- [JavaScript](formats/javascript.md): npm, Yarn, pnpm, Bun, Bower, Deno, and import map files
- [Java and other JVM languages](formats/java.md): Maven, Gradle, sbt, Mill, Ivy, Ant, and Clojure files
- [Containers, infrastructure, and CI](formats/containers-and-ci.md): Docker, Compose, Helm, Terraform, GitHub Actions, CircleCI, GitLab CI, Travis CI, and Makefiles
- [Ruby, .NET, Haskell, Elixir, Julia, and Buf](formats/other-ecosystems.md): the files of these ecosystems

## Look up details

- [Command-line flags](cli.md): every flag, with a link to the page that explains it
- [Dependency reference](dependency-reference.md): the fields of each dependency in JSON output
- [Lockfile version compatibility](lockfile-version-compatibility.md): which lockfile format versions deplens reads
- [Glossary](../GLOSSARY.md): terms used in these docs

## Contribute to deplens

- [Contributing](../CONTRIBUTING.md): build, test, and submit changes
- [Architecture](../ARCHITECTURE.md): how the code is organized
- [Maintainers](../MAINTAINERS.md): who maintains deplens
- [Security](../SECURITY.md): report a vulnerability
