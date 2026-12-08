#!/usr/bin/env python3
"""Measure literal ref and comment label coverage on pinned GitHub workflow lines.

Usage: python3 scripts/verify-actions-version-comments.py /path/to/deplens
Only this script downloads files. Each selected line is a benchmark case.
"""
import argparse
import json
from pathlib import Path
import subprocess
import tempfile
from urllib.request import urlopen

# The source lines set the expected values. None of these version labels
# have been verified against Git tags.
CASES = [
    ("huggingface/open-r1", "5b6ff22b3fb7aa069c54866e517f39dfc3160e09",
     "tests.yml", [19, 21]),
    ("affaan-m/ECC", "4adeee6732a12d1540f49a4d50a38ce8c97f9a53",
     "generator-generic-ossf-slsa3-publish.yml", [96]),
    ("astral-sh/uv", "03d0f8f8fec327067e9295136b3308018d76faee",
     "ci.yml", [29, 49, 145]),
]


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binary", type=Path)
    args = parser.parse_args()
    total = refs = labels = 0
    for repo, commit, file, lines in CASES:
        path = ".github/workflows/" + file
        with urlopen(f"https://raw.githubusercontent.com/{repo}/{commit}/{path}", timeout=60) as response:
            content = response.read()
        with tempfile.TemporaryDirectory() as tmp:
            workflow = Path(tmp) / path
            workflow.parent.mkdir(parents=True)
            workflow.write_bytes(content)
            output = subprocess.check_output([args.binary.resolve(), "--json", tmp])
        source = next(s for s in json.loads(output)["sources"] if s["path"] == path)
        for line in lines:
            raw, comment = content.decode().splitlines()[line - 1].split("uses: ", 1)[1].split("#", 1)
            raw = raw.strip()
            sha = raw.rsplit("@", 1)[1]
            deps = [d for d in source["dependencies"] if d["raw"] == raw
                    and d["version_constraint"] == sha and d["attributes"]["source_ref"] == sha]
            total += 1
            refs += bool(deps)
            labels += any(d["attributes"].get("version_comment") == comment.strip() for d in deps)
    print(f"Literal refs: {refs}/{total}. Source comment labels: {labels}/{total}.")
    return 0 if refs == labels == total else 1


if __name__ == "__main__":
    raise SystemExit(main())
