# setup.py extraction experiment

Grow the percentage of reviewed Python requirements that a downstream tool can read from deplens JSON using the package name and declared constraint. Run the existing CLI against one release file at a time. Every trial uses the same inputs and evaluator.

## Baseline

Built from `dcde92a6344b01086e1186499c61ebbccd25b411` with Go 1.27.5. The development split has 16 projects. Fourteen contribute 72 unique, readable requirements. The other two exercise dynamic declarations and a file with no target keywords.

| Development metric | Baseline |
| --- | ---: |
| Structured recall, averaged per project | 0.00% (0 of 72 references) |
| Raw recall, averaged per project | 78.16% (49 of 72 references) |
| False references | 0 |
| Incorrect claims of complete extraction | 0 |
| Projects with an unexpected extraction state | 5 |
| Unexpected sources | 0 |

All 49 recovered references contain the original requirement string and lack a structured name. The 23 missing strings come from attrs (9), PyJWT (7), Paramiko (4), HTTPX (2) and Flask-RESTful (1). All five report partial or failed extraction. The empty and mixed synthetic controls reported their expected states. Four additional projects are reserved for the final check. The [baseline report](baseline.txt) lists the missing strings and fields per project.

## Trial 1

**Decision: keep `43122caf`.** The existing Python requirement parser supplied
the correct name and constraint for every requirement string the baseline
recovered. Each project's original strings and extraction state were preserved.
The scorer recorded zero false references, incorrect complete claims and
unexpected sources on both splits and the controls.

| Split | Baseline structured recall | Trial structured recall | Structured references |
| --- | ---: | ---: | ---: |
| Development (16 projects) | 0.00% | 78.16% | 0 → 49 of 72 |
| Holdout (4 projects) | 0.00% | 66.67% | 0 → 9 of 13 |

Percentages average projects with at least one expected reference. The candidate
still missed 23 strings on development and four on holdout. All four holdout
misses came from the unrecognized Beautiful Soup setup.py. The mixed control
gained structured fields for its one literal and correctly reported partial
extraction. The empty control stayed empty and complete. The [trial report](trial-1.txt)
contains the development run and both holdout runs, including their controls.

## Trial 2

**Kept `7310f650`.** HTTPX and Flask-RESTful both declare optional packages
as single strings in `extras_require`. Reading that form recovered **3 of
the 23 missing declarations** on the development split. HTTPX gained `h2==3.*`
and `brotlicffi==1.*`. Flask-RESTful gained `sphinx`. Both projects now
correctly report complete extraction.

| Development metric | Trial 1 | Trial 2 |
| --- | ---: | ---: |
| Structured recall, averaged per project | 78.16% | 81.63% |
| Correct structured references | 49 of 72 | 52 of 72 |
| Projects with an unexpected extraction state | 5 | 3 |

Every previously recovered reference still matched. Both splits and the controls
had zero false references or incorrect claims of complete extraction. The four
projects used as the holdout in trial one produced identical reports in both
runs (9 of 13 references). The 20 remaining development misses are in attrs (9),
PyJWT (7), and Paramiko (4). See the [per-project results](trial-2.txt).

## Trial 3

**Kept `ec0c07bb`.** Reading explicit keywords in an inline built-in
`dict(...)` recovered all seven PyJWT declarations. The test extra uses
a previously assigned list, while the crypto and flake8 extras use inline
lists. PyJWT moved from failed to complete extraction.

| Development metric | Trial 2 | Trial 3 |
| --- | ---: | ---: |
| Structured recall, averaged per project | 81.63% | 88.78% |
| Correct structured references | 52 of 72 | 59 of 72 |
| Projects with an unexpected extraction state | 3 | 2 |

This recovered 7 of the 20 missing declarations. All 52 earlier references
still matched. The remaining 13 misses are in attrs (9) and Paramiko (4).
Both build their extras dictionaries across multiple statements.
The holdout and control reports matched trial two byte for byte. Both splits
and the controls recorded zero false references and zero incorrect claims
of complete extraction. See the [per-project results](trial-3.txt).

## Trial 4

**Kept `84aaedc1`.** attrs assembles new extra groups by concatenating earlier
groups and literal lists, then passes the dictionary to setup inside a
module-level `__main__` guard. Tracking those additions recovered **9 of the
13 missing declarations** and moved attrs from failed to complete extraction.

