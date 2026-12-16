# Peer coverage research

Open the [one-page overview](overview.html) or the [detailed progress report](index.html) locally.

## Research v3 from experiment 228

Close every verified dependency source, named reference and package-version gap against Renovate, Checkov and Pulumi across all 11,100 pinned repositories and eight examples. Aim for **1,000–2,000 net verified gains per research hour** initially. This target helps guide selection. Completion requires checking the entire original inventory, including rare cases and earlier exclusions.

### Discovery

Group every unresolved record by file format, declaration syntax, observed parser failures, version expressions, variable or property resolution, package identity and workspace or cross-file relationships. Keep unknown causes explicit. Use samples to check hypotheses. Search across categories for shared causes, even when the previous category still has open records.

Aim to keep at least 20 independently checked batches ranked by expected gains. Only batches with evidence for their estimates count toward the queue thresholds. For example, seven estimated batches and 1,668 unverified leads still trigger more discovery. Continue checking leads alongside implementation of the highest-ranked batch.

Keep discovery volume separate from estimated gains. A large group can contain aliases, peer errors or records that earlier builds already covered. Verify pinned declarations against the original peer results before estimating a batch. Record confidence, total expected hours, repository count, the largest repository’s share and the potential outside it.

### Implementation

Treat one coherent batch of related fixes as one experiment. Prefer shared parser fixes. Rank by expected verified gains, then confidence-adjusted gains per hour and repository breadth.

| Expected verified gains | Action |
|---|---|
| 500 or more | Give immediate priority |
| 200–499 | Give high priority |
| 50–199 | Combine related improvements |
| Under 50 | Bundle with related work or defer until larger opportunities are exhausted |

### Validation

Start with targeted tests and affected repositories. Reuse historical results only when the build, inputs, sibling context and scoring rules are equivalent. Rescore retained builds and compare before and after on the same panel. Run full regression checks, Go tests and vet for every accepted batch. Preserve offline CLI behavior, track false positives, scan time and peak memory, and keep unavailable or unverified records open and separately reported.

Generate and verify the reports and CSV files once per accepted batch. Record the evaluated build ID and show commit times in Amsterdam local time. Commit and push each checkpoint to the research branch. Keep repository snapshots and raw scanner results out of Git.

### Measuring pace and correcting course

Track both rates over the last five experiments and cumulatively since #134. Divide each total by elapsed research hours, including discovery, implementation, verification, reporting and discarded work. Count shared time once.

- **Detector coverage velocity** measures new verified matches minus regressions. Exclusions, aliases and newly recognized historical matches earn no detector credit.
- **Inventory resolution velocity** measures unique original differences conclusively classified as genuine, already covered, false positives or unsupported by design.

| Condition | Response |
|---|---|
| Five-experiment detector pace below 500 gains/hour | Run dedicated discovery across the full remaining inventory |
| Three consecutive experiments below 50 gains each | Suspend small standalone experiments |
| Fewer than 10 batches with evidence for their estimates | Replenish the queue toward 20 |
| No verified opportunity of 200 or more | Investigate shared parser architecture and normalization |

### Reading version counts

The version metric follows the original peer claims. It includes package versions, toolchain selectors and API versions. For example, experiment 159 matched 1,407 Azure API versions declared in Bicep files. Those identify the API used by a resource.

A version counts once per repository and dependency identity. Of 339 Python versions verified in experiment 160, earlier builds already found 89 through GitHub Actions. Only the remaining 250 contribute to that experiment’s gain.
