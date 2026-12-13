#!/usr/bin/env python3
"""Subtract ordered, named JSONL[.gz] gain files from the frozen OSV gap.

Pass each gain file as NAME=PATH in credit order. The ledger reports each
gain as a percentage of the gap immediately before that step. Identity
hashes cover the sorted six-field records as compact JSONL.
"""

import argparse
from collections import Counter
import gzip
import hashlib
import json
from pathlib import Path


FIELDS = ("host", "repo", "commit", "ecosystem", "name", "version")
GAP_SHA256 = "a84d7c714ebf4e88e99e2243f79629ad4b981616ef84021c8cdc488c50d2a0d8"


def encoded(row):
    return (json.dumps(row, sort_keys=True, separators=(",", ":")) + "\n").encode()


def identities(path, data):
    if path.suffix == ".gz":
        data = gzip.decompress(data)
    for number, line in enumerate(data.splitlines(), 1):
        try:
            row = json.loads(line)
            key = tuple(row[field] for field in FIELDS)
            if any(not isinstance(value, str) or not value for value in key):
                raise ValueError("identity fields must be nonempty strings")
        except (ValueError, KeyError, TypeError) as exc:
            raise ValueError(f"{path}:{number}: {exc}") from exc
        yield number, key, row


def stats(keys):
    digest = hashlib.sha256()
    for key in sorted(keys):
        digest.update(encoded(dict(zip(FIELDS, key, strict=True))))
    return {
        "identities": len(keys),
        "pins": len({key[:3] for key in keys}),
        "ecosystems": dict(sorted(Counter(key[3] for key in keys).items())),
        "identity_sha256": digest.hexdigest(),
    }


def build(gap_path, steps, output):
    gap_bytes = gap_path.read_bytes()
    if hashlib.sha256(gap_bytes).hexdigest() != GAP_SHA256:
        raise ValueError(f"{gap_path}: historical gap SHA-256 mismatch")
    gap = {}
    for number, key, row in identities(gap_path, gap_bytes):
        if key in gap:
            raise ValueError(f"{gap_path}:{number}: duplicate historical identity {key!r}")
        gap[key] = row

    remaining = set(gap)
    credited = {}
    initial = stats(remaining)
    report = {"historical_gap_sha256": GAP_SHA256, "historical_gap": initial, "steps": []}
    before = initial
    for name, path in steps:
        data = path.read_bytes()
        gains = set()
        for number, key, _ in identities(path, data):
            # The verified gap defines canonical identities, including repo and package casing.
            if key not in gap:
                raise ValueError(f"{path}:{number}: identity absent from the frozen gap {key!r}")
            if key in credited:
                raise ValueError(f"{path}:{number}: identity already credited to {credited[key]!r} {key!r}")
            gains.add(key)
            credited[key] = name
        remaining.difference_update(gains)
        after = stats(remaining)
        report["steps"].append({
            "name": name,
            "path": str(path),
            "file_sha256": hashlib.sha256(data).hexdigest(),
            "gained": stats(gains),
            "remaining_before": before["identities"],
            "remaining_after": after,
            "gained_pct": round(100 * len(gains) / before["identities"], 6) if before["identities"] else 0,
        })
        before = after

    output.mkdir(parents=True, exist_ok=True)
    with (output / "remaining.jsonl.gz").open("wb") as stream:
        with gzip.GzipFile(filename="", fileobj=stream, mode="wb", mtime=0) as compressed:
            for key in sorted(remaining):
                compressed.write(encoded(gap[key]))
    report["credited"] = stats(credited)
    report["remaining"] = before
    return report


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--gap", type=Path, required=True, help="frozen historical-gap.jsonl.gz")
    parser.add_argument("--output", type=Path, required=True, help="directory for remaining.jsonl.gz and ledger.json")
    parser.add_argument("gain", nargs="+", metavar="NAME=PATH")
    args = parser.parse_args()
    steps = {}
    for item in args.gain:
        name, _, path = item.partition("=")
        if not name or not path or name in steps:
            parser.error(f"expected a unique NAME=PATH, got {item!r}")
        steps[name] = Path(path)
    try:
        report = build(args.gap, steps.items(), args.output)
        (args.output / "ledger.json").write_text(json.dumps(report, indent=2) + "\n", encoding="utf-8")
    except (OSError, EOFError, ValueError) as exc:
        parser.exit(2, f"ledger: {exc}\n")


if __name__ == "__main__":
    main()
