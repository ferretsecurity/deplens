#!/usr/bin/env python3
"""Subtract ordered, named JSONL[.gz] gain files from the frozen OSV gap.

Pass gain files as NAME=PATH in credit order or use an ordered TSV manifest.
The ledger reports each gain as a percentage of the gap immediately before
that step. Identity hashes cover the sorted six-field records as compact JSONL.
"""

import argparse
from collections import Counter
from dataclasses import dataclass
import gzip
import hashlib
import json
from pathlib import Path
import re


FIELDS = ("host", "repo", "commit", "ecosystem", "name", "version")
GAP_SHA256 = "a84d7c714ebf4e88e99e2243f79629ad4b981616ef84021c8cdc488c50d2a0d8"


@dataclass(frozen=True)
class Gain:
    name: str
    path: Path
    commit: str | None = None
    sha256: str | None = None
    count: int | None = None


def manifest_steps(path):
    lines = path.read_text(encoding="utf-8").splitlines()
    if not lines or lines[0] != "commit\tlabel\tpath\tsha256\tcount":
        raise ValueError(f"{path}: expected TSV header commit, label, path, sha256, count")
    steps = []
    names = set()
    paths = set()
    for number, line in enumerate(lines[1:], 2):
        columns = line.split("\t")
        location = f"{path}:{number}"
        if len(columns) != 5:
            raise ValueError(f"{location}: expected five TSV fields")
        commit, name, filename, digest, count = columns
        gain_path = Path(filename)
        if not name or name in names:
            raise ValueError(f"{location}: expected a unique gain label, got {name!r}")
        if not gain_path.parts or gain_path.is_absolute() or ".." in gain_path.parts or gain_path in paths:
            raise ValueError(f"{location}: expected a unique relative gain path, got {filename!r}")
        if not re.fullmatch(r"[0-9a-f]{40}", commit) or not re.fullmatch(r"[0-9a-f]{64}", digest):
            raise ValueError(f"{location}: expected a Git commit and SHA-256 in lowercase hex")
        if not re.fullmatch(r"[0-9]+", count):
            raise ValueError(f"{location}: expected a nonnegative identity count")
        steps.append(Gain(name, gain_path, commit, digest, int(count)))
        names.add(name)
        paths.add(gain_path)
    if not steps:
        raise ValueError(f"{path}: expected at least one gain step")
    return steps


def withheld_identities(path, credited):
    lines = path.read_text(encoding="utf-8").splitlines()
    header = (*FIELDS, "evidence", "reason")
    if not lines or tuple(lines[0].split("\t")) != header:
        raise ValueError(f"{path}: expected TSV header {', '.join(header)}")
    withheld = set()
    for number, line in enumerate(lines[1:], 2):
        columns = line.split("\t")
        location = f"{path}:{number}"
        if len(columns) != len(header) or not all(columns):
            raise ValueError(f"{location}: expected eight nonempty TSV fields")
        key = tuple(columns[:len(FIELDS)])
        if key in withheld:
            raise ValueError(f"{location}: duplicate withheld identity {key!r}")
        if key not in credited:
            raise ValueError(f"{location}: withheld identity was not credited {key!r}")
        withheld.add(key)
    return withheld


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


def write_remaining(path, gap, keys):
    with path.open("wb") as stream:
        with gzip.GzipFile(filename="", fileobj=stream, mode="wb", mtime=0) as compressed:
            for key in sorted(keys):
                compressed.write(encoded(gap[key]))


def build(gap_path, steps, output, gain_root=Path(), *, withhold=None):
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
    for step in steps:
        path = gain_root / step.path
        data = path.read_bytes()
        digest = hashlib.sha256(data).hexdigest()
        if step.sha256 is not None and digest != step.sha256:
            raise ValueError(f"{path}: gain SHA-256 mismatch")
        gains = set()
        for number, key, _ in identities(path, data):
            # The verified gap defines canonical identities, including repo and package casing.
            if key not in gap:
                raise ValueError(f"{path}:{number}: identity absent from the frozen gap {key!r}")
            if key in credited:
                raise ValueError(f"{path}:{number}: identity already credited to {credited[key]!r} {key!r}")
            gains.add(key)
            credited[key] = step.name
        if step.count is not None and len(gains) != step.count:
            raise ValueError(f"{path}: expected {step.count} gain identities, found {len(gains)}")
        remaining.difference_update(gains)
        after = stats(remaining)
        result = {
            "name": step.name,
            "path": str(step.path),
            "file_sha256": digest,
            "gained": stats(gains),
            "remaining_before": before["identities"],
            "remaining_after": after,
            "gained_pct": round(100 * len(gains) / before["identities"], 6) if before["identities"] else 0,
        }
        if step.commit is not None:
            result["commit"] = step.commit
        report["steps"].append(result)
        before = after

    withheld = withheld_identities(withhold, credited) if withhold is not None else None
    output.mkdir(parents=True, exist_ok=True)
    write_remaining(output / "remaining.jsonl.gz", gap, remaining)
    report["credited"] = stats(credited)
    report["remaining"] = before
    if withheld is not None:
        conservative = remaining | withheld
        report["withheld"] = stats(withheld)
        report["conservative_remaining"] = stats(conservative)
        write_remaining(output / "conservative-remaining.jsonl.gz", gap, conservative)
    return report


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--gap", type=Path, required=True, help="frozen historical-gap.jsonl.gz")
    parser.add_argument("--output", type=Path, required=True, help="directory for remaining.jsonl.gz and ledger.json")
    parser.add_argument("--manifest", type=Path, help="ordered TSV gain manifest")
    parser.add_argument("--gain-root", type=Path, help="base for manifest paths (defaults to the manifest directory)")
    parser.add_argument("--withhold", type=Path, help="TSV of strict credits to restore to the conservative remainder")
    parser.add_argument("gain", nargs="*", metavar="NAME=PATH")
    args = parser.parse_args()
    if bool(args.manifest) == bool(args.gain):
        parser.error("pass --manifest or one or more NAME=PATH gains")
    if args.gain_root is not None and args.manifest is None:
        parser.error("--gain-root requires --manifest")
    try:
        if args.manifest is not None:
            steps = manifest_steps(args.manifest)
            gain_root = args.gain_root or args.manifest.parent
        else:
            steps = {}
            for item in args.gain:
                name, _, path = item.partition("=")
                if not name or not path or name in steps:
                    parser.error(f"expected a unique NAME=PATH, got {item!r}")
                steps[name] = Gain(name, Path(path))
            steps = steps.values()
            gain_root = Path()
        report = build(args.gap, steps, args.output, gain_root, withhold=args.withhold)
        (args.output / "ledger.json").write_text(json.dumps(report, indent=2) + "\n", encoding="utf-8")
    except (OSError, EOFError, ValueError) as exc:
        parser.exit(2, f"ledger: {exc}\n")


if __name__ == "__main__":
    main()
