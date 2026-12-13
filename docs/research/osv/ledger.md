# OSV gain ledger through 5f01f217

The [ordered manifest](gains.tsv) extends the [`f30156da` ledger](ledger-f30156da.md)
with eight compiled-lock gains at `60557dfd` and four more at `f744b0e5`.
The four new PyPI versions span two repository pins and have explicit
links to the original range inputs. Both counts credit all four. The annotated constraints lock at `dae782b6`
adds six strict matches and five conservative matches. Plain pin lists
at `3c4567d8` add 23 to each count. Four manifest-confirmed Bifrost
links at `bfb3ce6f` and two ONNX Pixi selections at `321055e6` also
count in both sets. Tox at `60d265c6` adds Servo to both sets and Beam
to strict only because its test installation differs from Dataflow.
Poetry at `fe301493` adds three Flower pins to both sets and the
OpenMythos root torch pin to strict only. Pip hash handling at
`5f01f217` adds O3DE pluggy 1.6.0 to both sets.

| Set | Identities | Pins | Identity SHA-256 |
| --- | ---: | ---: | --- |
| Strict remainder | 13,245 | 1,429 | `4c62508fe911a3fa3dd42117e1768fde8c55cb272419ae23ec18b1c6798221a0` |
| Withheld | 47 | 18 | `57a2e763d1df0051c20ac5c4da03fd00c094f347d584b0eaad71eecb6857279e` |
| Conservative remainder | 13,292 | 1,437 | `8ca9299e9c64c82cad194cd8e64ede4ce24520cdd3f3c1dbd5c1f93155dd3fb0` |

## Evidence

The [withholding list](withhold.tsv) records each exact identity and its
audit label and reason. Its file SHA-256 is
`a3104018821536f05cffba85791105cd9f43fda1fd34e2aa2b7b4fa98b86e7aa`.
The conservative remainder includes three compiled-lock matches attributed
to other subprojects at the same repository pin, one RocketRide pin
whose annotation cites a different input, one Beam test pin,
one OpenMythos runtime pin, two baseline setup.py pins from Google Research
and Spinning Up with unverified project or environment links, 20 pnpm literal `0.0.0`
matches, and 19 pnpm matches for other versions.

The [pnpm archive follow-up](../osv-version-gaps.md#1519-utc--independent-archive-evidence-restores-17-conservative-credits)
at `2770eadc` confirmed 17 previously withheld identities. Twelve local
archives matched their pinned lock SHA-512 and the literal name and version
in `package/package.json`. Five other `xlsx@0.20.3` locks recorded the same
SHA-512 as the verified Formbricks archive. The replay used the saved
archive for those five comparisons. Five missing Bun fixture archives and
two SheetJS versions without a lock digest remain withheld. Comparing the
full six-field identities between replays confirmed that the conservative
remainder lost exactly those 17 identities and the strict remainder was
byte-identical.

| Path in the saved checkpoint | File SHA-256 |
| --- | --- |
| `compiled-lock/strict-intersection.jsonl` | `b54500857aee3932182124e4692462250dc84ad8fd7b5e1ef6f6c31a36f061d1` |
| `compiled-lock/gained.jsonl` | `ec3a6ffdec95ec847f89d5c2a81f04bea189985a5d0bf77516c9c819e462f7fe` |
| `pnpm-zero/classifications.jsonl` | `ff6c63f7817e0574f7d92a81ebd429e4adcc4aceefd4cd88660d54a17cab4100` |
| `pnpm-manifest/classifications.jsonl` | `69dd60a67ce25b5951b17cd65fcb645f05012bd7790e05411d6a7600948c7c80` |
| `pnpm-local-proof/classifications.jsonl` | `4df21af0cb3e4bae9c94e401aed10b09842502534db81414bdf5ee6bb2ed411a` |
| `pnpm-local-proof/shared-digest.jsonl` | `fb27a9e4d174a90c0b398ee2de1b9b747844cebc6f96607fd05c210cf96ec4b0` |
| `pnpm-release-proof/restorations.tsv` | `64b7d5145031a2438bf0d9aab06ece30b3e62bfd97398ae518d6a34815a13cf4` |
| `trees3-current/gained.jsonl` and `trees3-current/strict-intersection.jsonl` | `879f1c28277d35c42861e1342ad5605bc31592dab45a2d535f630dd261cb8de5` |

## Offline replay

From the repository root, run with Python 3.11 or later and the saved
checkpoint at the path below.

```sh
checkpoint="$HOME/.local/share/deplens/osv-5ce84b9f"
out=$(mktemp -d)
python3 -B docs/research/osv/ledger.py \
  --gap "$checkpoint/freeze/historical-gap.jsonl.gz" \
  --manifest docs/research/osv/gains.tsv --gain-root "$checkpoint" \
  --withhold docs/research/osv/withhold.tsv --output "$out"
cat "$out/ledger.json"
```

The ledger verifies the frozen gap hash and each manifest gain hash and
count. It rejects duplicate withholding rows and identities outside the
strict credits. With `--withhold`, the report adds `withheld` and
`conservative_remaining`, and the CLI writes
`conservative-remaining.jsonl.gz` alongside `remaining.jsonl.gz`.
Both gzip files contain the full frozen rows in identity order. The
reported identity hashes cover only the six identity fields. Omit
`--withhold` for the strict-only report and remainder.

The saved archive proof can also be replayed with PyYAML, GNU coreutils,
and Linux `unshare`.

```sh
(cd "$checkpoint/pnpm-local-proof" && ./verify.sh)
```
