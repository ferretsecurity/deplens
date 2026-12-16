# Peer coverage research

Open the [one-page overview](overview.html) or the [detailed progress report](index.html) locally.

After each experiment, refresh and verify this report and its CSV files, then commit the checkpoint. Record the evaluated build ID in the report. Keep repository snapshots and raw scanner results out of Git.

## Research objective from experiment 134

Maximize verified coverage gained per hour while closing every confirmed source, named reference and package-version gap against Renovate, Checkov and Pulumi across the 11,100 pinned repositories and eight examples.

- Review opportunities across all categories every five experiments. Start with discovery across Gradle, Maven, Go modules, HTML, Homebrew and Dockerfiles. Revisit deferred work, including Kubernetes. No category has to finish before another starts.
- At each review, sample source, reference and version gaps separately in every open category. Draw at most one claim per repository for each category and metric, across up to 80 repositories. Use these samples to find recurring patterns. Verify candidate counts against the full inventory before assigning credit.
- Estimate each pattern from the original inventory and independent samples before implementation. Rank by estimated genuine gaps × confidence × log₂(1 + distinct repositories) ÷ estimated hours. Prefer general parser fixes. Break ties by category and pattern name.
- Aim for seven high-impact experiments, two medium ones and one long-tail experiment per ten. Target hundreds of gains for high impact, shared patterns for medium and rare cases for the long tail. After three consecutive gains below 50, explore another category.
- Measure net newly matched verified original facts on the same panel for both builds. Divide by elapsed research hours including discovery, implementation, verification and reporting. Track classification separately. Exclusions, aliases already covered and newly recognized historical matches earn no detector credit.
- Batch historical replays and report preparation where possible. Retain independent evidence, tests, vet, false-positive controls, offline behavior, runtime and memory checks, and a verified checkpoint after every experiment. Keep unavailable and unverified claims open and report them separately.

### How to measure pace

Report verified gains per hour for the last five experiments and for all experiments since #134. Divide the total net gains by the total research hours for each period. Include time spent on discarded experiments, count shared work once and subtract regressions. Use the original inventory to measure progress toward completion. A high score on the validation panel alone cannot establish completion.

### Reading version counts

The version metric follows the original peer claims. It includes package versions, toolchain selectors and API versions. For example, experiment 159 matched 1,407 Azure API versions declared in Bicep files. Those identify the API used by a resource.

A version counts once per repository and dependency identity. Of 339 Python versions verified in experiment 160, earlier builds already found 89 through GitHub Actions. Only the remaining 250 contribute to that experiment’s gain.
