# Frozen OSV application package versions

The target contains distinct `(host, repo, commit, ecosystem, name, version)`
identities from OSV Scanner 2.4.0 across the 11,000 scored pins. The comparator
is the archived DepLens `dcde92a6344b01086e1186499c61ebbccd25b411` inventory.

| Measure | Distinct identities |
|---|---:|
| OSV before filtering SBOM evidence | 4,701,587 |
| OSV with only SBOM evidence, excluded | 5,958 |
| OSV with both SBOM and independent evidence, retained | 3,844 |
| **Frozen OSV target** | **4,695,629** |
| Historical DepLens | 5,413,540 |
| Frozen target covered by historical DepLens | 4,677,228 |
| **Historical OSV-only gap** | **18,401** |

The gap spans 1,665 pins. It includes 5,609 identities on pins where
historical DepLens reported more raw versions than OSV and 1,618 where the
raw totals tied. Filtering SBOM evidence reduced the historical gap by
5,930 identities. The frozen target SHA-256 is
`dcb51132e16fe9e6bc30f0b8bf47c326619fc12056cfdad1c27ce5bf7013507b`.

## Largest historical opportunities

| Ecosystem and source | Gap identities | Pins |
|---|---:|---:|
| PyPI requirements text files | 9,917 | 1,004 |
| npm `pnpm-lock.yaml` | 2,209 | 81 |
| Swift `Package.resolved` | 1,964 | 157 |
| Maven `gradle.lockfile` | 1,853 | 6 |
| PyPI `uv.lock` | 1,299 | 322 |
| npm `yarn.lock` | 503 | 106 |

Each row counts a gap identity once for that source family. An identity can
have evidence in several families. The Gradle gaps are concentrated in
six pins. All 1,133 pnpm gaps in `febobo/web-interview` match historical
records at the same version after removing the `registry.npmmirror.com/`
prefix from the archived DepLens names. All 1,964 Swift gaps match
historical DepLens records by source path, version, and normalized
`attributes.source_url`. For PyPI requirements, 9,882 gap identities
already had a matching package name in historical DepLens.

The gap by ecosystem is PyPI 11,272, npm 2,929, Swift 1,964, Maven 1,885,
NuGet 200, RubyGems 128, Hex 11, Hackage 9, and Go 3. Historical
DepLens had another qualifying version for 4,092 gaps and the same
package name without a qualifying version for 7,125. The remaining
7,184 package names were absent from the in-scope historical references.

## Scoring and provenance

- The scored CSV supplies the pin order. The original manifest supplies the
  first 10,987 pins and the extension's attempted manifest supplies the final
  13. Only scored pins are included. The script applies the original
  application allowlist, ignored directory names, ecosystem aliases, package
  normalization, and version eligibility rules.
- OSV Scanner 2.4.0 groups results by native source path and type. Its SPDX and
  CycloneDX extractors emit `source.type=sbom`. The classifier also checks
  SCALIBR's recognized filenames for missing or unknown source types.
  CycloneDX can append a component path after a colon. SBOM evidence is
  filtered before deduplication. Independently supported identities remain
  in the target. All 120 native SBOM source groups matched the filename
  rules, and all 52,104 non-SBOM source groups were labeled `lockfile` and
  had other filenames.
- The historical gap is the full set difference between the retained OSV
  set and the historical DepLens set on each pin. A matching identity may
  come from any in-scope source within that pin.
- Raw application source, reference, and version counts match the
  published CSV for both archived scans at all 11,000 pins. All 22,000
  snapshot records match their pin manifests. An independent pass over
  the exported inventories reproduced the gap and SBOM counts for every pin.

## Files and reproduction

Run the freezer with Python 3.11 or later. It uses only local files and
requires a fresh output directory. The reference run used Python 3.12.3
and zlib 1.3.

```sh
artifact_dir=/tmp/deplens-osv-5ce84b9f/freeze
(cd "$artifact_dir" && sha256sum -c SHA256SUMS)
rebuild_dir=$(mktemp -d)
python3 docs/research/osv/freeze.py --output "$rebuild_dir/freeze"
diff -u "$artifact_dir/SHA256SUMS" "$rebuild_dir/freeze/SHA256SUMS"
```

| Artifact | Schema |
|---|---|
| `osv.jsonl.gz` | One record per retained identity. The six identity fields are scalars. Each `evidence` element contains the native `path`, checkout `relative_path` when known, `source_type`, and the scanner's original `ecosystem`, `name`, and `version`. |
| `osv-sbom.jsonl.gz` | Same fields with the excluded SBOM evidence. A coordinate can occur in both files when both evidence types exist. |
| `historical-deplens.jsonl.gz` | Archived DepLens identities and evidence with `detector` in place of `source_type`. Evidence retains the original version or the original constraint used by the scorer. |
| `historical-gap.jsonl.gz` | Target identities missing from historical DepLens, with retained OSV evidence and `gap_type` based on same-name historical references within the pin. |
| `projects.jsonl.gz` | One record per scored pin with raw source, reference, and version counts in that order, plus the retained count, overlap, and differences. |
| `pins.json` | Original pin objects in scored CSV order, including `sha` and rank. |
| `summary.json` | Totals, breakouts, source classification audit, and ranked opportunities with provenance examples. |
| `inputs.json`, `raw-inputs.jsonl.gz`, `SHA256SUMS` | SHA-256 digests of scoring code, manifests, compressed reports, report metadata, available snapshot metadata, and all generated files. |

## Limits

The target measures parity with saved scanner output within the original
application scope. The benchmark includes fixtures and examples outside
the ignored directories. OSV used an offline source scan with dependency
resolution disabled and empty local vulnerability databases. Some versions
reflect scanner conventions. For example, requirements comparison operands
can appear as versions, and a Go standard-library major.minor value can
appear with a `.99` patch. Treat individual discrepancies as candidates for
investigation. The archived reports establish observed coordinates, while
the availability of pinned source files for a current-branch replay is
measured separately.