| Development metric | Trial 3 | Trial 4 |
| --- | ---: | ---: |
| Structured recall, averaged per project | 88.78% | 95.92% |
| Correct structured references | 59 of 72 | 68 of 72 |
| Projects with an unexpected extraction state | 2 | 1 |

All 59 previous references still matched. The remaining four misses belong to
Paramiko, which loops over its extras to build an aggregate list. The four
holdout projects produced identical reports in both runs (9 of 13 references),
as did the controls. Both splits and the controls had zero false references
and zero incorrect claims of complete extraction. See the [per-project results](trial-4.txt).

## Trial 5

**Kept `de7030ea`.** Paramiko extends a fresh list with each value in its
extras dictionary, then assigns that list to a new extra. The aggregate
contributes the same packages as the original groups. Recognizing this pattern
recovered `gssapi`, `invoke`, `pyasn1`, and `pywin32` with their constraints
and declared platform markers. Paramiko moved from partial to complete extraction.

| Development metric | Trial 4 | Trial 5 |
| --- | ---: | ---: |
| Structured recall, averaged per project | 95.92% | 100.00% |
| Correct structured references | 68 of 72 | 72 of 72 |
| Projects with an unexpected extraction state | 1 | 0 |

All 68 earlier references still matched. Both splits and the controls had zero
false references and zero incorrect claims of complete extraction. The holdout
and control reports matched trial four byte for byte. The holdout still has
four misses, all in Beautiful Soup (9 of 13 references recovered overall).
See the [per-project results](trial-5.txt).

## Reproduce

Run from the repository root with Python 3 and `packaging==24.0` installed in your Python environment. Preparation downloads the pinned PyPI source archives, verifies their SHA-256 digests, and caches just the verified top-level setup.py files. Each scan runs offline on an isolated copy of one file. The runner treats the Python files as data.

```sh
bench=docs/benchmarks/setup-py
work=$(mktemp -d)
go build -o "$work/deplens" ./cmd/deplens
python3 "$bench/experiment.py" prepare "$work/cache"
python3 "$bench/experiment.py" score "$work/cache" "$work/deplens" > "$work/result.txt"
```

Compare the output from baseline code `dcde92a6` with `baseline.txt` and
the output from candidate `43122caf` with the first run in `trial-1.txt`.

## Corpus and scoring

The [development cases](dev.json) and [holdout cases](holdout.json) pin the release, archive URL and digest, member path, and file digest. Labels were reviewed against the upstream source before scoring. These releases were chosen for different declaration patterns. Scores apply to this corpus.

- Count distinct literal requirement strings that flow into `install_requires` or `extras_require`, including values recoverable by inspecting local collections. Repeated declarations across extra groups count once. File reads and runtime values are unresolved when only setup.py is available. The [synthetic controls](controls.json) cover an explicitly empty list and a literal mixed with an environment lookup.
- A raw hit requires the expected detector, path and original requirement string. A structured hit also requires the PyPI package type, equivalent package name and equivalent native version constraint. Python's packaging library compares names and specifiers. The original string preserves extras and environment markers. The primary metric covers structured name and constraint only.
- Divide hits by expected references per project, then take the unweighted mean of projects with at least one expected reference. Zero-reference projects still contribute to every guardrail. Synthetic controls are reported separately.
- Unexpected requirements, extra duplicates and contradictory structured fields count as false references. Missing structured fields lose structured recall. A false complete occurs when a source claims complete extraction and misses a reviewed requirement string or has an unresolved declaration. Track state mismatches as well so suppressing a source or returning “failed” everywhere is visible.

## Run one trial

**First hypothesis:** using the existing Python requirement parser on the strings the setup.py detector already extracts will increase structured recall. Preserve the original strings, including those the parser cannot normalize.

1. Start from the baseline commit. Freeze the corpus, labels, scorer, rules used for evaluation, and build environment for this trial. Limit the attempt to 30 minutes and one detector change with focused tests.
2. Build the candidate and score the development split. Record the hypothesis, commit, scores, guardrail changes and keep/discard decision. Inspect per-project differences. Keep a candidate only if structured recall rises, previously recovered raw and structured references stay recovered, and it introduces no false references, false complete claims, state regressions or unexpected sources. Apply the same guardrails to the controls. Run `go test ./...`.
3. After choosing the candidate, compare both binaries on the reserved projects using `score "$work/cache" /path/to/binary --split holdout`. Require the same guardrails and no loss of structured recall there. Record the result once. If those examples inform further tuning, reserve fresh projects for the next final check.
