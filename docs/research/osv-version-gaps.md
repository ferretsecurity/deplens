# OSV application version coverage

Start 2026-12-13 13:28:55 UTC. Hard deadline 2026-12-13 19:28:55 UTC.
Branch base `eaacb696cf91f1c524ce566c1cd7bcf29ab6017e`.
[Experiment results (TSV)](osv-version-gaps.tsv) lists each trial and decision.
[Gap sources and examples](osv-version-sources.md) compares the 13,330 checkpoint with the latest counts.
Strict gains use the previous strict gap as the percentage denominator.
Blank counts precede the freeze. Conservative totals reflect the evidence
available at each step and can rise after an audit.


## Six-hour result

The experiment ended at 19:28:55 UTC with **13,245 strict gaps** and
**13,292 conservative gaps**. The historical comparison across 11,000
pins had 18,401 gaps. Five already matched on the starting branch.
The changes recovered 5,151 more, closing 28.00% of the 18,396 starting
strict gaps. The [ledger](osv/ledger.md) records 5,156 strict matches
and 47 holds. The [remaining identities by cause](osv/residual-d958facf.json)
include 9,700 range endpoints.

The [combined replay](#1906-utc--combined-offline-replay) verified all
29,318 gap evidence pairs at 1,665 pins and lost no staged native OSV
matches. It lacked 15,510 auxiliary paths. The archive covers 5f01f217.
The subsequent pnpm metadata change at b5095f51 preserved all scores
on the five affected locks. The full replay was not repeated for it.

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

## 13:33 UTC · Gradle candidate

The saved DataHub scan rejected 69 of 72 lockfiles. The parser recognized
only a bare `empty=` marker. Populated markers list configurations with no
locked dependencies. Skip the reserved key after splitting the line.
A pinned smoke test recovered `jakarta.annotation:jakarta.annotation-api@3.0.0`.
A marker alone produced no dependencies. The implementation run passed
`go test ./...`. Global credit awaits comparison with the frozen set.

## 13:35 UTC · Python requirements triage

Examined 13 pinned files. The inline find-links candidate passed
`go test ./...` and recovered two declarations in offline CLI tests
(torchvision 0.5.0 and jax 0.4.25). The corresponding OSV values include
the option and URL, so neither is a countable target under the frozen
scorer. Shelved the patch with zero credited gains.

OSV also reports the lower bound of `accelerate>=1.8.1` as a version.
Keep the range intact. DepLens already records the exact constraint in
`scikit-learn == 1.0.1`, but the scorer leaves a space after removing
the operator. Leave the scorer unchanged. The discovery rules explicitly
exclude joined names such as `requirementsdev.txt`, so broadening the
match needs separate evidence about false positives.

## 13:38 UTC · Historical inventory frozen

`python3 docs/research/osv/freeze.py` reproduced both tools’ source,
reference and version totals on all 11,000 scored pins. Removing SBOM
evidence eliminated 5,958 identities and retained 3,844 that also had
independent support. The result is 4,695,629 OSV identities. Historical
DepLens reported 5,413,540, including 4,677,228 in the target. That leaves
18,401 misses across 1,665 pins, including 7,227 misses where DepLens
reported at least as many versions as OSV before SBOM filtering.

The [checksums](osv/frozen.sha256) pin the local artifacts. The
[replay tool](osv/replay.py) compares offline CLI runs on identical
inputs. Its synthetic tests exercised cumulative credit, regression
rejection, missing sources, baseline mismatch and cache tampering.
Historical counts remain separate from the branch baseline until the
setup.py replay is reconciled.

## 13:39 UTC · uv.lock origin change rejected

Replayed 17 exact lockfiles from seven pins. All 584 LlamaIndex misses
in these locks were editable project roots at `.`. Six Stagehand records
were virtual workspace projects. Counting them as dependencies would
change the meaning of the inventory. A trial corrected six directory
origins and changed no versions. Shelved it. Focused uv tests passed.
A concurrent Yarn regression test failed during the combined suite.

## 13:41 UTC · Branch baseline from local sources

The [freezer audit](osv/freeze.md) independently reconciled the exported
sets at all 11,000 pins. The local baseline replay verified 15 exact
setup.py files with both CLIs and matched historical source records.
Local trees established setup.py coverage on 48 pins and individual files
provided partial evidence on another 14. Two full scans agreed with
the file replay. Eight additional versions across three pins yielded
zero target gains and zero losses. The provisional gap stays at 18,401.
There were 1,172 unavailable candidate paths across 602 pins. Further
source acquisition is needed to improve confidence in the baseline.

Build from an extracted `git archive eaacb696` with Go 1.27.5. Run the
second command from the research worktree using the original benchmark
directory, the absolute binary path and a fresh output directory.

```sh
GOTOOLCHAIN=local GOPROXY=off GOSUMDB=off go build -mod=readonly -o "$BASE_CLI" ./cmd/deplens
python3 -B docs/research/osv/base.py "$BENCH" "$BASE_CLI" "$FRESH_OUT"
```

## 13:41 UTC · Swift package identities

All 1,964 Swift misses across 157 pins matched the URL and version on
the same path in DepLens, covering all 3,164 evidence paths. An offline
`deplens --json` replay confirmed 255 matches in 13 pinned lockfiles.
Swift tests passed. DepLens uses the SwiftPM identity and stores the
URL separately, while OSV names the package by URL. Documented that
difference. Retain all 1,964 misses under the frozen rules. No aliases
were added and the provisional gap remains 18,401.

## 13:44 UTC · Expanded branch baseline

Replayed 1,244 exact-commit setup.py files across 688 pins, including all
1,140 paths in the historical DepLens inventory. Both CLIs ran offline.
The historical source records matched. The branch base added 350 versions
across 91 pins, including the eight found locally, and lost none. Five
additions were in the frozen target, so the **working starting gap is
18,396**. These five came from OpenAPI Generator (two), ElastAlert,
Google Research and Spinning Up. They were already present at branch base.

We reused 15 files and fetched 1,229 at full commit IDs. Of 1,032 additional
root probes, 950 returned HTTP 404. Another 24 paths suggested by Syft
were unavailable. Unobserved nested manifests are possible. No credit
was given for unavailable sources. This is a differential baseline, with
unchanged sources carried forward from the original reports.

Run from the worktree root after the local replay, using its output
under `$work/base/final` and binary at `$work/base/deplens-eaacb696`.

```sh
work=/tmp/deplens-osv-5ce84b9f
python3 -B docs/research/osv/setup_inputs.py prepare --workers 20
python3 -B docs/research/osv/setup_inputs.py score --workers 8
python3 -B docs/research/osv/setup_inputs.py compare
```

The SHA-256 of the five gained identities is
`54cdcbbda4eb4368af30285c2eb461c9f028ffb08069e5cc15943034254d10ac`.

## 13:45 UTC · Gradle accepted

The [isolated CLI replay](osv/gradle.md) recovered all 103 rejected
files on eight pins. Six pins contributed 1,853 distinct target matches
and there were no lost versions. These Maven identities are disjoint
from the five baseline PyPI additions. The remaining global gap fell
from **18,396 to 16,543** (10.07%). The isolated Go suite passed.

## 13:45 UTC · Bun format version zero accepted

A missing format field decoded to the same integer as an explicit zero.
Distinguish null or absent fields from a supported format number.
The only affected pin was github-linguist/linguist at
`a222cb962aa0ee107021a2a5f612e37b2dca8383`. Its sample
`samples/JSON/filenames/bun.lock` is in scope. Offline CLI replay went
from zero to 156 versions with no losses. All 156 are unique target
matches. The working gap fell from **16,543 to 16,387** (0.94%).
The isolated Go suite passed. This measures coverage of a sample file.

Reproduce with `replay.py prepare` and `replay.py compare` as in the
[Gradle replay](osv/gradle.md), using `--path '(^|/)bun\.lock$'`.
The isolated comparison used the Gradle gains as prior matches. Its raw
remaining count of 16,392 includes the five baseline PyPI matches.
Subtract those once to get the working gap. The source SHA-256 was
`0301aa0b840369b4fa279897e567b29752aaf8420267b79cab946d3e2dd27393`.
The gained JSONL SHA-256 was
`2348048b6caac3169b3e82c07789da457155f3661b02ffb61546d9e1a799ffcf`.
The same audit confirmed the earlier 1,853 matches exactly equal the
full frozen Gradle gap.

## 13:47 UTC · Yarn Classic quoted fields accepted

The original combined sample recovered 356 target matches on 11 files.
It changed alias and local-link behavior as well. Isolated only quoted
version keys and checked the full frozen Yarn cohort. The regression test
failed before and passed after. The isolated `go test ./...` suite passed.

Used `replay.py prepare` and `replay.py compare` with
`--path '(^|/)yarn\.lock$'` on 119 files at 106 pins. All baseline checks
matched. The two changed lockfiles contributed 3,159 additional versions,
all confirmed at direct quoted fields. Of those, 307 in Vue Material
and one in lightGallery were still missing from the frozen target.
There were no lost versions or unavailable files. The working gap fell
from **16,387 to 16,079** (1.88%). The 195 remaining Yarn misses include
186 alias targets, six names with a trailing quote, two headerless fixture
versions and one workspace naming difference.

## 13:50 UTC · Baseline reproduction and requirements audit

Removed two dependencies on intermediate files from the expanded replay.
A fresh, network-isolated run with the pinned cache reproduced the six
identity files and summary byte for byte. The baseline delta is unchanged.

Audited all 9,917 historical requirements misses across 1,004 pins.
`replay.py prepare` selected requirements text files and 42 include paths.
The offline classifier checked source lines, includes, archived reports
and Python packaging 24.0 syntax. A repeat produced the same SHA-256,
`f893bd8c687ff4afcd9e4025f55f6e3ddfb29aabe9d26d6f02a979758ddf39d0`.

| Evidence | Historical identities |
|---|---:|
| Comparison operands (8,779 >=, 741 ~=, 96 <=) | 9,616 |
| Spaced exact pins already extracted | 183 |
| Exact pins outside the filename rules | 14 |
| Exact pins with legacy sys.platform markers | 2 |
| Invalid declarations or scanner tokens | 37 |
| Unavailable due to GitLab rate limits on 16 paths | 65 |

The table includes the five historical identities recovered by setup.py
at branch base. These classifications alone earn no credit.

## 13:51 UTC · pnpm registry-qualified keys accepted

The parser included a registry host in package names. For v5 and v6
keys, require agreement with the package store’s explicit name and
exact version. Preserve the full root locator and peer information.

Replayed 99 files on 81 pins using `replay.py prepare` and `compare`
with `--path '(^|/)pnpm-lock\.yaml$'`. Strict comparison exited 1
on 2,212 replaced coordinates. A separate path-level audit checked
each replacement against the package store. All kept the same version
and path and removed only the registry prefix. All 117,725 existing
OSV matches remained. No files were unavailable. Isolated
`go test -count=1 ./...` and `go vet ./...` passed.

The 2,052 new target matches were exclusive to pnpm evidence. This
reduced the working gap from **16,079 to 14,027** (12.76%). Of 157
remaining pnpm misses, 154 lacked the expected name at the evidence
path and three had a different version. The verified gains SHA-256 is
`0d88cc5812582598a919eefd95983d4688da64f60169fe93a4b15d58694dcfc9`.

## 13:51 UTC · NuGet traversal trial rejected

All 80 selected props identities matched across 27 exact files on 23 pins.
The first trial narrowed XML traversal and dropped declarations inside
Target item groups in separate compatibility fixtures. Rejected that
version and requested replay with the existing traversal preserved.
No change to the working gap of 14,027.

## 13:54 UTC · NuGet MSBuild references accepted

Restored the original traversal. The existing project analyzer now reads
Directory.Build.props and Directory.Build.targets. Central package files
also extract PackageReference items. Conditions and version constraints
remain intact. Removal entries add no dependencies.

Built the isolated variant from `8eb37f26`. Replayed 27 cached files on
23 pins with `replay.py compare` and
`--path '(^|/)Directory\.(Build\.(props|targets)|Packages\.props)$'`.
All 80 misses matched, 58 from Directory.Build.props and 22 from
Directory.Packages.props. No losses or unresolved inputs. No targets
files were selected by this benchmark. Regression fixtures verify
target bodies and pre-existing project behavior. Both the shared and
isolated `go test ./...` runs passed. Working gap **14,027 to 13,947**
(0.57%). The gained JSONL SHA-256 is
`7725df3150934517e25430418ad44be607e05e9a6d4666cdd041135212d5434f`.

## 13:56 UTC · Legacy Python marker accepted

The validator now accepts the exact legacy spelling `sys.platform`.
The regression test failed before and passed after. The isolated replay
used `deplens --json` on 4,014 cached paths across 997 commits with
networking disabled. Sixteen paths were unavailable. All 12 active
declarations retained the original marker. Five comparisons stayed
constraints, two names had no version and five exact occurrences yielded
two distinct target gains, pyhook 1.5.1 and pypiwin32 223. The original
and patched CLIs lost no sources or previously extracted versions.
Both passed `go test -count=1 ./...` and the candidate passed
`go vet ./...`. Working gap **13,947 to 13,945** (0.01%).
Gains SHA-256 `ca87c8557ed1140218617fa089b20eb1661c16701ecab051372081886c5c9133`.

## 13:56 UTC · Full uv.lock classification

Both CLIs recognized all 1,311 exact lockfiles cited by 1,299 historical
misses across 322 pins. Of the 1,268 editable roots, 1,251 had no incoming
dependency from another package. Another 31 were virtual projects.
Investigate the 17 editable roots that also had explicit incoming edges.
Do not credit project metadata alone.

## 13:57 UTC · NuGet residual audit

Checked 24 files at 11 exact commits with `replay.py prepare` and path
pattern `\.(deps\.json|csproj)$`. All 98 candidate package versions in
runtime manifests had explicit package type, target node and incoming
edge. Twelve had direct root references and 86 had only transitive
references. Exclude project and assembly entries from the candidate
parser. The 16 project records, two assembly references and four names
with trailing whitespace remain in the frozen gap. No gains credited yet.

## 13:58 UTC · Smaller cohorts and filename control

The smaller-cohort audit found 35 valid-input misses among 118 identities.
Forty offline controls isolated the causes. Test Meteor shrinkwrap schemas,
npm v1 aliases, hashed Stack coordinates and explicitly empty Maven
properties. Keep five declarations from an invalid XML document separate.
Other cases include 75 semantic differences, one ambiguous npm entry and
two unavailable files. Two npm identities also have Yarn evidence.

A filename-only expansion to CamelCase requirements files recovered 14
matches on two pins in isolated replay. It also treated a prose heading
as a package and changed the winning detector inside requirements
directories. Rejected that variant. Test a fallback that requires
structured requirement syntax. Working gap remains 13,945.

## 13:59 UTC · Bundler platform suffixes accepted

Split the gem release and platform at the first hyphen as Bundler does.
The complete spec stays in raw and separate variants retain their own
references. The strict replay on 65 files at 62 pins rejected 752 changed
coordinate strings. A wider audit of 721 historical files compared
50,877 references across the 681 files emitted by both builds.
Every one of 2,570 changed references preserved its release, platform,
raw text and origin metadata. All 90 dotted prereleases stayed intact.
The 1,852 old platform-qualified coordinates replaced across that wider
set included zero OSV matches. No target versions were lost.

Used `replay.py compare` with `--path '(^|/)Gemfile(\.next)?\.lock$'`,
followed by a multiset comparison per source path against the original
lockfile specs. The isolated `go test ./...` run passed. All 128 target
misses matched, including the formerly unavailable GitLab pin recovered
from the exact Git tree. Working gap **13,945 to 13,817** (0.92%).
Gains SHA-256 `c7eb50789a564d31c9dd1a9d11e796fec6fd0b9a7322ab999edb2d5bbc84ef4b`.

## 13:59 UTC · Yarn alias candidate rejected

Offline comparison of 119 lockfiles recovered 186 targets but removed
two prior matches in giscus and scaffold-eth. A third loss in HHVM was
unresolved at repository scope. All 381 changed references kept their
versions. The issue involved shorthand alias selectors without a range.
Retest complete selectors separately and expand the sample to historical
lockfiles outside the gap set. Working gap unchanged at 13,817.

## 14:00 UTC · Other Python sources

In pypi-other, `commands.sh` checked 57 identities at 13 commits.
Includes preserved 46 lower bounds. Eleven Git package versions were
present in Poetry locks. Defer credit until the parser replay.
Gap unchanged at **13,817**.

## 14:02 UTC · Hackage Stack suffixes accepted

Extract the Hackage release before a valid SHA-256 digest and size suffix
and keep the full coordinate in raw. Malformed suffixes remain diagnostics.
Replayed the isolated patch against `6b2e7039` with `deplens --json` on
176 cached files at 64 pins. Scored identities in the slice rose from
25,658 to 25,667. All nine additions were target matches in two pins,
with no losses. Tests and vet passed. Working gap **13,817 to 13,808**
(0.07%). Gains SHA-256
`0ad2f410fc66e3be40f6c6c2821915a6d1f23c0efc800f2f20409fcd2cd5e52b`.

## 14:02 UTC · Meteor nested shrinkwraps accepted

Limit format versions 4 and 5 to npm-shrinkwrap.json inside .npm with
a nested dependency tree and no packages map. Reused the v1 reader.
The isolated `deplens --json` replay at `6b2e7039` covered 64 pins.
All six target files were available. Thirteen other paths were missing.
Of 61 slice additions, 42 were already present elsewhere on their pin.
The 19 remaining identities matched the target, with no losses. Tests
and vet passed. Working gap **13,808 to 13,789** (0.14%).
Gains SHA-256 `0a23086715d1c805a2f050b4a3841325aea47b281b8cd612f5010a8768bbc206`.

## 14:03 UTC · npm v1 aliases accepted

Only exact registry aliases yield a target name and selected version.
The raw alias and install name stay available. Range and tag locators keep
their existing representation. Replaying `deplens --json` on 176 cached
files at 64 pins changed ten references. Each change matched its source.
There were seven additional coordinates and no losses. One addition,
wp-prettier 2.0.5, was outside the target. Six matched across five pins.
The isolated Go tests passed. Two GitLab files and eleven context paths
were unavailable in that replay. Working gap **13,789 to 13,783**
(0.04%). Gains SHA-256
`e0878df8e705153f5c318b7f4c888706ce1c5baa3bdb8e0e82211619cc812422`.

## 14:05 UTC · Python filename fallback accepted

The new fallback follows the existing requirements rules. It requires a
named registry constraint in the file or an include. This preserved both
existing detector IDs in the overlap fixture and skipped the prose control.
It intentionally skips CamelCase files containing only unversioned names
or direct URLs. A document with a valid standalone requirement can still
qualify.

Used the requirements cache and `replay.py compare` with
`--path '(^|/)requirements[A-Z][^/]*\.(txt|in)$'`. The five files
yielded six matches from Python Mini Projects and eight from Renovate
fixtures, with no losses or unresolved inputs. Isolated tests and vet
passed, then passed again on the staged checkout. The detector count
now reflects the actual default rules. Working gap **13,783 to 13,769**
(0.10%). Gains SHA-256
`aee4cddfb725218fff9435e39fe756548af5ce56d5a1f706a5c0bfae72c761b3`.

## 14:05 UTC · Explicitly empty Maven property accepted

An explicit empty property contributes an empty string. Missing model
fields and undeclared variables remain unresolved. The isolated suite
passed. Network-isolated CLI replay of 56 files across 18 pins resolved
the same Hudi artifact in the declaring Docker POM and 12 child paths.
An unavailable external parent still produces its diagnostic.

The slice stayed at 454 coordinates. One unresolved name was replaced
by the correct name at the same version. The other 31 Maven misses
remained unchanged. No OSV matches were lost. Working gap **13,769
to 13,768** (0.01%). Gains SHA-256
`bd725bdd5b8186f7dcc17527a164a86cf013f8b0c80765b455bbbe1652ac75c6`.

## 14:06 UTC · GitLab evidence recovered

Recovered all 18 previously unavailable requirements and npm paths
from the ten exact commit trees. Verified Git blob IDs and SHA-256.
Of 65 distinct Python identities, 63 were comparison operands and two
were spaced pins already extracted. An unlinked extraneous local npm
record remains unresolved. The npm v1 alias fix also recovered
`@gitterhq/mongoose@4.6.8-updated-mongodb.2` in Gitter. This raises
the verified total for that fix from six to seven. The original commit
records the six known at the time. This evidence-only update changes
the working estimate from **13,768 to 13,767** without a code change.
Gains SHA-256 `18044eac6476b3af505deccf7883534ccee1aabca1225310b4e88715249a0df6`.

## 14:06 UTC · Runtime manifests accepted

Replayed `--path '\.deps\.json$'` on 19 pinned manifests from seven
repositories. All 360 new references matched typed package records
with exact versions in runtime targets. The 330 matching identity/path
pairs represent 98 distinct new target identities. No project or assembly
references were added and no versions were lost. The parser inventories
the typed libraries table, including packages from other targets when
present. Both isolated builds and the staged tree passed tests and vet.
Working gap **13,767 to 13,669** (0.71%). Gains SHA-256
`8da3dc1ca8fd15034cbf458d7af50ae4a752f8f892b3cad6893dc5b90ee76816`.

## 14:06 UTC · pnpm non-registry trial rejected

The candidate recovered 150 matches across 99 locks and preserved prior
OSV coverage. It also collapsed six references from distinct origins,
accepted conflicting locations in synthetic fixtures, and inferred a
different name from one tarball URL. Require source agreement and
preserve distinct origins. No credit for the trial.

## 14:07 UTC · Narrowed Yarn alias pilot

In yarn-final, `./reproduce.sh` found 186 candidate matches on 1,851
of 1,893 paths using selectors with explicit constraints. Check the
42 unavailable paths and remove overlaps before counting gains.
Gap unchanged at **13,669**.

## 14:09 UTC · Poetry Git versions

A Git package with a resolved revision can also have an explicit package
version. Retain both, including the requested ref. Leave the version unset
for unresolved Git entries. Ran `unshare -Urn python3 audit.py` in the
local poetry-bench archive with both CLIs built from `57a044fa` before
and after the patch. Ten exact revisions yielded 11 new target identities
and no lost source, Git origin, name or version paths. Another coordinate
already appeared in uv.lock on the same pin. Staged tests and vet passed.
Working gap **13,669 to 13,658** (0.08%). Gains SHA-256
`3cfcb4dedc0aeebdadda10e1903b10814057a300d7f9945433e3bb281d8b7e99`.

## 14:10 UTC · Integrated replay through `70c8b75d`

Tested whether the first ten fixes retain their gains together. Build
the archived revision with `GOPROXY=off go build -o deplens ./cmd/deplens`.
Run the local ledger-check replay with `unshare -Urn python3 replay-check.py`.
The CLI reproduced 4,618 distinct credits across 112 pins from 384 verified
files with cached context. All 4,613 post-baseline credits appeared on
frozen evidence paths. Five baseline credits came from setup.py files on
the same pins. Two extra root probes returned 404. This checks credited
inputs only. Tests and vet passed. No change to the current 13,658 estimate.

Reproduce the accounting from the cache root with the research directory
in `$scripts`. The ledger rejects duplicate or out-of-target credits and
verifies the frozen gap hash. Repeated outputs matched byte for byte.

```sh
python3 -B "$scripts/ledger.py" --gap freeze/historical-gap.jsonl.gz --output check \
  baseline=base-expanded/gained.jsonl gradle=gradle-bench/gained-osv.jsonl \
  bun=bun-bench/gained.jsonl yarn=yarn-bench/gained.jsonl pnpm=pnpm-bench/gained.jsonl \
  nuget=nuget-final/gained.jsonl marker=marker-bench/gained.jsonl ruby=ruby-bench/gained.jsonl \
  stack=stack-bench/gained.jsonl meteor=meteor-bench/gained.jsonl npm-alias=npm-alias-bench/gained.jsonl
```

At that revision the historical gap fell from 18,401 to 13,783.
Credited identity SHA-256 `5d35a990ef4fce213bf65c1d9e8c85465efed2a755f640cbb8b9b830557d7ef4`.
Remaining identity SHA-256 `e761499751a9661f4200f80060a83564774764c7fdbdb32b0bf4fc34ce97d9c9`.

## 14:12 UTC · Referenced uv editable roots

Tested whether another locked package explicitly depends on the editable
project at the root. Replaced the first trial with typed source parsing
and a conservative rule requiring a unique normalized name, an explicit
locked version and agreement with every supplied source and version
selector. Self-edges and declaration metadata do not qualify.

Ran `unshare -Urn python3 audit.py` in uv-final against two builds from
`0aa54952` before and after the patch. Across all 1,311 cited lockfiles
at 322 commits, 282 incoming edges supported 17 new identities. Zero
references or coordinates were lost. No further root matched. The other
1,282 identities represent virtual projects or unreferenced roots.
Rebuilt binaries matched byte for byte. Staged tests and vet passed.
Working gap **13,658 to 13,641** (0.12%). Gains SHA-256
`58b55d913865ba5a2e45908704b7023c4a0162b0b283849194171441a5559e8d`.

## 14:14 UTC · pnpm Git, tarball and file versions

Require the package-store locator to agree with its resolution metadata.
Keep the recorded package name, including `zod443`, and deduplicate only
by exact store key for these sources. The revised parser restored the six
references collapsed by the first trial and passed all four conflict probes.

Ran `bash commands.sh "$repo" audit` in pnpm-revised with offline binaries
built from `f094fcfd` before and after the patch. Across 99 lockfiles at
81 pins, all 167 added references had independent YAML evidence. Three old
Rivet coordinates used a URL as part of the name and a short commit as the
version. Their replacements keep the URL and the recorded package version.
All 119,777 prior OSV matches survived, including 2,052 earlier gains.
The 159 matching paths yielded 151 distinct gains. Five Node runtimes
and a name containing a commit fragment remain unresolved. Both isolated
builds and the staged tree passed tests and vet.
Working gap **13,641 to 13,490** (1.11%). Gains SHA-256
`c065c27dbfeab430992dae5b11201522f2e2a465546339a3c9621e8fc08a21fd`.

## 14:15 UTC · Yarn Classic aliases with explicit constraints

Kept shorthand selectors unchanged. Only a complete registry alias supplies
a target name. Keep the declared alias in raw and attributes, and take the
selected version from the lock entry. Ran `bash yarn-recovery/reproduce.sh`
with the isolated candidate from `57a044fa`. Recovered the 42 outstanding
files using 41 GitLab objects and one Software Heritage blob. The offline
replay covered all 1,893 cited locks across 747 pins. All 806 renamed rows
matched original selectors and versions. HHVM and Turborepo retained matches
at their alternate frozen evidence paths. No prior OSV identity was lost.

Two of 186 gains already appeared through npm v1 aliases in Rubick, leaving
184 new credits. Nine Yarn identities remain unresolved. The staged patch
matched the isolated candidate. Offline `go test -count=1 ./...` and
`go vet ./...` passed. Working gap **13,490 to 13,306** (1.36%).
Gains SHA-256 `ce978f88e3e7a19e4c9cf4814b06438e301fd14707e362586471c82e7c7fc498`.

## 14:16 UTC · Independent Python declarations

Could another manifest provide an exact dependency where OSV reported
a comparison operand? The pypi-independent audit used `sh commands.sh`
to mine four archived inventories at 1,244 pins and inspect 5,530 paths.
Its checkpoint covered 11,251 PyPI identities after the baseline and
requirements fixes, before the Poetry and uv credits. All archived totals
matched. Nine of 342 supplemental probes remained unavailable.

Two alternate exact declarations survived review. Grex already reports
pytest through a spaced equality constraint and normalized VERS value.
Retain the native constraint and original scoring. MetaGPT has an explicit
`pylint==3.0.3` test extra alongside computed expressions in setup.py.
Investigate that static entry separately. The requirements declaration
`pylint~=3.0.3` supplies no exact version. Rejected Conda coincidences,
truncated CUDA suffixes, and unrelated project metadata. No credit here.
Working gap stays **13,306**. Verified evidence SHA-256
`586e75642bd096a675b753f24c70c1d776530ce5010c6756fcd8c3ae89a913e9`.

## 14:18 UTC · Headerless Yarn pilot

In yarn-header, `./reproduce.sh` recovered two mime-db versions in
fixtures on the same 1,851-path cache. Hold credit until the full
replay and negative controls are complete.
Gap unchanged at **13,306**.

## 14:19 UTC · Maven named entities

Revisited the earlier classification of the ng-file-upload POM as malformed.
Maven 3.9.9's native model reader accepts both `&ndash;` references in its
plugin configuration. The [Maven reader](https://maven.apache.org/ref/3.9.9/maven-model/xref/org/apache/maven/model/io/xpp3/MavenXpp3Reader.html#88)
enables named entities by default. All 248 entries matched Go's table.
Use that table only for POMs and local parents. The strict decoder still
rejects unknown entities, missing semicolons and mismatched tags.

Ran `unshare -Urn python3 audit.py "$run/before"` in maven-entities,
comparing builds from `7399f5c7` with and without the patch. Across 56
exact POMs at 18 pins, the replay went from 454 to 462 coordinates with
zero losses. Maven confirmed all eight additions. Five match frozen OSV
identities and three are build plugins. Offline tests and vet passed.
Working gap **13,306 to 13,301** (0.04%). Gains SHA-256
`3daa5abdcd9c146884dd095dca66aecf23c918373a56791c19377e05db22c7b1`.

## 14:21 UTC · Integrated replay through Poetry and uv cost check

Ran `./commands.sh "$repo"` in ledger-poetry. At `7399f5c7` all 4,743
credits reproduced across 493 verified files at 156 pins. The remaining
count at that checkpoint was 13,658. No credited or previously matched
OSV identity was lost relative to `70c8b75d`. Of 9,368 frozen evidence
occurrences, 13 fell outside the staged paths. Seven were alternatives
for setup.py credits and six were Yarn alternatives for Rubick. Two extra
setup.py probes returned 404. The ledger rejected duplicate credits.
Credited identity SHA-256 `9161a4028203f752f7e9f59682b4a409f88d301ef54d790ae26381f46e7b2c7a`.

Measured uv parser overhead across six exact lockfiles with
`GOMAXPROCS=2` and six runs of `-test.bench=^BenchmarkUVLockCost$ -test.benchmem -test.benchtime=500ms`.
The root check in `361daba0` increased cumulative allocated bytes by
1.0–4.5% over `383ca006`. A trial using dynamic maps for dependency edges
saved 1.29 MB per WhisperLiveKit parse and preserved all 1,311 lockfile
outputs. Timing ranges overlapped. Kept typed decoding because the trial
required manual type checks and showed no clear runtime benefit. These
checks add no credits. Current working gap **13,301**.

## 14:22 UTC · Nested setup.py pilot

Checked for previously unseen parenthesized setuptools imports that could
change the branch baseline. The pilot ranked 10,718 paths from archived
manifests and tree evidence after excluding the 2,218 prior attempts.
Of 200 selected paths, 41 files were recovered at 24 exact pins. Another
156 requests returned 404 and three tree-confirmed inputs returned 429.
The other 10,518 candidates were outside this pilot.

Ran `./commands.sh "$repo" offline` in nested-baseline. The historical,
base and `7399f5c7` binaries emitted no dependencies for these 41 files.
The synthetic positive control reproduced the expected baseline change.
All 36,969 historical identities at these pins reconciled. Zero new
matches or losses. The working gap stays **13,301**. Follow-up checks
target exact Git objects and confirmed paths in pinned tree listings.

## 14:25 UTC · Disjoint classification of every remaining identity

The [checkpoint summary](osv/residual-4803.json) assigns one cause to
each of 13,306 identities across 1,433 pins at `4803b59b`. Ran
`bash reproduce.sh` in residual-4803 with networking disabled. Both the
ledger and the evidence partition reproduced byte for byte. The checkpoint
used an earlier XML diagnosis. Maven's own parser subsequently confirmed
the five POM declarations and `b542fb7a` recovered them. Removing those
five already credited entries gives the following current breakdown.

| Primary explanation | Remaining identities |
| --- | ---: |
| Comparison operands or range endpoints, including 26 Maven bounds | 9,746 |
| Equivalent metadata stored with a different name, format or field | 2,171 |
| Own projects, workspace members or project references | 1,298 |
| Malformed declarations or scanner tokens | 43 |
| Path-derived names, extraneous local entries or assembly references | 38 |
| Verified misses in headerless Yarn fixtures and a setuptools extra | 3 |
| Ambiguous Karma and Catppuccin lock entries | 2 |
| **Total** | **13,301** |

All identities have evidence in the assembled audits. That does not
establish complete repository coverage. Alternate exact sources can change
a classification. For example, the MetaGPT test extra takes precedence over
its requirements bound. Equivalent metadata includes 1,964 Swift URLs and
183 spaced Python constraints. These remain strict misses. No score change.

## 14:26 UTC · Complete Swift evidence replay

Expanded the 13-file sample to all 346 cited lockfiles at 157 pins.
Verified the 92 schema 2 and 254 schema 3 files using the archived
`b542fb7a` CLI and an independent JSON reader. All 3,164 versioned
occurrences agreed on SwiftPM identity, repository location and version,
including 19 prerelease or vendor suffixes. The other 204 native entries
supplied revisions without versions. No file was missing.

For example, the lock records `dockprogress` at `4.3.1` with location
`https://github.com/sindresorhus/DockProgress`. DepLens preserves those
fields. OSV uses the location as the package name. The diagnostic URL join
explains all 1,964 identities without changing the frozen scoring rule.

Ran `python3 -B "$swift/audit.py" --replay "$scripts/replay.py" verify`
and an offline `replay.py compare --cache "$swift/cache" --path '(^|/)Package\.resolved$'`
control with the same binary on both sides. All 157 historical inventories
matched. Zero gains or regressions. Working gap **13,301**.
Occurrence SHA-256 `7f79744f874d62d4b02de9d7a1ca4994202144ac87c7ae2292fc34e30822e9a4`.

## 14:27 UTC · Headerless Yarn Classic fixtures

Recognize headerless locks only with complete Classic stanzas, quoted
exact versions and nonempty resolutions. The first trial accepted
conflicting repeated selectors and bare boolean resolutions. Reject both.
A whole-line v1 check also prevents v10 from matching the version prefix.

Ran `bash yarn-header-full/reproduce.sh "$repo"` against `b542fb7a`,
the candidate and the corrected guard. All 1,885 existing source records
matched exactly across 1,893 files at 747 pins. Eight newly detected
fixtures contributed 16 verified rows. The only new frozen identities
were mime-db 1.0.1 and 1.0.3. All 52 CLI probes, tests and vet passed.
Working gap **13,301 to 13,299** (0.02%). Gains SHA-256
`f2e70dc47c9995f236b35326056456875f8a303c13a6a511f546fd6d3a22b4e4`.

## 14:29 UTC · GitLab Python source recovery

Retrieved all 12 rate-limited files from exact Git trees. Verified each
Git blob ID and SHA-256. The nested pilot now covers 44 recovered files
and the independent Python sample has all 342 requested files. The 156
nested pilot requests that returned 404 remain outside verified coverage.

Ran `bash python-recovery/reproduce.sh "$repo"` with `dcde92a6`,
`eaacb696` and `b542fb7a`. All 4,954 archived identities at these 12
pins reconciled. The three setup files, seven CI files, Dockerfile and
Pipfile yielded no independent exact matches or baseline changes. The
working gap stays **13,299**. Provenance manifest SHA-256
`780219746379571572b3b87e11d08e61d66bc1ed4c03060012fccc767e2136cb`.

## 14:30 UTC · Ambiguous npm records

Ran the archived `b542fb7a --json` CLI and `node arborist.cjs` and
`node pnpm-fallback.cjs` probes under `unshare -Urn` in npm-ambiguous.
No installation or repository code ran. Arborist 10.0.3 reached 1,299
of 1,300 nodes in Karma's virtual graph. Only the bare extraneous
follow-redirects 1.15.4 was unreachable. The http-proxy edge selects
1.15.5, which DepLens reports. Three synthetic controls confirmed how
an explicit link changes reachability.

Catppuccin's importer and snapshot point to the same Git locator. With
no manifest response, pnpm 10.10.0 reproduced the commit-bearing token
and 0.0.0. The consumer declares 10.9.0. Three target manifest probes
returned 404, leaving the canonical name and version unverified. Keep
both strict misses. No score change, **13,299** remaining.

## 14:31 UTC · Wider Maven regression check

Checked all 11,000 historical archives for invalid entities and parent
warnings. Ran `bash commands.sh` in maven-wide to compare `3dffe378`
and `b542fb7a` offline across 1,486 files from 55 pins. The 1,435
replayed parent warnings included all 16 at Maven gap paths. No child
gained a dependency from parent resolution. Another 5,625 warnings
were outside this replay.

The only additional entity failure was an IntelliJ Plexus fixture with
`&oslash;`. It recovered a release plugin without a version and JUnit
3.8.1, already present on 39 other paths in the pin. The staged OSV
intersection grew from 1,532 to 1,537, exactly reproducing the five
earlier Maven gains. Zero losses and zero additional credits. Working
gap **13,299**.

## 14:34 UTC · Syft file-list roots and durable checkpoint

Ran `bash syft-paths/commands.sh` against the archived Syft metadata.
Its 24 setup.py hints were relative to installed package roots. One
Twisted entry occurred in two fixtures. Of the 25 mapped paths, 23
fell under the original venv exclusion. Both others were absent from
the complete pinned Conda tree, whose 644 subtree IDs verified. No
eligible file remained to replay. All three archived DepLens inventories
reconciled. Mapping SHA-256 `123b7a74d46b50fcadf2eeeb4e47c3cf2652b2f476f8905079d8999c0e9937fe`.
The working gap stays **13,299**.

Saved the freeze and 21 ordered gain inputs through `f30156da` locally
under `~/.local/share/deplens/osv-5ce84b9f`, preserving cache-relative
paths. The frozen manifest matches the tracked one. Verified all nine
frozen files with `sha256sum -c SHA256SUMS` and all gain files with
`sha256sum -c gains-f30156da.sha256`. The latter manifest is sorted by
path for integrity checks. Apply gains in experiment order for scoring.

## 14:35 UTC · Pinned pnpm fallback

Reconstructed all 19 entries of the [target Git tree](https://api.github.com/repos/catppuccin/userstyles/git/trees/e5c4e78aebca71b4be1a04b888218418a1c530d2)
with `git mktree --missing` and verified the commit and Deno blob. The
root lacks a package manifest and its Deno config declares neither name
nor version. Inspected the [published pnpm 10.9.0 archive](https://registry.npmjs.org/pnpm/-/pnpm-10.9.0.tgz)
as text and ran `python3 verify.py` in catppuccin-tree. Bundle lines
148958–148965 derive the commit-bearing name and 0.0.0 when the manifest
is missing. Both match the recorded locator. The archive SHA-256 is
`ea53ab747ac8b7921de63b42eab1adf021e1fe6ded05f62f00885cc33a46118d`.
Historical lock generation was not executed. This explains the second
ambiguous npm record without establishing a declared package version.
Working gap stays **13,299**.

## 14:36 UTC · Range and independent source checks

Ran `sh reproduce.sh` in range-review. Across 13,803 sites for 9,746
identities the readable requirements trees and Maven parents supplied
no additional exact pins for the literal target versions. Open lower
bounds exclude two Maven endpoints. Eight Python endpoints were excluded
on one branch and admitted on another. Historical DepLens preserved full
ranges for 9,744 identities. The earlier marker fix also structured the
jsonnet and winkerberos declarations without dropping the operators.
Another 29 PEP 440 equivalent pins in separate files already appear in
DepLens. Kept original version spellings. Follow up on 32 missing linked
paths affecting 169 identities. Findings SHA-256
`d8a3422cec44b1f04716e01847a5b05ca2d5374b9f520959cde1bd179e77c2ee`.

## 14:37 UTC · Generated locks and partial extras trials

The python-trees experiment verified 20 complete GitHub trees and 146
new files. Three CLI builds missed five exact versions on their original
paths. All three extracted them when replayed as requirements.txt. Two
pins come from a FitHealthAgent compiled lock and three from Ray locks,
including a CI variant. Test content-based recognition on original paths.
Excluded an equivalent mlflow version with different spelling. No credit
for controls or unrelated subproject coincidences.

The first setup-mixed patch recovered one target and 58 literal references
in 1,244 files. Rejected it after mutation and rebinding probes showed
false positives and an unrelated eval caused two lost references. The
setup-review replacement passed 24 probes and the same replay. Its 269
new production lines prompted a smaller implementation trial before
acceptance. Working gap remains **13,299**.

## 14:39 UTC · Portable ledger checkpoint

Replayed the [ordered manifest](osv/gains-f30156da.tsv) from the durable
copy with networking disabled. The [command and per-step results](osv/ledger-f30156da.md)
require the frozen gap and gain files, with no dependency on the original
benchmark directory. All step commits are ancestors of this revision.
The original positional invocation reproduced its previous output byte
for byte. Duplicate identities, missing or corrupt gains and incorrect
counts failed verification.

The 5,102 historical credits include five at branch base and 5,097
subsequent matches. **13,299** strict identities remain at 1,431 pins.
This verifies accounting. The combined CLI replay is a separate check.

## 14:43 UTC · NuGet coverage outside positive cases

Ran `bash commands.sh` in nuget-wide to compare `eaacb696` and
`f30156da`. Indexed all 11,000 scored pins and replayed 344 exact
files across 152 pins. Seven requests returned 429. Reproduced all 178
credits with no losses. Another 23 previously covered identities gained
45 evidence paths. No additional exact package source was found for the
22 remaining identities in the reviewed files.

All 360 runtime references had typed package records and incoming edges
in the selected target. A synthetic control confirmed that the parser
also inventories typed libraries outside that target. The output alone
cannot establish runtime reachability. ABP's build props also exposed
a missing condition on a child Version element. The catalog independently
covers that version. Investigate condition preservation with no new credit.
Working gap stays **13,299**.

## 14:46 UTC · Integrated replay and pnpm provenance correction

Ran `./run.sh --out rerun` and `python3 -B audit_output.py --out rerun --verify-bytes`
in integrated-gap. The offline comparison of `eaacb696` and `b542fb7a`
covered all 29,318 frozen gap occurrences across 1,665 pins on 9,439
staged paths. Five baseline credits and 5,095 subsequent credits reproduced
at that checkpoint, leaving 13,301 before the two headerless Yarn gains.
All 699,182 native OSV identities emitted by the base survived. Two changed
Yarn paths retained alternate evidence. The 23,468 unavailable auxiliary
paths limit regression coverage. Both builds missed 597,472 historical
overlaps on these staged trees. The reports reproduced byte for byte
after sorting diagnostic order. Summary SHA-256
`dc6af24dc03ffe97149969078f7a33e45db290e82b1179e464b152b9b3457c72`.

The earlier pnpm credit count measured explicit lock fields. It overstated
how many versions had independent support. Ran `bash commands.sh` in
pnpm-zero for all 29 non-registry gains with version 0.0.0. Nine source
manifests explicitly declared the version. Eight omitted it and one
lacked an npm manifest. Ten were generated Rush install stubs. The
remaining preview package had a matching source manifest but unverified
archive contents. No scanner output or frozen rule changed.

The strict gap through `f30156da` remains **13,299**. Withhold the
nine defaults, ten stubs and one preview from the conservative count,
leaving **13,319** unresolved pending independent evidence. That gives
131 conservative gains from the 151 non-registry lock matches. Keep
the original ledger for reproducible strict comparisons. The durable
pnpm-zero classifications SHA-256 is
`ff6c63f7817e0574f7d92a81ebd429e4adcc4aceefd4cd88660d54a17cab4100`.

## 14:48 UTC · Python requirement and constraint include trees

Ran `sh reproduce.sh` in include-recovery. Recovered 30 of 32 previously
unavailable paths and two additional nested includes. Static inspection
and 90 offline CLI scans covered 21 affected pins and marker controls.
Of 169 target identities, 164 now have complete audited include trees.
Five depend on context under the Mbed TLS framework submodule. Two paths
returned 404 at the parent pin. No new exact target matches were observed.

Both the historical CLI and `f30156da` report TensorRT-LLM 1.4.0rc6
in its standalone constraints file. Neither carries its constraint link
through the three requirements roots. The constraint excludes OSV's
0.0.0.dev0 operand. Treating the constraint as an additional installation
would misrepresent the source. Kept the original scoring. All three
legacy marker controls preserved comparison operators after the marker
fix. Strict gap **13,299**, conservative count **13,319**.

## 14:49 UTC · Second Python tree batch

Ran `./commands.sh` in python-trees-2. Verified 50 complete trees
from ranks 21–73, skipping three previously acquired archives.
Of 104 original paths inspected at 27 pins, RocketRide's constraints.lock
has five equality pins attributed to the same files as the frozen ranges.
A sixth cites another node in that workspace. The file begins with an
index directive and lacks a compiler header. Verify generation and scope
before treating its contents as dependency evidence.

The archived `f30156da` CLI found none of the six at the original path.
All six appeared in a renamed requirements.txt control. No filename
control earns credit. Lock SHA-256
`846324b39e951a7abfd34c011b54f0df2e36e6c59b9d46fd6da24f4ab9cbe691`.
Strict gap **13,299**, conservative count **13,319**.

## 14:50 UTC · Preserve NuGet version conditions

A condition on a child Version or VersionOverride applies to the version
metadata. Preserve it separately from the package item's own condition.
For multiple conditional declarations, retain distinct values and
predicates without choosing an effective version.

Ran `bash nuget-condition/commands.sh "$repo"` against `0c21b294`
before and after the patch on 344 cached files at 152 pins. Only ABP's
coverlet.collector 6.0.4 gained a version predicate. The 457 matching
identities and 524 matching evidence paths were unchanged. XML tests
cover multiple declarations. Tests and vet passed on the staged tree.
Strict gap **13,299**, conservative count **13,319**.

## 14:51 UTC · Compiled Python requirements locks

Tested whether .lock files with a compiler banner or a pip SHA-256 hash
on a parsed registry pin can safely use the requirements parser. The
fallback runs after existing detectors. Ran `./commands.sh` in
compiled-lock with both builds from `274c3071`. Replayed 146 paths at
14 pins. All 101 new locks matched the parser control, including 23,690
registry and 22 Git references. All 691 previously recognized fixture
sources survived. Staged tests and vet passed.

The original six-field comparison found eight matches. FitHealthAgent's
lock pins fitfile and fitparse. Four Ray LLM locks pin jsonref and
prometheus-fastapi-instrumentator. A Ray Data CI variant pins pyarrow.
These five reduce the conservative count **13,319 to 13,314** (0.04%).
The commit reports this corroborated reduction. Three other exact pins
in FitHealthAgent match FastAPI, Pydantic and Sniffio versions attributed
to different Hello Agents subprojects. Keep them out of the corroborated
count. The literal repository-level gap moves **13,299 to 13,291**
(0.06%). Neither count credits mlflow 3.18.0 for the frozen 3.18 spelling.

The local compiled-lock directory preserves both inputs. SHA-256 values
for gained.jsonl and strict-intersection.jsonl respectively are
`ec3a6ffdec95ec847f89d5c2a81f04bea189985a5d0bf77516c9c819e462f7fe`
and `b54500857aee3932182124e4692462250dc84ad8fd7b5e1ef6f6c31a36f061d1`.

## 14:51 UTC · Mbed TLS gitlink controls

The frozen parent at `ae4c2b25` pins framework commit
`ced31491c5ec907a6be533512f19dc1779230ac1`. Both previously unavailable
includes matched their Git blob IDs. Neither contained a target name or
further include. The historical scan lacked those submodule files.

Ran `sh acquire.sh` and `python -B controls.py` in mbed-includes.
Adding the files as auxiliary context cleared two warnings and added eight
references. Both `dcde92a6` and `f30156da` matched zero of the five
target identities in either configuration. The scored scope stays
unchanged. Strict gap **13,291**, conservative count **13,314**.

## 14:52 UTC · Narrow setuptools trial rejected

Ran `./commands.sh` in setup-small against `f30156da`. Across 1,244
files the only changed source was MetaGPT. Its test extra supplied one
new exact pin, pylint 3.0.3. All 21 additional mutation controls yielded
zero references. The earlier setup-review candidate had accepted three
indirect rebinding cases.

The smaller trial required an unrelated plain import to be subprocess,
with further restrictions on path reads and command classes. Those tests
tie recognition to incidental features of a single input. Rejected both
candidates. Test a rule based on the bindings that actually influence the
setup call. No credit. Strict gap **13,291**, conservative count **13,314**.

## 14:56 UTC · Check whether the RocketRide lock represents dependencies

The second tree audit verified 50 exact commits across ranks 21–73,
excluding three earlier archive acquisitions. Of 104 verified inputs,
RocketRide's `nodes/src/nodes/constraints.lock` supplied six matching
pins. Its SHA-256 is
`846324b39e951a7abfd34c011b54f0df2e36e6c59b9d46fd6da24f4ab9cbe691`.
At `69abf1c763072b85c147f6420224f5eaf9bc20ba`, lines 97–123 of
`.github/workflows/lock-node-deps.yml` compile this file with
`uv pip compile --no-header`. Runtime uses a separate constraints file.

In rocketride, inspect `jq '.witnesses[]' evidence.json` and run
`unshare -Urn ../python-trees-2/deplens-f30156da --json --show-without-dependencies control/original`
and repeat against `control/renamed`. The original path yielded zero
matches, the requirements filename control six. Five annotations cite
the frozen inputs. The sixth names the preprocessor, which also requires
langchain-text-splitters in the same CI job. Attribution to Summarization
remains unverified. Test pip annotations as format evidence. No score
change yet. Strict **13,291**, conservative **13,314**.

## 15:00 UTC · Verify the portable replay through 54df0c34

Compared `eaacb696` with `54df0c34` on identical read-only inputs from
1,665 pins. Both saw all 29,318 frozen gap evidence pairs. The candidate
retained all 699,346 baseline OSV matches in this replay. Two changed
Yarn paths retained their matches elsewhere at the same pin. Of 5,102
credits, 5,097 reproduced directly on frozen evidence paths and the
five baseline gains on other setup.py paths. No independent staged
source substantiated the 20 withheld pnpm versions. Unavailable auxiliary
paths total 23,435, so this check cannot establish full-tree parity.

The checkpoint predates compiled lock detection. Its strict remainder
is 13,299 and conservative remainder 13,319. Current counts remain
**13,291** and **13,314** respectively. A fresh extraction reproduced
all reports and the remaining set byte for byte. Verified the durable
copy with SHA-256
`066dfe16db4afc978e131ffc4f5e7870a1365f645247902ab4a52aabbb9b4ba7`.

On x86-64 Linux with Bubblewrap and Python 3.11 or newer, run

```sh
cd "$HOME/.local/share/deplens/osv-5ce84b9f/integrated-current"
sha256sum -c deplens-osv-54df0c34-evidence.tar.zst.sha256
out=$(mktemp -d)
tar --zstd -xf deplens-osv-54df0c34-evidence.tar.zst -C "$out"
cd "$(dirname "$(find "$out" -name reproduce.sh -print -quit)")"
./reproduce.sh
```

## 15:01 UTC · Reject the generalized setup preamble analysis

Ran `./commands.sh` in setup-general from `60557dfd`. The prototype
treated package discovery and earlier metadata calls as possible
mutations of global state. It passed 21 mutation and 12 new variation
probes but left MetaGPT and the standalone find_packages case unresolved.
The scorer failed its expected-gain assertion. A separate byte comparison
confirmed identical CLI outputs for all 688 revisions and 1,244 files.
Tests and vet passed on both builds. Zero gains or losses.

The existing parser already recognizes copies of extras groups as a
static declaration. Test whether that rule can cover a flattened copy
without interpreting unrelated code. Keep the MetaGPT pin unresolved.
Strict **13,291**, conservative **13,314**.

## 15:02 UTC · Compiled lock negative controls

In compiled-wide, compared `98d04a90` with `60557dfd` using
`unshare -Urn python3 -B wide.py --inventory wide-inputs.jsonl`,
`unshare -Urn python3 -B wide-score.py`, and
`unshare -nUr --map-current-user python3 -B edge.py`. All 4,071
existing sources retained their detectors and dependency data across
4,213 lock paths. The 105 additions included the 101 previously tested
locks, three positive fixtures and one ColossalAI lock with no new
matches. The eight strict and five corroborated gains reproduced.

Synthetic controls exposed two regressions. A custom enterprise.lock
selector lost priority under --extend-rules. Embedded hashed examples
in Markdown and YAML triggered the fallback. The guard stops at the
first hashed pin and skips unrelated leading dash lines. The bench.py
stress test with 128 unmatched 1 MiB inputs raised median time from
23 to 159 ms. Ordinary scan times overlapped. Fix priority and whole-file
validation before expanding detection. No new credit. Strict **13,291**,
conservative **13,314**.

## 15:03 UTC · Complete the first 73 ranked GitHub trees

Earlier archive records for ranks 34, 63 and 65 covered individual
uv.lock files. Checked their full trees for other dependency sources
near the 99 reviewed Python range identities. Recovered six eligible
files, eight unresolved first-batch files and the Wechaty Makefile.
All 15 matched their Git blob IDs.

Ran `./build-cli.sh` and `./commands.sh` in python-skipped. Nine
candidate-only scans at `60557dfd` returned zero sources. Three paired
runs with 37 original requirements files produced identical source
records and scores. No new explicit pins in these install scopes.
Strict **13,291**, conservative **13,314**.

## 15:06 UTC · Historical pnpm replay and next Python leads

Ran `./reproduce.sh "$repo" all` and `./reproduce.sh "$repo" tests`
in pnpm-wide. Compared `eaacb696` and `cb8d2974` on 1,974 of 1,975
historical locks. Both endpoints returned 404 for OpenFilm at
`3512d4b777c573d98bbcad6ec8acc5f4b05781af`. All 996,355 staged
OSV matches and their paths survived. The 2,215 removed coordinates
comprised 2,212 registry prefix corrections and three Rivet short commit
hashes previously treated as versions. Reproduced 2,052 registry and
151 non-registry gains, with no additional gains. The 20 conservative
withholdings still apply. Go tests and vet passed.

Ran `./commands.sh 74 223` in python-trees-3. All 150 trees and 204
selected paths verified. At `f30156da`, 61 offline scans yielded no
new matches. Four requirements filename controls reproduced 27 literal
pins. Of 28 distinct candidates, 22 come from locks citing the frozen
inputs, five from DeepFace's Docker requirements and one from an Ajenti
development installer. Two other installers repeated that same pin.
Recheck at `60557dfd` before assigning any credit. Strict **13,291**,
conservative **13,314**.

## 15:10 UTC · Bound overlap risk and verify nonzero pnpm evidence

Ran `python3 -B scope.py` and `python3 -B verify_scope.py` in overlap-scope.
At `b542fb7a`, 597,472 historical overlaps were absent from both staged
outputs. The later Yarn fixture replay accounted for one. Missing input
coverage prevents a regression verdict on the others. Prioritize 3,342
POMs, 636 uv locks and 318 Poetry locks where parser changes could
affect 36,135–36,148 of those identities. The prioritized manifest
SHA-256 is `b5b9f74e9a2c18646af9e3cf6c765df343f1c98f4512fbe7cffd542b1d574202`.

Ran `./commands.sh verify` in pnpm-manifest for 122 nonzero pnpm
non-registry gains. Keep 79 exact source matches and one registry
artifact metadata match with matching URL and integrity. Withhold 42
more for the conservative count. These include 28 lock-only records,
ten unverified fixture names, two weaker source links and two conflicts.
An archive with matching SHA-512 identifies zod443 as zod. The Castlabs
source and Cider declaration include +wvcus where the lock omits it.
Preserve the actual offline lock values. The durable classifications.jsonl
SHA-256 is `69dd60a67ce25b5951b17cd65fcb645f05012bd7790e05411d6a7600948c7c80`.

No strict change at **13,291**. The conservative remainder increases
from 13,314 to **13,356** for evidence quality. It withholds 62 pnpm
credits and three Python subproject matches.

## 15:10 UTC · Reject annotation lookup as a detection requirement

Ran `./commands.sh` in compiled-annotations. Offline replay extracted
407 RocketRide pins including six candidate matches. Go tests and vet
passed. The trial reads files named by comments and requires two
corroborating packages, so the same lock can disappear when scanned
alone. Its starting count also omits three strict matches. Reject this
implementation. Test a simpler file-only rule after the format and
selector regressions are fixed. No credit.

## 15:14 UTC · Four additional compiled lock matches

Ran `./commands.sh` in trees3-current on 204 verified paths across
61 pins with `98d04a90` and `60557dfd`. Of 216 added coordinates,
three already matched historically and 209 fell outside the target.
Four new pins directly cite the frozen requirements inputs. Serial
Studio supplies memory-profiler 0.61.0. gRPC supplies
googleapis-common-protos 1.74.0, protobuf 7.35.1 and setuptools 77.0.1.
No losses or duplicate credits. The two gain files are identical,
SHA-256 `879f1c28277d35c42861e1342ad5605bc31592dab45a2d535f630dd261cb8de5`.
The strict gap falls from **13,291 to 13,287**. Apply the four credits
to the updated conservative tally, **13,356 to 13,352** (0.03%).
The scratch conservative baseline predated the latest 42 withholdings.

In python-nongithub, `./commands.sh` verified 32 GitLab and four
Codeberg trees, 336 range files and 22 candidates for 122 uncovered
identities. No additional pins. Leave Ajenti's shell command unresolved.
It uses a variable as the executable. The install argument alone
does not establish which program runs.

## 15:15 UTC · Setuptools spread syntax decision

Replayed `./commands.sh` in setup-syntax on 1,244 files and 57 controls.
The syntax prototype recovered the MetaGPT test dependency, adding
58 literal references with 25 distinct exact identities. One matched
the remaining target. The other 687 pins produced identical JSON.
Tests and vet passed. The candidate adds a separate 227-line module
including a second model of setup imports, argument expressions and
namespace inspection. It rejects ordinary sys imports and trusts some
opaque calls. That tradeoff is too broad for the supported list syntax.
Leave this experimental gain uncredited. Strict **13,287**, conservative
**13,352**.

## 15:17 UTC · Independent check of withheld credits

In ledger-dual, ran `python3 -B verify-checkpoint.py "$checkpoint" results --source docs/research/osv`
against the durable checkpoint. At `e4ec4ecc`, the strict and conservative
remainders of 13,291 and 13,356 differ by 65 distinct six-field keys.
Three are compiled locks from other subprojects, 20 are zero-version
pnpm records and 42 are other pnpm records. This verifies accounting
using saved evidence. The four subsequent credits reduce both counts
equally. Current strict **13,287**, conservative **13,352**.

## 15:18 UTC · Plain pin list trial

Running `./commands.sh` in pin-lists on 4,828 staged paths found 18 exact
matches in QuantDinger and five in DeepFace. All 26 control pairs,
tests and vet passed. The patch changes rule ordering in the same code
as the compiled lock guard. Repeat the CLI replay on both changes
together before crediting these pins. Strict **13,287**, conservative
**13,352**.

## 15:19 UTC · Independent archive evidence restores 17 conservative credits

Ran `./verify.sh` in pnpm-local-proof. Twelve of 17 local archive
candidates matched the pinned lock SHA-512 and the archive manifest's
literal name and version. Six directory controls matched. Five missing
Bun fixture archives remain unverified, including four names sharing
one digest.

Five additional locks bind xlsx 0.20.3 to exactly the SHA-512 of the
verified Formbricks archive. The other two xlsx versions lack integrity
values. Restore the 12 archive matches and five identical-digest matches
to the conservative count, **13,352 to 13,335**. All 17 already count
in the strict gap calculation, which stays at **13,287**. No scanner
change. The durable copy passed SHA-256 verification. Local evidence
files are classifications.jsonl and shared-digest.jsonl in pnpm-local-proof.

## 15:21 UTC · Ledger compatibility and ranks 224–373

In ledger-current, the optional `ledger.py --withhold` replay through
`f744b0e5` reproduced the pre-archive strict and conservative sets of
13,287 and 13,352. The strict-only output was byte-identical and eight
invalid-input checks passed. Refresh the withholding list with the 17
archive restorations before publishing it.

Ran `./commands.sh 224 373` in python-trees-4. Verified 150 Git trees
and 131 new files. Of 1,243 range identities, 348 had new candidate
files in scope and 895 had none. Across 248 offline scans at `60557dfd`,
no independent exact pin matched. Strict **13,287**, conservative
**13,335**.

## 15:22 UTC · Accept compiled lock validation and extension priority

Validate the whole file, require the uv compile command after a uv
banner, and run the built-in fallback after custom extensions. The
4,213-lock replay kept all 105 positives. The synthetic checks now
reject embedded YAML and Markdown examples, trailing prose and unrelated
uv commands. Indented standalone pins can be skipped. The scanner still
reads unmatched files in full.

Ran `bash commands.sh` and `bash test.sh` in guard-regression.
All 2,143 paired CLI runs against `f744b0e5` had byte-identical stdout
and empty stderr. All 12 strict gains retained their 18 witnesses.
On 4,014 cached ordinary requirements paths, all 39,463 references
survived. Sixteen listed paths were unavailable in that cache. The
extension selector control retained priority. Local
`GOPROXY=off go test -count=1 ./...` and `GOPROXY=off go vet ./...`
passed. Strict **13,287**, conservative **13,335**.

## 15:24 UTC · Complete historical pnpm evidence

A public fork of OpenFilm supplied commit `3512d4b777c573d98bbcad6ec8acc5f4b05781af`.
The commit, root tree and pnpm-lock.yaml blob hashes matched. Ran
`unshare -Urn python3 replay_exact.py` in openfilm. Both offline
binaries reproduced all 898 matches with identical output. This
completes 1,975 historical pnpm paths across 1,017 pins. No new credit.

## 15:24 UTC · Accept annotated constraints locks

Ran `./commands.sh` in annotations-simple against the guarded baseline.
The fallback checks the index directive, exact registry pins and compiler
annotations in constraints.lock without opening referenced paths.
It rejected 150 negative controls and retained 12 prior strict matches.
Local tests and vet passed. One real positive limits generalization.
A handwritten file with the same syntax could qualify.

RocketRide supplied 407 exact CI pins. Six match the frozen target.
Withhold langchain-text-splitters 1.1.3 from the conservative count
because its annotation cites another input. Runtime use remains unknown.
Strict **13,287 to 13,281** (0.05%). Conservative **13,335 to 13,330**
(0.04%) after the archive audit. The scratch report used the earlier
conservative baseline. Gain SHA-256
`9471eba724e8f75fa1214d178105d1840b068636f8a9f79a1eaf689ac082ccc0`.

## 15:26 UTC · Publish the two remaining sets

The [ledger replay](osv/ledger.md) verified that the 17 restored archive
identities account for the entire conservative change at `2770eadc`.
Strict output stayed byte-identical. Added the six RocketRide keys to
the manifest and the one unconfirmed attribution to the withholding list.
Running `ledger.py --withhold` with the saved inputs through `dae782b6`
reproduced **13,281 strict** across 1,431 pins and **13,330 conservative**
across 1,441 pins. The 49 withheld identities are 45 npm and four PyPI.

## 15:30 UTC · Plain pins with the guarded lock detector

Ran `./commands.sh` in pin-integrated. The guarded version reproduced
23 incremental PyPI matches across 4,828 staged paths. All 12 earlier
compiled-lock matches survived. All 42 control pairs passed and none of
137 foreign-format fixtures matched. Tests and vet passed. The patch
conflicts with the more recent annotated constraints detector. Test the
four fallbacks together at `3e8bce1b` before credit. Strict **13,281**,
conservative **13,330**.

## 15:33 UTC · Verify 954 additional Python lockfiles

Ran `bash reproduce.sh` in overlap-python on 186 exact revisions.
Compared `eaacb696` with `8b7ae742`. All 67,443 uv and 27,154 Poetry
coordinate-path pairs survived. The 13 new OSV path matches represented
11 versions already found elsewhere on their pins. Adding the missing
files reproduced 29,704 historical overlaps in both builds. The two
remaining cases cite separate requirements files for cua-driver and
bisheng-sdk. Keep them open pending those checks. Input manifest SHA-256
`198ab266e0ab538ece7c6e28293c641d7cbc349c92eebffcbf136fe8ba174e4f`.
No new gap credit. Strict **13,281**, conservative **13,330**.

## 15:35 UTC · Python ranks 374–523

Ran `./commands.sh 374 523` in python-trees-5. All 150 trees verified.
The 100 eligible files covered 191 target identities. Another 476
had no new file under the install-directory filter. The 250 offline
scans at `60557dfd` produced no new exact matches. Test whether compiler
annotations link files across directories in earlier trees. Strict
**13,281**, conservative **13,330**.

## 15:38 UTC · Accept plain Python pin lists

Ran `./commands.sh` in pin-final against `3e8bce1b`. Named requirements
locks and extensionless requirements files qualify only when every
active line contains one plain registry equality pin. Custom extensions
keep priority over all four default fallbacks. Mixed files remain
outside these two new rules.

QuantDinger supplied 18 new exact versions and DeepFace supplied five.
The offline CLI retained all 18 earlier strict compiled and annotated
matches. No matched losses or new false positives in the tested controls.
Local `GOPROXY=off go test -count=1 ./...` and `GOPROXY=off go vet ./...`
passed. Strict **13,281 to 13,258**, conservative **13,330 to 13,307**
(0.17% each). Gain file SHA-256
`68d50ceee95e60acfa0b4daa2f445354a762c2f7924eb2a8c2cb2dfa7ecaa7cd`.

Replayed the updated ledger through `3c4567d8`. Both compressed
remaining sets matched the isolated run byte for byte with `cmp`.

## 15:39 UTC · Resolve the two outstanding Python overlaps

Ran `bash reproduce.sh` in overlap-python-followup. Both `eaacb696`
and `de834b7e` recovered cua-driver 0.20.0 and bisheng-sdk 0.1.2 from
requirements.txt. Neither uv lock emitted its project as a dependency.
The two raw requirements files came from GitHub at the full pinned
commits. SHA-256 verified the replay inputs, though no local Git trees
were available to confirm their blob IDs. Both versions already matched
historically. Strict **13,258**, conservative **13,307**.

## 15:40 UTC · Installer command controls

Ran `bash reproduce.sh` in shell-scope against `3e8bce1b`.
No standalone shell sources appeared across 208 cached paths.
Passing those bytes through the GitLab command parser produced nine
exact pins and zero strict gains. That parser can report commands after
exit, inside a false branch and before a trailing dry-run flag.

Ajenti assigns an absolute python3 path before its gevent 25.5.1
command. The installer clones an unpinned project revision. Test
whether a narrow syntax check can capture explicit installer usage
without making runtime claims. Strict **13,258**, conservative **13,307**.

## 15:45 UTC · Check independent evidence for uv project versions

Ran `bash commands.sh` in uv-independent. The offline CLI at
`3e8bce1b` reproduced all 17 prior uv gains. Across 3,532 cached files
at 312 commits, including 598 additional uv locks, no independent
exact dependency declaration supported any of 1,282 residual project
versions. For 94 identities, references lacked an exact attributable
version. For 83, a different version appeared. These groups can overlap.

Only 62 commits had complete cached tree listings. The 10,146 candidate
paths without cached bytes include 49 uv locks. Investigate those first.
Strict **13,258**, conservative **13,307**.

## 15:47 UTC · Cross-directory compiler inputs

Ran `bash commands.sh` in compiler-citations on 56 new paths from the
first 523 ranked GitHub trees. All 55 distinct blobs matched the saved
Git IDs. Eleven vLLM citations and one DataHub citation crossed directory
boundaries. None linked to the frozen range inputs. The sole matching
literal, setuptools 77.0.1 in a gRPC documentation lock, already earned
credit from the Bazel lock. The 24 offline scans at `3e8bce1b` found
zero new matches. Recheck with the updated pin-list detector. Strict
**13,258**, conservative **13,307**.

## 15:48 UTC · Python ranks 524–673

Ran `./commands.sh 524 673` in python-trees-6. All 150 trees verified.
The 55 eligible blobs covered 95 of 384 identities. The remaining 289
had no new file in scope. Two offline replays at `3e8bce1b` found
no new exact matches. Delta's lock cites dev/requirements.txt and
resolves googleapis-common-protos to 1.73.0 and both grpcio packages
to 1.78.0. The respective OSV range operands were 1.65.0 and 1.67.0.
Keep these distinct. Strict **13,258**, conservative **13,307**.

## 15:49 UTC · Canonical names behind npm links

Ran `./reproduce.sh --build` in npm-local-residual. At `946d9a91`,
35 path-derived target names across 28 pins and 37 lock occurrences
included five installed packages with different canonical names confirmed
by their own manifests. Four are Bifrost compatibility packages. The
GitHub Docs stub lies under an ignored vendor directory. Preserve that
exclusion. Seven other canonical names already appeared, eight versions
differed and 15 records lacked install links. The raw files were pinned
and hashed without independent Git tree verification.

Test only accessible local targets with matching versions and retain
the original alias. Check prior overlap before accepting. No score
change. Strict **13,258**, conservative **13,307**.

## 15:50 UTC · Reject standalone installer detector

Ran `bash reproduce.sh` in shell-trial against `946d9a91`. The prototype
added six usage references from three scripts across 208 cached paths.
Its only exact pin was PyTorch's cmake 3.18.4.post1, outside the frozen
gap. The 80 control paths, Go tests and vet passed. No regressions.
Ajenti's interpreter variable crosses intervening shell code and the
cloned revision is unspecified. Keep gevent<=25.5.1 as an upper bound.
No detector added. Strict **13,258**, conservative **13,307**.

## 15:52 UTC · Additional setup.py baseline coverage

Using the setup-tree-baseline scratch directory as `$out`, ran
`"$out/build.sh" "$PWD"` and `"$out/reproduce.sh" "$PWD"` from the
worktree. Verified 223 additional paths at 88 commits, including 17
outside earlier install-directory checks. All three builds (`dcde92a6`,
`eaacb696`, `946d9a91`) emitted no dependency sources at these paths.
No losses or new matches. The five branch baseline credits stand.
The saved listings cover 569 pins, leaving full-tree coverage incomplete.
Strict **13,258**, conservative **13,307**.

## 15:55 UTC · Maven overlap replay with local parents

Ran `bash reproduce.sh` in overlap-maven for `eaacb696` and `8b7ae742`.
All 3,342 priority 1a and 80 priority 2 POMs were available. Adding
those files and 119 context paths across 93 pins restored 6,716
historical overlaps in both builds. All 85,569 baseline OSV matches
and 204 previous credits survived. No new credit.

Verified 2,478 parent edge occurrences per CLI. Another 291 parent
links remained unavailable. The older benchmark cache supplied 1,345
files. The 184 duplicate downloads agreed byte for byte. Integration
manifest SHA-256
`33814d720b5da731542feb2dc25abb1acc19ce39e6265abcbc0c44a7a0478d47`.
Strict **13,258**, conservative **13,307**.

## 16:01 UTC · Independent pins and expanded replay

- In uv-siblings, `bash offline.sh` checked 49 missing locks and 184
  manifests selected by linked consumers or same-commit references.
  All 119 matching manifest versions described the projects themselves.
  No new dependency pin matched. All 17 positive controls survived.
  Another 1,701 manifests lacked a known link and remain unchecked.
- In python-trees-7, `./commands.sh 674 823` verified 150 trees and
  repeated 240 CLI scans. Of 220 targets, 63 had candidate coverage
  across 62 files. The other 157 lacked eligible inputs. Zero gains.
- In pin-extra, `./commands.sh all` compared `3e8bce1b` and `946d9a91`
  across 324 further files and 456 context controls. Two locks added
  158 declarations. The sole target, gRPC's setuptools, already had
  credit through another lock. No losses.
- The expanded bundle's `./verify.sh` and `./reproduce.sh` verified
  `eaacb696` and `946d9a91` on 11,007 paths across all 1,665 gap pins.
  All 29,318 frozen gap occurrences were staged. Of 5,143 credits,
  5,097 reproduced at frozen paths and 46 at alternate paths.
  Both Yarn path changes retained a match elsewhere on the pin.
  No native identity losses or new credits. The 22,483 unavailable
  auxiliary paths limit historical overlap checks. Five historical
  matches with partial evidence need follow-up. This bundle predates
  the Maven overlay. Saved local archive SHA-256
  `9f6bac5f3b3ad4c7b6c0b457eb512e7431be5724c372a322d4c7ad1cdcffcae7`.

Strict **13,258**, conservative **13,307** throughout.

## 16:05 UTC · Local npm link names

Ran `./reproduce.sh` in npm-link-trial on 37 lock occurrences across 28
pins and 21 controls. The prototype recovered four Bifrost names from
version-matched local manifests while preserving install aliases and raw
values. None of the four displaced alias coordinates matched OSV.
Removing the manifests restored baseline output. The GitHub Docs target
under ignored `vendor` stayed excluded. Tests and vet passed.

The trial parses the same manifest once per link and keeps a second
manifest index. Check reuse of the existing JavaScript index and wider
overlap coverage before adoption. No credit yet. Strict **13,258**,
conservative **13,307**.

## 16:06 UTC · Unstaged files in six local benchmark caches

Ran `bash reproduce.sh` in aux-cache. Against 1,560 control files on
four pins, 265 POMs and two uv locks restored 3,258 matching OSV paths
for 66 versions already present elsewhere on their pins. Another 88
versions in eugenp/tutorials were outside the native OSV set. Normalized
results agreed between `eaacb696` and `946d9a91`. The second run
reproduced all 20 outputs. No losses or gains.

The original request list still has 18,715 eligible paths without
staged bytes after accounting for the earlier overlays and these additions.
This is a file count, independent of the remaining version gap.
Integration manifest SHA-256
`901245de1cb5ccb1377cfee9da00d9f4343b96d80ce8997c5f0d177b03eceac5`.
Strict **13,258**, conservative **13,307**.

## 16:09 UTC · Alias risk and final ranked Python batch

In npm-link-scope, `./reproduce.sh` checked 312 cached locks, covering
285 of 5,834 paths with shared npm evidence. No available manifest
showed a regression. Missing targets at 38 locks leave 152 identities
at risk on one path, including 140 without a confirmed stable alternate
source. These are possible losses, pending replay. Keep the trial on hold.

In python-trees-8, `./commands.sh 824 923` verified 100 trees, 115
eligible paths and 158 offline scans with `946d9a91`. No new exact
declaration for 29 targets with candidates. The other 71 lacked a new
eligible file. The repeat matched hashes. The combined receipts now
cover every rank from 1 to 923 exactly once, including the three skipped
ranks recovered separately. This establishes tree coverage for the
ranking only. Strict **13,258**, conservative **13,307**.

## 16:09 UTC · Historical Python matches with incomplete inputs

In overlap-five, `bash commands.sh verify` restored six exact requirements
files in Servo and Great Expectations. Both bundled builds recovered the
five historical matches missed during the expanded replay, plus seven
others. Together they supplied 50 additional native path matches per
build. No losses and no new gap credits. Servo's MyPy file references
19 more unstaged includes. Another 19 previously matched identities have
partial evidence there. Strict **13,258**, conservative **13,307**.

## 16:12 UTC · Indexed npm links and disjoint residual counts

In npm-link-index, `./reproduce.sh` used the existing JavaScript manifest
index. All 28 pins and 21 controls matched the first trial. Median time
on the synthetic 512-link case fell from 367 ms to 41 ms. Tests and vet
passed. The four Bifrost names remain provisional pending broader checks.

In residual-current, `./reproduce.sh` reproduced the
[946d9a91 breakdown](osv/residual-946d9a91.json) and both remaining
sets. Of **13,258** strict residuals, 9,705 are range endpoints, 2,178
are represented under other fields or formats, 1,298 are project records,
43 are malformed tokens, 20 are non-package records, eight conflict
with local versions and six are extraction misses. The six comprise
four Bifrost names, one GitHub Docs target in ignored vendor content
and one MetaGPT extra. Adding 49 withheld matches gives **13,307**.

The original 9,720 Python range endpoints included 9,507 represented
in the ranking. A uv root with a second range witness brought that
selection to 9,508. Of 213 omitted endpoints, 106 were outside the
tree study's search scope and 107 came from includes or the 14:00
Python source audit. All remain in the score. Checking 136 cached paths at 14 pins
yielded no exact match for the latter 107. No credit changes.

## 16:13 UTC · Spaced Python equality constraints

In spaced-review, `./reproduce.sh` verified all 183 identities across
225 occurrences, including 31 inherited through requirements includes.
The raw text, native constraint and canonical VERS agreed. The frozen
scorer leaves whitespace after stripping the equality operator and
rejects these values. No parser change is warranted.

Among 36 cached locks or snapshots, Servo selected distro 1.4.0 for
the declared 1.4. The two versions compare equal under PEP 440, but
only 1.4.0 already has literal credit. Two Feast Pixi locks lacked
cached bytes. Strict **13,258**, conservative **13,307**.

## 16:17 UTC · LlamaIndex sibling manifests

In uv-llama, `bash ./offline.sh --rebuild` checked all 612 manifests at
`abf5e30743f8c2c46fce69c9a935091e10423fb9`. All 502 additional files
matched their Git blobs. Extras and dependency groups were included.
Of 584 targets, 39 also appeared in ranges or unversioned declarations.
Every matching exact value was the project's own version. No independent
exact dependency or new score credit. Two offline runs agreed.
Strict **13,258**, conservative **13,307**.

## 16:18 UTC · Wider Bun lockfile replay

In bun-wide, `bash commands.sh --verify` and a second offline replay
checked 195 previously missing locks from 59 pins. Both builds reproduced
72,623 native coordinate–path matches. All 195 locks used versions 1–3.
Version 0 coverage still rests on the original control, which reproduced
all 156 credits against explicit package tuples. No losses or additional
credits. Strict **13,258**, conservative **13,307**.

## 16:20 UTC · Servo and Great Expectations include trees

In overlap-includes, `bash commands.sh verify` restored 20 Servo and
three Great Expectations files. Both builds reproduced all 19 targeted
Servo matches and resolved every local include in scope. Each gained
107 historical and 95 native coordinate–path pairs. No scored losses
or new credits. Both builds still lack historical inputs for 1,274
Servo and 21 Great Expectations matches. These were absent from the
earlier replay as well. Strict **13,258**, conservative **13,307**.

## 16:20 UTC · Ranked npm overlap controls

In npm-link-50, `./reproduce.sh` compared the indexed candidate with
`946d9a91` on 50 ranked locks and 29 exact-commit manifests. Of 553
links, 532 already named their targets and two lacked exact versions.
The remaining 19 had 18 matching names and one empty manifest name.
Output was byte-identical across all 50 pins. Both builds retained
105,792 historical OSV matches. Input hashes came from exact raw URLs
without independent tree verification. These selected locks give no
population estimate. Strict **13,258**, conservative **13,307**.

## 16:21 UTC · Missing npm target manifests

In npm-link-risk, `./reproduce.sh` replayed the first prototype on
38 risk locks, controls and the previous cohort. All 152 at-risk
identities survived across 161 paths, including all 140 without another
established witness. For 95 paths the name and version matched, 33 had a
different version and 33 lacked a manifest in the pinned tree. Seven
alternate paths remained uncached. The four Bifrost substitutions were
the sole changes. No credit pending the indexed resolver replay.
Strict **13,258**, conservative **13,307**.

## 16:23 UTC · Python inputs omitted from the direct-path ranking

In python-omitted, `./reproduce.sh` replayed 107 targets at 14 pins
with `946d9a91`. Three saved trees and 11 additional verified trees
supplied 151 candidate paths. Neither static inspection nor the CLI
found an exact match. All selected packaging manifests and requirement
files were verified. The 150-request cap left 99 install paths unread.
An incorrect directory priority affected acquisition order. Correcting
it promoted 11 unread paths without changing the candidate set.
Follow up on the remaining files and DeepTutor's generator as data.
Strict **13,258**, conservative **13,307**.

## 16:24 UTC · PyPI selections in Pixi environments

In pixi-scope, `./reproduce.sh` examined nine project locks at eight pins.
Neither Feast lock independently selected a residual PyPI version.
ONNX's lintrunner environment selected lintrunner 0.13.1 and
lintrunner-adapters 0.14.1 on four platforms. Both are explicit PyPI
artifacts with matching hashes and names, distinct from the Conda rows.
The ONNX lock matched Git blob `b88eb0acaac591c1a7935034a3dc4a1df66cfebd`.
The original scorer accepted both simulated references. The actual
`946d9a91` CLI emitted neither. No credit pending a detector replay.
Strict **13,258**, conservative **13,307**.

## 16:26 UTC · Remaining ranked Python inputs and search scope

In python-tail, `./reproduce.sh "$DEPLENS_AUDIT_REPO"` covered ranks
524–923. All 218 additional requests matched Git blobs. Repeating the
offline replay reproduced the saved hashes.

- The 90 additional setup.py files at 53 pins yielded no changes across
  `dcde92a6`, `eaacb696` and `946d9a91`.
- Across 143 new compiler paths and 46 controls, the current CLI added
  39 InsightFace and 43 Delta versions outside the gap. No citation
  linked to the frozen range inputs. Another 709 historical DepLens
  paths lacked retained bytes for this replay. No losses observed.

In python-scope-check, `./reproduce.sh` confirmed the frozen benchmark
includes all 106 targets skipped by the narrower search, including 95
vendored and 11 fixture cases. All 189 range citations were verified.
No same-project exact matches appeared in 276 cached paths. Complete
trees covered 29 targets. The other 77 still have partial evidence.
Strict **13,258**, conservative **13,307**.

## 16:29 UTC · Historical coverage at two pins

In overlap-two-pins, `bash commands.sh verify` restored 16 files.
Both builds recovered 1,274 Servo and 21 Great Expectations matches
and all 1,435 historical coordinate–path pairs for those identities.
The two pins now reproduce all 3,190 historical overlaps. Servo's
pytest 6.1.0 scored through `pytest-min/constraints.txt`. Its two OSV
paths supplied a lower bound and a spaced equality, both rejected by
the scorer. The repeat matched hashes. No losses or new gap credits.
Strict **13,258**, conservative **13,307**.

## 16:31 UTC · Accepted npm local link resolution

For v2/v3 links without an explicit name, use the existing JavaScript
manifest index to look up the target of an installed link. Require an
in-scope regular manifest with the same exact version. Preserve the
install alias in `declared_name` and the original `raw` value.
Bifrost's four required local compatibility packages at 1.0.0 now use
their declared names. No registry provenance is inferred.

The npm-link-final `./reproduce.sh` replay used 443 files at 59 pins,
including all 38 risk locks. All 152 at-risk matches and their 161
path witnesses survived. The four replaced names matched no frozen
identity. All 28 controls retained policy results. The separate random
sample is still pending. On the integrated branch,
`GOPROXY=off go test -count=1 ./...` and `GOPROXY=off go vet ./...`
passed. Strict **13,258 → 13,254** and conservative **13,307 → 13,303**.

## 16:32 UTC · Durable ledger and additional Python consumers

Replayed the [ledger commands](osv/ledger.md) through `bfb3ce6f` with
the saved four-row gain file. Both compressed remaining sets matched
the isolated npm replay byte for byte. Of 5,147 strict credits, five
came from the branch baseline. The 49 withheld identities are unchanged.

In uv-consumers, `bash ./offline.sh --rebuild` tested 312 additional
manifests for 279 Python targets across 46 pins with `946d9a91`.
All 71 matching version observations were project metadata. One
dynamic requirements input was unavailable, and 887 lower-ranked
manifests remain unchecked. No additional credit. Strict **13,254**,
conservative **13,303**.

## 16:33 UTC · Remaining installer files and DeepTutor declarations

In python-omitted-tail, `./reproduce.sh` closed all 99 unread paths
including the 11 reprioritized ones. Across 409 staged files at 14 pins,
42 offline scans with `946d9a91` produced no exact hits for 107 targets.

A static comparison of DeepTutor's 25 module manifests reproduced all
28 generated requirements files byte for byte. The 42 targets traced
to 46 bound declarations in seven manifests. None supplied an exact
pin. No project code ran. Strict **13,254**, conservative **13,303**.

## 16:35 UTC · Pixi trial, expanded inputs and npm sample

- In pixi-trial, `./reproduce.sh` replayed nine locks. Five schema 7
  inputs added 393 PyPI references and 388 scored versions. Only the
  two ONNX targets closed frozen gaps in isolation. Five new CODEOWNERS
  findings and incomplete artifact selections need review before adoption.
- In integrated-aux, `./verify.sh` and `./reproduce.sh rerun-aux`
  checked 15,751 files including 4,744 additions. Both runs reproduced
  all 5,143 credits at the earlier `946d9a91` checkpoint across 1,665
  pins. No native identity losses. The 17,867 unavailable auxiliary
  paths include 20 new Maven parent requests. This replay predates
  the Servo follow-up and four npm gains.
- In npm-link-sample, `./reproduce.sh` checked 299 prespecified locks at
  239 pins. All 110,724 recorded same-path matches survived. Output
  was identical. One Wasp target manifest returned 404, leaving 298
  fully assessed draws and one pending a Git tree check.

No additional credits. Strict **13,254**, conservative **13,303**.

## 16:40 UTC · Vendored and fixture inputs

In python-scope-tail, `./reproduce.sh` verified all 15 trees and 222
scoped inputs for the 106 targets. The original CLI matched none.
Servo's vendored html5lib lists the six19 factor in its Tox environment
matrix. Its test command explicitly installs `six==1.9`, and the same
test environment includes the original requirements file through
`requirements-test.txt`. This is a conditional test dependency.
No credit pending actual extraction. Unrelated examples and a gRPC
packaging inventory were excluded from evidence. Strict **13,254**,
conservative **13,303**.

## 16:42 UTC · Completed npm sample

In npm-wasp, `bash reproduce.sh` verified Wasp's pinned Git tree
`cd0ece612f2ca97af508e3a1b3bffbe7adda562c`. The Kitchen Sink example
has no tracked `.wasp` directory or gitlink. Both builds retained
wasp 1.0.0 on the sampled path and six other locks. A generated local
directory would change the inputs.

Replaying `bfb3ce6f` against `946d9a91` produced byte-identical output
on all 239 sampled pins. All 299 draws are now resolved and all 110,724
archived same-path matches survived. This sample covers only part of
the 5,499 remaining lock paths. Strict **13,254**, conservative **13,303**.

## 16:45 UTC · Python sibling manifests and Flower development tools

In uv-consumer-tail, `bash ./offline.sh --rebuild` verified the remaining
352 selected manifests plus semantic-router's requirements input. The
latter supplied 11 dependencies and cleared the partial extraction.
None of 163 uv targets had an independent exact match. Another 535
manifest candidates remain outside this particular review.

The wider ledger check found 50 explicit Poetry development declarations
for flake8 3.9.2, types-requests 2.27.7 and pylint 2.8.2 in 17 Flower
manifests. The CLI skips the legacy table. The original requirements
file uses spaced equality operators. Verify the subproject relationship
and actual extraction before credit. Strict **13,254**, conservative
**13,303**.

## 16:46 UTC · Other Python resolution formats

In python-lock-scope, `./reproduce.sh` replayed 14 pins covering 913
PyPI residuals. Four PaperSpine runtime locks supplied 121 explicit
pip entries. LearnOpenCV's environment export supplied 244 pip pins
separately from Conda. None matched a target. All 45 acquired paths
passed Git blob verification. Tree listings covered 987 of 1,229 pins.
The remaining 242 pins account for 425 conservative PyPI identities.
Another 328 low-priority file candidates lacked bytes. No credit.
Strict **13,254**, conservative **13,303**.

## 16:48 UTC · Accepted Pixi schema 7 PyPI selections

In pixi-final, `./reproduce.sh` verified 393 references against selected
artifacts across nine locks. The revised parser preserves numeric
version spelling, checks duplicates through YAML aliases and reports
incomplete selected records. It handles remote PyPI wheels and source
archives in schema 7. Conda packages, local projects and schema 4 remain
outside the detector. All 41 probes and six ownership controls passed.
The five findings in the earlier trial reflected missing CODEOWNERS
coverage on newly detected sources. No policy rules changed.

ONNX's lintrunner 0.13.1 and lintrunner-adapters 0.14.1 account for
both new matches. The integrated `GOPROXY=off go test -count=1 ./...`
and `GOPROXY=off go vet ./...` passed. Strict **13,254 → 13,252**,
conservative **13,303 → 13,301**.

## 16:49 UTC · Pixi ledger and Maven resolution evidence

The [ledger replay](osv/ledger.md) through `321055e6` matched both
isolated Pixi remainders byte for byte. Of 5,149 strict credits, five
precede the experiment changes. Withheld count unchanged at 49.

In maven-independent, `bash reproduce.sh` checked 26 residual Maven
bounds at 16 pins with `bfb3ce6f`. All POM control pairs survived.
No other verified file independently selected a target version.
ConstLib-1.4.jar lacked matching Maven metadata and the nearby install
configuration used different coordinates. The OpenAPI workflow covered
other samples. Strict **13,252**, conservative **13,301**.

## 16:53 UTC · Conditional Tox command trial

In tox-trial, `./reproduce.sh` replayed Servo's six original files with
and without html5lib's Tox configuration. The prototype recovered
six 1.9 only from the Tox command and preserved its six19 factor,
test scope and source group. It reported partial extraction for
includes and substitutions. Five negative controls emitted no
references. Tests and vet passed on the isolated revision. The Pixi
rule list changed after that revision, so integration and broader
checks remain pending. Strict **13,252**, conservative **13,301**.

## 16:56 UTC · Flower development scope

In flower-scope, `bash reproduce.sh --rebuild` checked 92 manifests.
The full set contains 62 declarations across 21 projects for three
identities. The owning `baselines/flwr_baselines/pyproject.toml` at
Git blob `2f8578c2da7a33570b1a76d1bc45b504ce92ac04` pins pylint,
flake8 and types-requests at lines 60, 61 and 64. Each version agrees
with the same project's development requirements. This supports
same-project credit if extracted. It does not prove a shared export
or identical installation, as Black and mypy differ between files.
The baseline CLI scored none. Strict **13,252**, conservative **13,301**.

## 16:56 UTC · Modern Poetry declarations stored as text

In poetry-raw, `./reproduce.sh` examined 1,381 raw-only references
across 118 manifests in the pre-Pixi checkpoint. Of 240 exact forms,
only OpenMythos's root `torch = "2.11.0"` matched a remaining identity.
Original-byte replay with `bfb3ce6f` confirmed that DepLens preserved
the declaration as text without a structured constraint. The training
requirements declare a lower bound and name open-mythos without a
version. A shared environment remains unverified. Of 82 manifests
with same-name references, 38 had only archived rows available.
No credit. Strict **13,252**, conservative **13,301**.

## 16:58 UTC · Legacy Poetry trial and Tox coverage

In poetry-dev, `./reproduce.sh` replayed 1,379 manifests at 78 pins.
The isolated patch recovered all three Flower versions without losing
prior references. It derives keys by splitting serialized text, which
can misread quoted keys containing the separator. Use the original
TOML keys and values for modern and legacy tables before accepting.

In tox-scope, `unshare -Urn python3 -B replay.py` checked 1,746 inputs
out of 4,440 candidates, including all 120 scoped tox.ini files.
Besides Servo's conditional command, Beam's Python SDK declares
tensorflow 2.12.0 under `[testenv:py{311,313}-vertex-ai]`. Its
separate test requirements declare a lower bound. The first prototype
does not support this section syntax. Seven other matches were spaced
pins already emitted from included files. No credits yet.
Strict **13,252**, conservative **13,301**.

## 17:03 UTC · Tox integration controls

In tox-review, `./reproduce.sh` verified the revised prototype on
`321055e6`. The updated detector list retained Pixi, and all 698 prior
fixture sources agreed after diagnostic ordering was normalized.
Indented peer options no longer extend earlier values. Five negative
controls produced zero references. The Servo six19 pin survived.
Tests and vet passed. The full Tox cohort and literal brace lists
remain to be checked. Strict **13,252**, conservative **13,301**.

## 17:09 UTC · Test environments and Poetry declarations

- In beam-scope, `python3 -B verify.py` and `python3 -B replay.py` checked
  23 pinned blobs. Beam's Tox environments select uses_vertex_ai and
  pin TensorFlow 2.12.0. The Dataflow job selects vertex_ai_postcommit
  and installs the frozen lower bound separately. The baseline earned
  zero. A future Tox match would qualify for strict credit only.
- In poetry-context, `./reproduce.sh` replayed 1,381 raw rows across 118
  manifests on 321055e6. OpenMythos alone had a matching exact version
  in those rows. The training instructions leave the environment open.
- In poetry-unified, `./reproduce.sh` tested original TOML keys across
  main, group and legacy dev tables. The trial recovered the three
  Flower dev pins and OpenMythos torch in 250 scans without score losses.
  Tests and vet passed. Defer credit pending wider replay.
- In python-last-trees, `./reproduce.sh` checked 242 remaining trees
  covering 425 residuals on bfb3ce6f. Langflow generated its own version.
  A stale queue fetched 19 extra LangBot plugin files, excluded from
  replay. No independent match. Another 164 candidate paths need review.

Strict **13,252**, conservative **13,301**.

## 17:10 UTC · Integrated replay and adjacent manifests

In spaced-neighbors, `./reproduce.sh` checked 177 spaced Python versions
outside Flower, all 74 original files and 83 of 98 nearby manifests.
OpenAPI Generator and Grex supplied three exact declarations. DepLens
already emits their canonical VERS. The original scorer rejects the
space after the equality operator. Fifteen candidates remain unchecked.

The integrated-pixi archive compared eaacb696 with 321055e6 on 16,687
files across 1,665 pins, including all 29,318 frozen gap evidence pairs.
The 936 added files resolved 402 auxiliary requests and all 19 open
Servo witnesses. Both Yarn path changes retain their identities at other
paths. All 5,149 strict credits and 3,574 credited paths reproduced.
No new gap matches appeared. The 17,465 unavailable auxiliary requests
limit regression coverage. Strict **13,252**, conservative **13,301**.

A fresh extraction reproduced the results with `./verify.sh` and
`./reproduce.sh recheck` in the bundle directory. The durable local copy
of `deplens-osv-321055e6-pixi.tar.zst` passed SHA-256 verification against
`9f0fcc34b643f87b61c6c56caceb43e8d6dea9e1b9f090439b370e8e1ad0b76e`.

## 17:14 UTC · Literal Tox test dependencies

Test whether literal registry declarations and pip arguments in test
environments supply independent pins. In tox-final, `./reproduce.sh`
compared 321055e6 with the candidate on 120 pinned INI files. All 465
references matched literal lines, with zero scored path losses. Forty
context paths were unavailable. The 112 detected sources also triggered
112 CODEOWNERS findings on the staged inputs. Of those sources, 51 had
unsupported extraction and 38 were partial. The parser preserves factors
and brace lists without evaluating substitutions or running commands.

Servo's six19 factor pins six 1.9 in the same test installation. Beam
pins TensorFlow 2.12.0 in a separate Tox environment. Withhold Beam in
the conservative count, correcting the provisional replay that credited
both. Strict **13,252 → 13,250** and conservative **13,301 → 13,300**.

## 17:15 UTC · Tox checkpoint

`GOPROXY=off go test -count=1 ./...` and `GOPROXY=off go vet ./...`
passed. The documented `ledger.py --manifest` replay with the updated
withholding list verified 5,151 strict credits including 50 withheld
through 60d265c6. The prior 49 withheld identities remain unchanged.

## 17:20 UTC · Independent pins in the remaining Python trees

In python-last-followup, `bash reproduce.sh` checked all 164 candidates
for independent pins matching 122 targets across 48 commits. Seven paths
came from cache and 157 fresh responses matched their Git blobs. The
offline 321055e6 CLI reproduced all 48 starting inventories. The added
files supplied 59 other coordinates and zero target matches. Neither
xberg benchmark lock contained a target name. LangBot's plugin dependency
is a separate package from its editable project root. No change to the
current totals of **13,250 strict** and **13,300 conservative**.

## 17:22 UTC · Nox installs and setup.cfg

In nox-cfg, `./reproduce.sh` checked whether static declarations could
supply exact versions for outstanding PyPI identities. Tree listings at
all 1,229 pins yielded 347 candidates. The 34 inspected Nox files and
306 setup.cfg files contained 68 exact declarations. None matched a
residual. Across 199 paired offline scans, 321055e6 added seven other
versions and lost none. Results held against both the Pixi and Tox
ledgers. Seven files in separate fixture directories await verification.
Strict **13,250**, conservative **13,300**.

## 17:23 UTC · Poetry registry constraints

In poetry-final, `./reproduce.sh` replayed 4,231 files from 121 pins.
A check against Poetry Core 2.2.1 classified 1,381 original declarations
as 235 exact pins, 1,064 ranges, 74 direct declarations and eight lists.
Reject the first unified patch. It allowed invalid equality syntax and
file declarations to create false matches, converted caret and wildcard
expressions to literal VERS and dropped two synthetic compatibility cases.

The replacement reads native TOML keys, leaves alternate lists raw and
preserves constraints when VERS conversion is unsafe. No prior sources,
names, scored coordinates or path matches were lost. The isolated base
was 321055e6. Its four gains are disjoint from Tox. On the combined tree
`GOPROXY=off go test -count=1 ./...` and `GOPROXY=off go vet ./...` passed.
The three Flower development pins match in the same project. Withhold
OpenMythos torch 2.11.0 from the conservative count because the training
install has no established link to the root pin. Strict **13,250 → 13,246**,
conservative **13,300 → 13,297**.

## 17:23 UTC · Poetry checkpoint

The documented `ledger.py --manifest` run on the durable inputs through
fe301493 reproduced 5,155 strict credits, including 51 withheld.
The combined CLI replay will check the two parsers together.

## 17:27 UTC · pnpm release archives

In pnpm-release-proof, `unshare -Urn -- python3 -B verify.py` checked
whether published release assets independently support the lock records.
Two Stremio packages, one Aptos package and three Teleport packages
matched both the locked SHA-512 and the name and version in the archived
package.json. Six other candidates lacked strong lock digests and stay
withheld. The acquisition used 18 requests including six redirect retries.

The ledger replay on d0e179da removed only these six withholding rows.
The strict remainder stayed byte-identical at **13,246**. Conservative
**13,297 → 13,291** with 45 withheld. The earlier integrated replay
uses the previous withholding list. The local checkpoint retains the
release proofs and both versions of the ledger.

## 17:31 UTC · Wider Tox replay and malformed input controls

In tox-wide, `./reproduce.sh` compared 321055e6 and 60d265c6 on 120
additional INI files. Three added versions were outside the remaining
gap. All 584 references across 240 files had literal support. The
unsupported brace factor in Beam repeated a NumPy version already found
in another section. File operands caused 80 of 123 original warnings.
A further 63 files in separate projects remain unchecked.

Among 67 probes, a duplicate ignored key, duplicate unrelated section
and malformed section header each allowed a false pytest pin. Leading
options on pip and Python also caused silent misses. No credit for
synthetic cases. Strict **13,246**, conservative **13,291**.

## 17:31 UTC · Deferred Python neighbors

In python-neighbor-tail, `./reproduce.sh` replayed the 22 remaining
paths across 14 commits on 60d265c6. The seven Nox and setup.cfg paths
were separate fixtures. None of the 15 nearby manifests supplied an
independent exact match. All 19 raw responses matched their Git blobs.
No added target witnesses or coordinate losses. Current remainders
stay at **13,246 strict** and **13,291 conservative**.

## 17:33 UTC · Historical matches at risk of npm renames

In overlap-pixi-scope, network-isolated `python3 -B replay_cached.py`,
`scope.py` and `verify_audit.py` checked which unstaged sources could
lose a historical match after a parser change. The 321055e6 comparison
retained all staged OSV identities. Another 173 cached files across 64
pins restored 17,489 existing matches. The accepted Poetry parser kept
both scalar controls, and archived source groups cleared 236 flagged
identities.

Of 449,320 historical matches still absent from that staged comparison,
253,495 cite 1,747 unavailable npm locks. For 249,789 we lack a recorded
stable alternative. These are potential exposures pending inspection of
the link records. They are separate from the frozen gap. Prioritize
the 1,700 locks without a stable witness first. The priority TSV has
SHA-256 `3db729b3c42cd46671bec281a3cc35f18c75234774439ea996aba9d3c92ed075`.
Strict **13,246**, conservative **13,291**.

## 17:38 UTC · Remaining Tox fixtures

In tox-tail, `bash reproduce.sh` checked 63 files against 47 PyPI
identities at six pins on f7b0a76f. All 61 distinct Git blobs verified.
The 23 scored sites were supported by literal declarations and none
matched a target. All files passed the independent INI check. Two
SQLFluff inheritance fixtures produced no Tox source record. A distinct
count by host, repository, commit and path across tox-wide and tox-tail
confirmed 303 unique inputs. The ledger reproduced byte for byte at
**13,246 strict** and **13,291 conservative**.

## 17:40 UTC · Tox section and option integrity trial

In tox-integrity, `bash reproduce.sh` checked the proposed INI validation
on f7b0a76f. All three malformed controls produced errors and zero pins.
The other 64 probes were unchanged. Across 240 cached files the two CLIs
agreed on all 584 references, 365 warnings and scores, including both
Servo and Beam. Tests and vet passed. The patch applies cleanly. Check
the remaining 63 files before accepting. Strict **13,246**, conservative
**13,291**.

## 17:44 UTC · CI and Docker install commands

In ci-pin-scope, `./reproduce.sh` searched the trees of 1,229 PyPI
pins for independent install declarations. The offline 60d265c6 replay
covered 353 cached paths at 99 pins. Nine files contained 19 missed
literal pins, mostly GitHub Actions pip commands and a Docker uv pip
command. None matched either residual set. The tree survey identified
120 additional paths for direct inspection. The current gap remains
**13,246 strict** and **13,291 conservative**.

## 17:45 UTC · Tox validation rejected on valid input

In tox-integrity-tail, `sh reproduce.sh` compared 02d4a8a9 with the
proposed validation. All 63 remaining files matched byte for byte,
including 171 references, 45 warnings and 61 ownership findings.
Python 3.12 ConfigParser accepted three probes where the candidate
dropped a valid pin. It conflated I and İ as option names and misread
nonbreaking spaces in two continuations. A fourth failure involved a
DEFAULT header with a bracketed comment when inline comments were
enabled. Reject this patch. Strict **13,246**, conservative **13,291**.

## 17:47 UTC · Reconcile strict and conservative discrepancies

In residual-fe301493, `./reproduce.sh` independently subtracted all
gains from the frozen set and matched the durable f7b0a76f ledger.
The [disjoint breakdown](osv/residual-fe301493.json) covers all 13,246
strict residuals. The 45 withheld credits bring the conservative total
to 13,291. Each strict identity has one primary explanation.

| Explanation | Identities |
| --- | ---: |
| Comparison or range endpoint | 9,700 |
| Already represented under another name, field or spelling | 2,175 |
| Own project, workspace member or project reference | 1,298 |
| Malformed declaration or scanner token | 43 |
| Local, orphan, fallback or assembly record | 20 |
| Linked manifest and lock versions disagree | 8 |
| Extraction lead | 2 |

The two leads are MetaGPT's explicit pylint test extra and
the GitHub Docs local stub. The stub's canonical manifest is under
the original vendor exclusion. Keep that exclusion. A narrower test
of literal items alongside unpacking may help MetaGPT. The categories
describe saved evidence and cannot exclude new independent declarations.

## 17:53 UTC · Integrated Python replay and Tox validation

In integrated-poetry, the fresh bundle extraction passed 20,217 file
checksums. Running `./verify.sh` and `./reproduce.sh recheck` reproduced
both binaries, all 5,155 strict credits and all 3,639 credited paths.
All 29,318 frozen evidence pairs were staged across 1,665 gap pins.
The six additions since Pixi used alternate paths. There were no new
losses or uncredited gap matches. The stage lacks 17,481 auxiliary
paths, including 31 Tox context files.

The durable archive `deplens-osv-fe301493-poetry.tar.zst` has SHA-256
`8b646457f00f35464b26d8394996d55faa808d387d076f026c5ef2f2650cf4ed`.
Its d0e179da ledger withholds 51 credits and leaves 13,297 conservative
gaps. Replaying the same inputs with the f7b0a76f release evidence
reproduced the latest three ledger files byte for byte. From the
checkout, set `bundle` to the extracted bundle directory and run

```sh
python3 -B docs/research/osv/ledger.py \
  --gap "$bundle/fixed/freeze/historical-gap.jsonl.gz" \
  --gain-root "$bundle/fixed" --manifest docs/research/osv/gains.tsv \
  --withhold docs/research/osv/withhold.tsv --output "$(mktemp -d)"
```

In tox-revised, `sh reproduce.sh` preserved all 303 cached configs and
tested 82 synthetic controls. The three invalid inputs emitted no pins.
Offline tests and vet passed. The candidate duplicates INI traversal.
Try a single pass before adoption. Strict **13,246**, conservative **13,291**.

## 17:55 UTC · Reject partial literal extraction beside unpacking

In setup-literals, `bash evidence/reproduce.sh` tested whether the
existing access checks suffice to retain literals beside an unresolved
unpack. Of 1,244 setup files only MetaGPT changed, adding 58 references
including pylint 3.0.3. All 315 control inputs stayed unchanged.
The trial also emitted a dependency after a later argument cleared
its list. Blocking calls in sibling arguments lost the MetaGPT gain
because its setup call uses find_packages. Rebinding remained unsafe.
Reject the change despite passing Go tests and vet. Strict **13,246**,
conservative **13,291**.

## 18:02 UTC · Complete the Tox context replay

In tox-context, `./reproduce.sh recheck` restored 31 missing inputs
across 26 pins. All matched the recorded Git blobs. Both eaacb696
and fe301493 ran offline. Twelve new coordinate and path observations
yielded zero new target identities and no losses. All 239 prior credits
and 67 claimed paths in scope reproduced, including both Tox gains.
The 19 output files matched a fresh replay byte for byte. The durable
overlay's stages-additions.jsonl.gz SHA-256 is
`f549cde0b5d0572bb97b39a680fbe04ed1f0957cafed05bb99a2b540c67c3c39`.
Strict **13,246**, conservative **13,291**.

## 18:03 UTC · Independent local links and CI commands

In npm-independent, offline `replay.py` and `leads.py` tested 219 files
at nine pins on fe301493. All eight conflicting linked versions were
already reported under canonical names. RailsAdmin's dummy app emits
rails_admin 4.0.0-beta2, while OSV uses the path component `..`. The
root lock repeats its own version and the manifest says 4.0.0-rc.
GitHub Docs has no verified in-scope source for the stub name.

In ci-pin-followup, `./reproduce.sh` checked 120 Git-verified files
from 83 commits on f7b0a76f. Eight missed literals fell outside the
frozen gap. Ruff's action uses a lock with py-fuzzer 0.0.0 as its own
editable project. Leave generated or caller-supplied values unresolved.
Neither experiment earned credit. Strict **13,246**, conservative **13,291**.

## 18:03 UTC · Select the Tox integrity check

In tox-single, `reproduce.sh` compared both validation designs against
45d7a21e. All 419 paired CLI outputs agreed between candidates, covering
303 configs, 82 controls, fixtures and witness scans. The generated
comparison agreed on 225,000 cases. A single loop still had to track
two continuation states because comments can change field boundaries.
It added 11 production lines and deferred errors across the loop.

Accept the separate validation pass from tox-revised. It rejects the
six malformed controls and retains the valid Unicode-indented pin.
It avoids new duplicate checks for ambiguous headers and Unicode
option names and preserves both Tox gains.
`GOPROXY=off go test -count=1 ./...` and `GOPROXY=off go vet ./...`
passed. Strict **13,246**, conservative **13,291**.

## 18:14 UTC · Native syntax review of the 43 malformed targets

In malformed-review, `./reproduce.sh` replayed fe301493 across 523
files at 17 pins. The scorer matched none of the 43. Revise the
17:47 interpretation for O3DE. Pip 24.0 retains pluggy 1.6.0 before
the hash options and discards a stray atomicwrites token on the same
logical line. This is a third extraction opportunity. Three trailing-dot
equalities work with pip's bundled Packaging 21.3 but fail with 24.0.
Check the projects' intended environments before considering support.

Of the other 39, 18 use project-specific tags, six are comparison
operands, nine have names assembled from separate words and six Yarn
alias names contain a trailing quote. The valid alias targets and five
untagged exact versions differ from the frozen coordinates. No credits.
Strict **13,246**, conservative **13,291**.

## 18:15 UTC · Nearby Poetry tables

In poetry-neighbors, `./reproduce.sh` inventoried 5,307 pyproject.toml
paths in 1,229 trees. Of the paths outside both prior replays, 344 were
inspected, including 228 verified raw responses. No legacy development
tables were found. One file had invalid TOML. The 297 paired scans with
60d265c6 and fe301493 produced identical JSON. The Flower controls
reproduced. The OpenMythos environment link remains unverified.

Defer 479 uncached manifests linked only to uv project or workspace
records. The remaining search also excluded unrelated directories.
No new credits or regressions. Strict **13,246**, conservative **13,291**.


## 18:17 UTC · Experiment log reconciliation

The independent review through cf27e152 matched all 29 gain files
to their hashes and recalculated the strict percentages. Backfilled
three zero-credit rows using the saved report times, rounded down
to UTC minutes. Marked the uv allocation and initial Yarn guard
variants rejected. Clarified the Tox controls and residual leads.
The totals remain **13,246 strict** and **13,291 conservative**.

## 18:22 UTC · Legacy equality syntax

In legacy-scope, `bash reproduce.sh` checked 32 files and confirmed
all three trailing dots in their pinned Git blobs. Sygil's Conda file
specifies pip 20.3 and includes the requirements for jsonmerge and
matplotlib. CP Algorithms specifies Python 3.7 for the preview using
watchdog. The exact installers and selected artifacts are unknown.
Pip 24.0 accepted the three legacy comparisons. Pip 26.1.2 rejected
them and cf27e152 reported diagnostics. Keep the existing grammar.
No inferred versions. Strict **13,246**, conservative **13,291**.

## 18:27 UTC · Rebuild frozen inputs and replay cf27e152

In freeze-closeout, `python3 -B freeze.py --bench "$bench" --output
"$PWD/rebuild"` at 809e68d4, followed by `audit.py` and
`check_classifier.py`, reproduced all nine frozen artifacts byte for
byte. All 22,000 scanner reports, 22,000 metadata files and 16 scoring
inputs matched. The 11,000 scored pins include the 13 extension pins.
Filtering excluded 5,958 SBOM-only identities and retained 3,844 with
mixed evidence. Of the 18,401 historical misses, 5,609 occurred when
DepLens had higher raw counts and 1,618 when the totals tied.

In integrated-release, `./verify.sh` and `./reproduce.sh recheck` in
the extracted bundle verified the paired eaacb696 and cf27e152 scans.
The 18,492 files cover all 29,318 frozen gap evidence pairs at 1,665
pins. Of 5,155 credits, 5,101 reproduced on a frozen evidence path and
54 only on another path at the same pin. The 512 added paths restored
17,431 historical overlaps. No new native matches were lost. Another
17,289 auxiliary paths lack staged bytes. This limits regression coverage.

The durable `deplens-osv-cf27e152-release.tar.zst` SHA-256 is
`52613a89cfdca2f42f547eb085832ebf861dea9c0c3d912c99e23cc256d37a18`.
A fresh extraction reproduced the three archived binaries and reports.
All three ledger files matched the saved release checkpoint byte for
byte. Strict **13,246**, conservative **13,291**.

## 18:29 UTC · Preserve the requirement before pip hash options

In pip-tail, `./reproduce.sh` confirmed with pip 24.0 that the first
five physical lines in O3DE form a single requirement. Preserve pluggy
1.6.0 with both SHA-256 hashes and the original logical line. Warn about
the discarded atomicwrites operand and report partial extraction.
Recovery requires full-length supported hashes. The compiled lock and
plain pin list guards remain strict.

Compared to cf27e152, the candidate recovered exactly this one version
on its original OSV path across 18,492 release files and 2,030 additional
distinct paths. No detector changes or losses. The staged Go suite and
vet passed with GOPROXY=off. Strict **13,246 → 13,245**, conservative
**13,291 → 13,290**. The 17:47 partition predates this gain, which
removes one of the 43 disputed tokens.

## 18:30 UTC · O3DE ledger checkpoint

The documented ledger command verified the 30 gain files through
5f01f217. All 5,156 strict credits are distinct, including five from
the branch baseline. The 45 holds are unchanged. The new gain closes
one pin, leaving 1,429 strict and 1,437 conservative pins with gaps.

## 18:35 UTC · Reconcile the remaining identities after O3DE

The [updated breakdown](osv/residual-5f01f217.json) assigns one primary
reason to each of 13,245 strict gaps. Of these, 9,700 are range endpoints,
2,175 already appear under another spelling or field, and 1,298 describe
projects. The other 72 include 39 malformed tokens, 20 non-package
records, eight local version conflicts, three legacy pip equalities and
two extraction leads. MetaGPT's computed extras failed mutation controls.
GitHub Docs keeps the target manifest under the excluded vendor directory.

The offline audit ran `sh reproduce.sh` in `residual-pip`. The gain and
withholding manifests, ledger and both remainder hashes match the saved
checkpoint. Only O3DE left the strict set. Three surviving rows moved to
legacy syntax. The same 45 withheld identities bring the conservative
remainder to 13,290.

## 18:36 UTC · Audit the 54 credits from alternate paths

The offline replay in `alternate-closeout/reproduce.sh` confirmed 119
identity and path pairs at 16 pins through cf27e152. O3DE then added a
match on its original path. Of the 54 alternate credits, 46 have evidence
in the same project or install target. Six existing holds stand. Two
baseline setup.py credits also need holds under the same evidence rule.

Google Research pins dm-sonnet 1.23 in EBP. The frozen lower bounds
belong to two other projects. Spinning Up pins cloudpickle 1.2.1 in the
root package. Its documentation requirements use a compatible range and
the saved Makefile does not establish that the docs install that package.
The pinned Read the Docs recipe is the remaining check.

Replaying the [ledger](osv/ledger.md) with both holds leaves the strict
file byte-identical at 13,245. The conservative remainder rises from
13,290 to **13,292** with 47 holds. The 18:35 classification snapshot
predates these two holds.

## 18:38 UTC · Historical npm link coverage

Would adding the missing locks reveal a regression in local link names?
The offline `npm-overlap-wide/reproduce.sh` replay compared 946d9a91
and fe301493 across 426 pins. Both reproduced all 630,511 historical
coordinate and path pairs on 1,747 queued locks, covering the 253,495
previously unverified identities. No native match was lost. Only the
four known Bifrost names changed. No additional frozen credits.

The saved overlay contains those locks and 90 manifests. Git IDs verified
1,036 paths. Exact-commit receipts and SHA-256 cover the other 801.
The copied overlay passed `sha256sum --quiet -c SHA256SUMS`. Its
`stages-additions.jsonl.gz` hash is
`5f28b28ffa82c79ef6d8e66bb93eac43bc58326baf1e16bb639827959ac7e739`.
Three target manifests returned 404 at NixOS and Bun. The staged
matches survived, pending a check of the tracked trees.

## 18:39 UTC · Spinning Up documentation build

The [pinned recipe](https://github.com/openai/spinningup/blob/038665d62d569055401d91856abb287263096178/readthedocs.yml)
selects an image and Python 3.6. It gives no install command or requirements
path. The Makefile runs Sphinx and the docs requirements omit the root
package. All four files matched the pinned Git blobs. The command
`sha256sum -c SHA256SUMS` passed in `docs-build-proof`.
Keep cloudpickle 1.2.1 strict only. The hosted build remains unverified.

## 18:42 UTC · Resolve the three npm target requests

The pinned Git trees lack both NixOS package directories and Bun's
resolved fixture directory. All three archived lockfiles match the
tracked blobs. The previous replay retained all 1,170 historical pairs
on these locks. This closes the three 404s without adding generated
files or changing either score. The tree verification commands are in
`npm-tree-closeout/commands.sh`. The saved `evidence.json` SHA-256 is
`1b92098bc40d62540d3a04d97901467ebc14faa5d0782c7f7469ced5fcaecfb3`.

## 18:44 UTC · Rebuild and replay the pip checkpoint

A fresh extraction of `deplens-osv-5f01f217-pip.tar.zst` reproduced the
three CLI binaries, four audits and 5,156 strict credits. The replay
covered 18,492 files at all 1,665 pins and 29,318 frozen gap pairs.
Compared with cf27e152 only O3DE pluggy 1.6.0 was added. No scored
identities or paths were lost. The archived ledger at 173d1161 used
45 holds and reproduced 13,290 conservative gaps. The two later holds
bring the current conservative count to 13,292.

Run `./reproduce.sh recheck` in the extracted bundle. The saved archive
passed `sha256sum --strict -c deplens-osv-5f01f217-pip.tar.zst.sha256`
with digest `c8019e5eaaf11d5af69389511c169a71ac53a7889c507c5c85554ff46fc015ba`.
This snapshot precedes the additional npm overlay.

## 18:44 UTC · Verify revised conservative accounting

Two offline runs of `residual-alternate/reproduce.sh` verified all 30
gain files. The [updated classification](osv/residual-d958facf.json)
preserves every strict classification and all 45 earlier holds. Only
dm-sonnet and cloudpickle joined the conservative remainder. The
5,156 strict credits include 5,109 with corroborating evidence.

## 19:06 UTC · Combined offline replay

The archive combines 20,329 paths across all 1,665 gap pins, including
the 1,837 npm additions. A fresh extraction reproduced the three builds,
replay reports, 30 gain files and repacked archive byte for byte.
All 29,318 frozen gap pairs were staged. Of 5,156 strict matches, 5,102
match an original path and 54 match another path at the same pin. The
47 holds leave 5,109 conservative matches. No new credit.

Compared with eaacb696 on identical files, 5f01f217 retained all native
OSV identities and exact native path matches. Two Yarn references moved
off other paths while the original OSV paths retained both matches.
The unfiltered comparison removed 3,949 coordinates and 4,470 path
pairs. The overlay itself lost no scored matches.

The replay lacks 15,510 auxiliary paths at 1,041 pins. There are 195,522
historical overlaps without a staged historical witness that the candidate
did not reproduce. Every overlap with a staged historical witness still
matched somewhere at its pin. This limits conclusions about full scans.

The saved archive is `deplens-osv-5f01f217-final.tar.zst` in the
[local checkpoint](osv/ledger.md#offline-replay). Its SHA-256 is
`5c53865a7595383e82285fbe474dcbdaf1abb2a37c8e00f622ddd9b5de66ac33`.

```sh
checkpoint="$HOME/.local/share/deplens/osv-5ce84b9f"
archive=deplens-osv-5f01f217-final.tar.zst
(cd "$checkpoint" && sha256sum --strict -c "$archive.sha256")
out=$(mktemp -d)
tar --zstd -xf "$checkpoint/$archive" -C "$out"
(cd "$out/bundle" && ./reproduce.sh recheck)
```

## 19:15 UTC · Account for removed coordinates

The offline `removal-audit/reproduce.sh` audit matched each removed
coordinate and path pair to a replacement on the same path in 345 files.

| Change | Removed coordinates | Removed path pairs |
| --- | ---: | ---: |
| pnpm registry prefix | 2,212 | 2,212 |
| pnpm Rivet URL versions | 3 | 3 |
| Bundler platform split | 1,286 | 1,725 |
| Yarn alias targets | 443 | 513 |
| Bifrost npm local links | 4 | 4 |
| Hudi Maven interpolation | 1 | 13 |
| Total | 3,949 | 4,470 |

None of the removed coordinates matched the native OSV or SBOM inventory.
The two former Yarn paths declared aliases. Turborepo still reports
typescript 6.0.2 in Bun and HHVM reports react-helmet-async 1.3.0
in Watchman's Yarn lock. Of 2,212 pnpm keys with a registry prefix,
60 preserve the host in the importer text. The other 2,152 corrected
references keep the version but omit the mirror hostname from CLI output.

## 19:23 UTC · Preserve explicit pnpm mirror hosts

Accepted a metadata change after the combined replay. For validated v5
and v6 package keys, retain the literal registry host and optional port
on the importer. On a deduplicated store reference, require all keys to
agree. This avoids assigning a mirror to an unqualified resolution.

The isolated CLI comparison in `pnpm-provenance` covered the five affected
locks. Of 2,212 audited references, 2,003 recovered the missing hostname
and 60 already carried it in raw text. The other 149 had competing
unqualified resolutions. After removing the added registry fields, all
6,505 references and the rest of the JSON matched byte for byte. Both
builds retained 6,242 native identities and 6,240 native path matches.
The offline Go suite and vet passed. The integrated files match the tested
prototype. The portable full replay remains at 5f01f217. This later
change was verified on these five locks only and earns zero credit.

## 19:27 UTC · Reconstruct the 13,330 checkpoint

The [source breakdown](osv-version-sources.md) uses the 13,258 strict
classification plus the 23 earlier plain pin list gains. Joining those
keys to the 4803b59b classification confirmed 23 range endpoints. The
49 holds at 3e8bce1b bring the total to 13,330. Both the category and
ecosystem totals reconcile with the current 13,292. No scoring changes.

## 19:28:55 UTC · Closeout

All delegated work finished before the cutoff. The watchdog is disabled.
The [gain manifest](osv/gains.tsv) and [withholding list](osv/withhold.tsv)
record the final accounting. No additional score changes.
