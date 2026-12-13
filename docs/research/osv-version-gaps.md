# OSV application version coverage

Start 2026-12-13 13:28:55 UTC. Hard deadline 2026-12-13 19:28:55 UTC.
Branch base `eaacb696cf91f1c524ce566c1cd7bcf29ab6017e`.

## 13:28:55 UTC · Baseline design

Freeze OSV 2.4.0 application identities by host, repository, commit,
normalized ecosystem, package and version. Remove SBOM evidence before
deduplication. Retain independent evidence. Measure the set difference
against DepLens across all 11,000 pins regardless of per-repository totals.
Keep unavailable evidence unresolved. Each improvement percentage uses
the previous global remaining gap as its denominator.

## 13:30 UTC · Source selection

The scored CSV selects the cohort. The original pin file is under
`four-tool-11100`. The additional pins are in
`four-tool-11000-scored/attempted-pins.json`. Both tool manifests identify
OSV-Scanner 2.4.0 and DepLens `dcde92a6344b01086e1186499c61ebbccd25b411`.
`git diff --stat dcde92a6 eaacb696` shows Python setup extraction as
the only production change to replay for the starting baseline.

The original runner deleted temporary source trees. Reuse local exact-pin
files first and cache missing public source files by commit for offline
CLI replay. Keep third-party content outside Git. Compare the same files
before and after each change and check losses independently of gains.

Start with Python requirements and Gradle lockfiles. The earlier analysis
of repositories where OSV had higher totals suggests these are useful
places to look. That subset is excluded from all progress calculations
as a standalone benchmark. Check whether requirements differences reflect
ranges and whether missing Gradle records are valid locked modules.
