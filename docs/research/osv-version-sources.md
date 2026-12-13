# Where the 13,330 unmatched versions came from

The 15:26 UTC checkpoint counted 13,330 unmatched package versions under
the conservative policy. An identity includes the repository and commit,
so the same package version can count at several pins. The [experiment
log](osv-version-gaps.tsv) records each change. The [latest breakdown](osv/residual-d958facf.json)
has 13,292 remaining. The three largest groups explain 99.05% of the
earlier count.

| Primary explanation | At 13,330 | Latest |
| --- | ---: | ---: |
| Range endpoints | 9,728 | 9,700 |
| Already represented under another name, field or spelling | 2,178 | 2,175 |
| Own projects, workspace entries or project references | 1,298 | 1,298 |
| Strict matches withheld for lack of corroboration | 49 | 47 |
| Malformed scanner tokens or legacy syntax | 43 | 42 |
| Non-package records | 20 | 20 |
| Linked manifest and lock versions disagree | 8 | 8 |
| Extraction leads | 6 | 2 |
| **Total** | **13,330** | **13,292** |

The earlier column uses the [13,258 strict classification](osv/residual-946d9a91.json)
with the 23 intervening plain-list gains added back. All 23 had range
witnesses in the earlier classification. The 49 holds at 3e8bce1b add
45 npm and four PyPI identities. Subsequent changes recovered 36 strict
matches and reduced net holds by two.

| Ecosystem | At 13,330 | Latest |
| --- | ---: | ---: |
| PyPI | 11,209 | 11,181 |
| Swift | 1,964 | 1,964 |
| npm | 95 | 85 |
| Maven | 26 | 26 |
| NuGet | 22 | 22 |
| Hex | 11 | 11 |
| Go | 3 | 3 |

## Examples from the pinned files

### A lower bound leaves the selected release open

[DeepTutor core requirements](https://github.com/HKUDS/DeepTutor/blob/a3bbcc70b34bd19d603fd1c702cc40c5936105a7/requirements/core.txt#L6)

```text
aiohttp>=3.9.4
```

The comparison asks for 3.9.4. The declaration permits newer versions.
DepLens keeps the comparison. The latest range group contains 9,674
Python requirements and 26 Maven ranges. A Maven range such as
`[1.6.0, 2.0.0)` includes 1.6.0 and excludes 2.0.0.

### Swift uses two names for the same selection

[LocalSend Package.resolved](https://github.com/localsend/localsend/blob/08e193304b16607e2c395e25a4bd2cda37966cff/app/macos/Runner.xcodeproj/project.xcworkspace/xcshareddata/swiftpm/Package.resolved), selected fields

```json
{
  "identity": "dockprogress",
  "location": "https://github.com/sindresorhus/DockProgress",
  "state": { "version": "4.3.1" }
}
```

The scorer expects `github.com/sindresorhus/dockprogress`. DepLens reports
`dockprogress`, the source URL and 4.3.1 separately. All 1,964 Swift
identities have this explanation.

### A Python pin with whitespace

[PythonRobotics requirements](https://github.com/AtsushiSakai/PythonRobotics/blob/ef64608ceb0012f2a0b3d532fddc80243e807cfa/requirements/requirements.txt#L4)

```text
cvxpy == 1.9.3
```

The declaration pins 1.9.3. DepLens parses the equality, but the frozen
scorer misses the space after the operator. This accounts for 180 current
identities. The other 31 already-represented cases involve aliases,
replacement fields, runtime locators or trimmed names.

### The lock includes the project itself

[Instructor uv.lock](https://github.com/567-labs/instructor/blob/b01fff4e01ecab2bdcea6ad24e795bc3f549b89d/uv.lock#L2087)

```toml
[[package]]
name = "instructor"
version = "1.18.0"
source = { editable = "." }
```

This is the checkout itself. No other package in this lock depends on
that entry. The project group includes 1,282 uv entries and 16 NuGet
project records.

### The exact pin comes from another environment

[Spinning Up docs](https://github.com/openai/spinningup/blob/038665d62d569055401d91856abb287263096178/docs/docs_requirements.txt#L1)
declare `cloudpickle~=1.2.1`. Its [root package](https://github.com/openai/spinningup/blob/038665d62d569055401d91856abb287263096178/setup.py#L17)
pins `cloudpickle==1.2.1`. The docs recipe leaves the root installation
unverified. This counts as a strict match only. The [47 current holds](osv/withhold.tsv)
cover 39 pnpm identities and eight Python declarations.

### Two remaining extraction leads

[MetaGPT requirements](https://github.com/FoundationAgents/MetaGPT/blob/11cdf466d042aece04fc6cfd13b28e1a70341b1f/requirements.txt#L74)
declare `pylint~=3.0.3`. Its [setup.py test extra](https://github.com/FoundationAgents/MetaGPT/blob/11cdf466d042aece04fc6cfd13b28e1a70341b1f/setup.py#L65)
contains this exact entry.

```python
"pylint==3.0.3",
```

The extras mapping also uses computed values. Trials that extracted the
literal could report stale dependencies after the mapping changed.
GitHub Docs has the other lead. The npm lock names the install
`apache-arrow`, while the [vendored manifest](https://github.com/github/docs/blob/65078419f0c9041fbb2540a2d561b490af7d558c/src/search/vendor/apache-arrow-stub/package.json)
names `apache-arrow-stub@0.0.0`. The default scan excludes that directory.
