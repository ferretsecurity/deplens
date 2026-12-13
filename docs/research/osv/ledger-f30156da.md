# OSV gain ledger through `f30156da`

The [ordered manifest](gains-f30156da.tsv) pins each step's Git commit,
relative gain file, SHA-256 and expected identity count. The first step
credits five identities already covered at branch base `eaacb696`. The
GitLab recovery step adds one later-verified npm alias identity at
`aaec615c`. Each percentage uses the remaining gap immediately before
that step.

From the repository root, run with Python 3.11 or later and the durable
checkpoint under `~/.local/share/deplens/osv-5ce84b9f`. Set `checkpoint` to
its new location if moved. The ledger reads the frozen gap and gain files
from that directory and writes the report and remainder to `out`.

```sh
checkpoint="$HOME/.local/share/deplens/osv-5ce84b9f"
out=$(mktemp -d)
python3 -B docs/research/osv/ledger.py \
  --gap "$checkpoint/freeze/historical-gap.jsonl.gz" \
  --manifest docs/research/osv/gains-f30156da.tsv \
  --gain-root "$checkpoint" --output "$out"
```

All nine frozen checksums match the [tracked checksums](frozen.sha256).
The 21 gain files passed their checksum and identity count checks. The
frozen gap starts at 18,401 identities across 1,665 pins. The ledger
credits 5,102 identities across 309 pins and leaves 13,299 across 1,431
pins. Identity hashes cover the sorted six-field records.

| Set | Identity SHA-256 |
| --- | --- |
| Frozen gap | `dcaa7318b95d4d0bbad32d033fb39495506b8c4d6944ea4a3be977ef62dfe52a` |
| Credited | `c8218568f9dc839fb6eb372313388cf69def92f7b0bf3c56d8ae740bff5a2ba9` |
| Remaining | `505cf4a9935bd88dcfdd9bf40a676ac97c5c5a8ec10a8a438119532312d210b9` |

| Commit | Credit | Before | Gained | Remaining | Step gain |
| --- | --- | ---: | ---: | ---: | ---: |
| `eaacb696` | baseline | 18,401 | 5 | 18,396 | 0.027172% |
| `5ec5172d` | gradle | 18,396 | 1,853 | 16,543 | 10.072842% |
| `99b22610` | bun | 16,543 | 156 | 16,387 | 0.942997% |
| `0928bf18` | yarn | 16,387 | 308 | 16,079 | 1.879539% |
| `8eb37f26` | pnpm | 16,079 | 2,052 | 14,027 | 12.761988% |
| `13113e58` | nuget | 14,027 | 80 | 13,947 | 0.570329% |
| `6b2e7039` | marker | 13,947 | 2 | 13,945 | 0.014340% |
| `57a044fa` | ruby | 13,945 | 128 | 13,817 | 0.917892% |
| `ced3faf1` | stack | 13,817 | 9 | 13,808 | 0.065137% |
| `0aa54952` | meteor | 13,808 | 19 | 13,789 | 0.137601% |
| `70c8b75d` | npm-alias | 13,789 | 6 | 13,783 | 0.043513% |
| `12ead90f` | filename-guard | 13,783 | 14 | 13,769 | 0.101574% |
| `f094fcfd` | maven-empty-property | 13,769 | 1 | 13,768 | 0.007263% |
| `aaec615c` | gitlab-recovery | 13,768 | 1 | 13,767 | 0.007263% |
| `ed4dbbd6` | deps | 13,767 | 98 | 13,669 | 0.711847% |
| `7399f5c7` | poetry | 13,669 | 11 | 13,658 | 0.080474% |
| `361daba0` | uv | 13,658 | 17 | 13,641 | 0.124469% |
| `cb8d2974` | pnpm-non-registry | 13,641 | 151 | 13,490 | 1.106957% |
| `4803b59b` | yarn-alias | 13,490 | 184 | 13,306 | 1.363973% |
| `b542fb7a` | maven-entities | 13,306 | 5 | 13,301 | 0.037577% |
| `f30156da` | yarn-headerless | 13,301 | 2 | 13,299 | 0.015036% |
