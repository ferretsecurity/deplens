# Gradle lockfile replay

The historical parser rejected 103 lockfiles on eight scored pins at a
populated `empty=` marker. The isolated patch recovered 102 dependency
lists and one valid empty lockfile. Three control files were unchanged.
Every historical failure reproduced on the expected line. No affected
buildscript lockfile was found.

| Repository | Recovered files | Newly matched versions |
|---|---:|---:|
| ChenYilong/CYLTabBarController | 18 | 566 |
| Edge0-AI/Edge0 | 2 | 150 |
| RunanywhereAI/runanywhere-sdks | 4 | 0 |
| bitwarden/android | 1 | 51 |
| dagster-io/dagster | 1 | 231 |
| datahub-project/datahub | 69 | 819 |
| pastelsky/bundlephobia | 6 | 36 |
| permissionlesstech/bitchat-android | 2 | 0 |
| **Total** | **103** | **1,853** |

The eight pins had 1,911 historical misses before the change and 58 after.
No previously reported version disappeared. The exact-pin replay used
72 cached files and 34 additional public lockfiles. Both binaries ran
with `--json` in isolated network namespaces. The isolated test suite
passed with `GOPROXY=off go test ./...`.

## Reproduce the target comparison

With the frozen files present, build the CLI at the parent and fix commits
as `$before` and `$after`. The following comparison selects OSV evidence
on the six pins with target misses. The original eight-pin audit also
covered parser errors on two pins without missing Gradle versions.

```sh
rx='(^|/)gradle\.lockfile$'
python3 docs/research/osv/replay.py prepare --path "$rx"
python3 docs/research/osv/replay.py compare --path "$rx" \
  --before "$before" --after "$after" --out "$out"
```

The original isolated run used base `eaacb696` plus only the Gradle
parser patch. SHA-256 digests of the local evidence follow.

| File | SHA-256 |
|---|---|
| Input manifest | `3f506979d30ddf3b31afd2f368e6ba269e88ddfb6a635e2a7452cfcea1b0efaf` |
| Before binary | `4bffefc13e9912fc87dc3e129884ab95193f305e9ed2d8f86939728d2a9dc787` |
| After binary | `e7f943069e8f5365c00648a263a40eabf55ecd2c2741dafef88077382e3a3caf` |
| Gained identities | `2c35b913ea507108e0550f64b6d5fdb1965d3496857434a0fed46baeb5c54849` |
