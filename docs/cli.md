# Command-line flags

Use this list to find the page that explains a deplens flag.

```shell
deplens [flags] [path]
```

deplens scans `path`, or the current folder when you give no path.
It takes at most one path, and all flags must come before it.
Give the repository root as `path`, because deplens [does not read files outside](dependency-coverage.md#files-that-deplens-does-not-read) `path`.

deplens accepts each flag with one or two dashes.
`deplens --help` prints one dash, and these docs use two.

## Flags

| Flag | What it does | Details |
| --- | --- | --- |
| `--json` | Prints the report as JSON. | [JSON output](json-output.md) |
| `--show-without-dependencies` | Shows sources without dependency references in the human output. | [Source entries](human-output.md#source-entries) |
| `--ignore <names>` | Skips folders with these names, instead of the default folders. | [Files that deplens does not read](dependency-coverage.md#files-that-deplens-does-not-read) |
| `--extend-rules <file>` | Adds the detectors and checks of a rule file to the built-in rules. Repeatable. | [Report a file that deplens skips](custom-rules.md#report-a-file-that-deplens-skips) |
| `--rules <file>` | Replaces the built-in rules with a rule file. | [Replace the built-in rules](custom-rules.md#replace-the-built-in-rules) |
| `--disable-rule <id>` | Turns off one detector. Repeatable. | [Turn off a detector](custom-rules.md#turn-off-a-detector) |
| `--disable-check <id>` | Turns off one check. Repeatable. | [Turn off a check](checks.md#turn-off-a-check) |
| `--exclude-preset <name>` | Hides the files that your scanner already reads. Repeatable. | [Find the files your scanner misses](coverage-presets.md#find-the-files-your-scanner-misses) |
| `--generate <format>` | Writes dependency files that scanners read. | [Generate files](generation.md#generate-files) |
| `--overwrite-generated` | With `--generate`, replaces generated files that already exist. | [Generate files again](generation.md#generate-files-again) |
| `--version` | Prints the deplens version instead of scanning. | |
| `--help` | Prints the usage and the flags. | |

## Related topics

- [Exit status](json-output.md#exit-status): what each exit status means
- [Error: `expected at most one path argument`](custom-rules.md#error-expected-at-most-one-path-argument)
