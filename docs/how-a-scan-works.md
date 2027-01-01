# How a scan works

deplens scans a folder in steps: it walks the files, detects dependency sources, analyzes them, runs checks, and prints a report.
This page follows one example through each step, and links to the page that explains each step in full.

## The example

The folder `example/` has these files:

```plaintext
example/
  CODEOWNERS
  package.json
  requirements.txt
  setup.cfg
  node_modules/left-pad/package.json
```

`CODEOWNERS` contains `* @team`.
`package.json` declares `react` and sets `"packageManager": "npm@10.8.0"`, and the folder has no npm lockfile.
`requirements.txt` contains `requests==2.31.0`, and `setup.cfg` lists `flask>=3.0` under `install_requires`.

```shell
deplens example
```

Example output:

```plaintext
Root: /work/example

Found 3 dependency sources:

package.json [manifest · 1 dependency]
  dependencies:
    - react@^18.2.0

requirements.txt [requirements · 1 dependency]
  - requests==2.31.0

setup.cfg [manifest · 1 dependency]
  - flask>=3.0

Found 1 policy finding:

package.json [medium] npm project has dependencies but no npm lockfile
  check: javascript-npm-lockfile-missing
  expected: package-lock.json or npm-shrinkwrap.json
  remediation: Run `npm install` and commit the generated lockfile.
```

## Walk the folder

deplens visits every file below `example/`.
It skips `node_modules` and a few other folders by default, so it never reads `node_modules/left-pad/package.json`.
It lists files in real folders only, and can also match a file by its path [through a linked folder](dependency-coverage.md#linked-folders).
For details, see [Files that deplens does not read](dependency-coverage.md#files-that-deplens-does-not-read).

## Detect dependency sources

Each detector selects files by name or path, for example the `js` detector selects `package.json`.
A file that a detector selects and recognizes becomes a dependency source, and deplens skips all other files, such as `CODEOWNERS`, without a message.
For details, see [Dependency coverage](dependency-coverage.md). To report a file that deplens skips, see [Custom rules](custom-rules.md).

## Analyze each source

The analyzer of each detector reads the file and extracts its dependencies, for example `react@^18.2.0` from `package.json`.
The label after each path, for example `1 dependency`, tells you how much deplens read from the file.
For details, see [Source entries](human-output.md#source-entries) and the [file format pages](README.md#check-what-deplens-reads-from-your-files).

## Run checks

After deplens finds all dependency sources, each check looks at each project as a whole.
`package.json` names npm as its package manager, but the folder has no npm lockfile, so the `javascript-npm-lockfile-missing` check reports a finding.
The CODEOWNERS check runs too, but `* @team` covers every source, so it reports nothing. For details, see [Checks](checks.md).

## Print the report

Without flags, deplens prints the report for people that the example shows.
With `--json`, it prints the same results as one JSON document, for scripts.
Findings do not change the exit status, so this scan exits with `0`. For details, see [Human output](human-output.md) and [JSON output](json-output.md).

## Generate dependency sources

This step runs only with `--generate`.
A software composition analysis (SCA) scanner reads only the file formats it knows, such as `requirements.txt`.
So deplens writes the dependencies of `setup.cfg` into a requirements file next to it:

```shell
deplens --generate python-requirements example
```

The report ends with the generated files, trimmed:

```plaintext
Generated 1 requirements file:
  setup.cfg (options.install_requires) -> setup.cfg-options.install_requires.generated-requirements.txt
```

The new file contains `flask>=3.0`. For details, see [Dependency source generation](generation.md).

## Related topics

- [Command-line flags](cli.md), for every flag and the page that explains it
- [Custom rules](custom-rules.md), to change which files deplens reports and which checks run
- [Glossary](../GLOSSARY.md), for the terms on this page
