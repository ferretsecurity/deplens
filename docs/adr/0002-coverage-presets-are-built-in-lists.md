# Coverage presets are built-in lists

A coverage preset turns off the detectors for the source formats that a target software composition analysis (SCA) tool can analyze.
We decided to build each preset into deplens as a fixed list of detector IDs, taken from dated research of the tool's documentation.
deplens does not ask the tool's vendor during a scan, so a scan needs no vendor requests, credentials, accounts, or runtime updates ([#136](https://github.com/ferretsecurity/deplens/issues/136)).

## Consequences

A list does not follow changes in the target SCA tool by itself.
It changes only when a maintainer repeats the research and updates the list.
The evidence is in `docs/research/`, or in the pinned tool versions on [Coverage presets](../coverage-presets.md).
