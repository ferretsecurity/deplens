# npm named local records verification

The CLI was compared with baseline `ee09f339` on the six pinned lockfiles
containing the 53 winning `named local record` gaps in the `f0e38fb` investigation.
All 53 file/name/version pairs were absent before and present after.
Of those pairs, 52 have a matching source record flagged `extraneous`.
The script also checks that each file's complete reference delta consists
exactly of its explicitly named local records without matching install links.
Existing references remain unchanged.

After integrating link resolution from main `85be88e2`, the replay was repeated
against that main revision. All 53 gaps and exact additive reference deltas
still pass. The combined regression fixtures verify that installed links use
their target names and versions, and emit no extra target references. The
link fixture also now reports its explicit unlinked `uninstalled@8.0.0` record.

| Repository | Pin | Lockfile | Recovered pairs |
| --- | --- | --- | ---: |
| ToolJet/ToolJet | `1457aa8d1df81736722478b1669bf0ef67fc216f` | `frontend/package-lock.json` | 47 |
| continuedev/continue | `5522c6f44ca0ac3528b37244818fbfa39b5af470` | `packages/continue-sdk/typescript/package-lock.json` | 1 |
| github/awesome-copilot | `43a11657b19afaa96568f4736a14f80583b8f583` | `cookbook/copilot-sdk/nodejs/recipe/package-lock.json` | 1 |
| microsoft/monaco-editor | `e9e9150579fa9c3681559eb8370e8df10d9f01b3` | `monaco-lsp-client/package-lock.json` | 1 |
| parallax/jsPDF | `20d32998267745aa5336e299baa65d4f45916fb5` | `examples/vite/package-lock.json` | 1 |
| veilid/veilid | `0ec4c66b74c44a53eb7365f0ec3140184c45e1e3` | `veilid-wasm/example/test-bench/package-lock.json` | 2 |

## ToolJet CLI example

The original ToolJet source record is:

```json
"../plugins/packages/airtable": {
  "name": "@tooljet-plugins/airtable",
  "version": "1.0.0",
  "extraneous": true
}
```

Filtering the actual `--json` dependencies for `@tooljet-plugins/airtable`
returns `[]` before. After:

```json
[
  {
    "package_type": "npm",
    "raw": "@tooljet-plugins/airtable@1.0.0",
    "name": "@tooljet-plugins/airtable",
    "version": "1.0.0"
  }
]
```

The missing `source_group` is intentional. The record proves lockfile evidence,
but does not establish installation, reachability, or direct dependency status.

## Reproduce

Build the baseline and changed revisions as separate binaries. Pass the original
investigation directory containing `causes.csv` and compressed `inputs/`:

```sh
python3 scripts/verify-npm-named-local.py \
  /path/to/deplens-before /path/to/deplens-after \
  /path/to/investigations/npm /tmp/npm-named-local-evidence
```

The script performs offline scans, asserts all 53 gaps and exact reference
deltas, and writes full before/after CLI JSON for each pin into the output
directory. Sorted pin order matches the table above.

Focused regression tests cover npm v2 and v3 through both `package-lock.json`
and `npm-shrinkwrap.json`. They check separate versions, named records without
versions, empty source groups, linked-target exclusion, root identity exclusion,
unnamed path exclusion, and presence when only a named local record exists.
The positive tests fail on the baseline.

```sh
go test ./internal/analyze \
  -run 'Test(PackageLockNamedLocalOnlyPresence|DefaultRulesScanPackageLockNamedLocalRecords)' \
  -count=1
```
