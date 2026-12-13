#!/usr/bin/env python3
"""Acquire exact setup.py sources for historical baseline replay and score them offline."""

import argparse
from collections import Counter, defaultdict
from concurrent.futures import ThreadPoolExecutor, as_completed
import gzip
import json
from pathlib import Path
import subprocess
import sys
from types import SimpleNamespace
from urllib.error import HTTPError

sys.dont_write_bytecode = True
sys.path.insert(0, str(Path.cwd() / "docs/research/osv"))
import base
import freeze
import replay

OUT = Path(__file__).resolve().parent
WORK = OUT.parent
BENCH = replay.BENCH
FREEZE = WORK / "freeze"
LOCAL = WORK / "base"
CACHE = OUT / "cache"


def read(path):
    return json.loads(path.read_bytes())


def save(path, data):
    replay.write_file(path, replay.encoded(data) + b"\n")


def verify(path, expected):
    actual = replay.file_digest(path)
    if actual != expected:
        raise ValueError(f"{path}: hash {actual} differs from {expected}")


def pin(row):
    return row["host"], row["repo"], row["sha"]


def load_inputs():
    raw_inputs = {
        replay.identify(row, replay.PIN_FIELDS): row["historical_deplens"]
        for row in replay.jsonl(FREEZE / "raw-inputs.jsonl.gz")
    }
    cohort = {pin(row): row for row in replay.jsonl(LOCAL / "cohort.jsonl.gz")}
    if len(cohort) != 11000 or cohort.keys() != raw_inputs.keys():
        raise ValueError("the local and frozen cohorts differ")
    final_dir = LOCAL / "final"
    final = {pin(row): row for row in replay.jsonl(final_dir / "cohort.jsonl.gz")}
    if cohort.keys() != final.keys() or not (final_dir / "summary.json").is_file():
        raise ValueError("the scanner-hint cohort is incomplete")
    for key, row in cohort.items():
        newer = final[key]
        if (row["historical_setup"] != newer["historical_setup"]
                or row["historical_versions"] != newer["historical_versions"]
                or set(newer["scanner_setup_hints"]) != {"osv", "syft"}
                or not set(row["cached_setup"]) <= set(newer["cached_setup"])):
            raise ValueError(f"the local runs disagree for {key}")
    return raw_inputs, final


def selection(raw_inputs, cohort):
    target = set()
    target_setup = defaultdict(set)
    for row in replay.jsonl(FREEZE / "historical-gap.jsonl.gz"):
        identity = replay.identify(row)
        target.add(identity)
        target_setup[identity[:3]].update(
            path for path in replay.evidence_paths(row) if path.rsplit("/", 1)[-1] == "setup.py"
        )
    pypi_pins = {identity[:3] for identity in target if identity[3] == "pypi"}
    for key, row in cohort.items():
        reasons = defaultdict(set)
        for label, paths in [
            ("historical", row["historical_setup"]),
            ("cached", row["cached_setup"]),
            ("frozen_target", target_setup.get(key, ())),
            *row["scanner_setup_hints"].items(),
        ]:
            for path in paths:
                reasons[replay.relative_path(path)].add(label)
        if key in pypi_pins and not row["origin"] and "setup.py" not in reasons:
            reasons["setup.py"].add("pypi_gap_root_probe")
        dest = LOCAL / "final/replay" / Path(raw_inputs[key]["path"]).parent.name
        provenance_path = dest / "source-provenance.json"
        provenance = read(provenance_path) if provenance_path.is_file() else {}
        if set(provenance) != set(row["cached_setup"]):
            raise ValueError(f"{key}: local provenance and cohort paths differ")
        for path, labels in sorted(reasons.items()):
            fields = replay.record(key, replay.PIN_FIELDS, path=path, reasons=sorted(labels))
            yield key, path, fields, dest, provenance.get(path)


def acquire(args, task):
    key, path, fields, dest, local = task
    fields["url"] = url = replay.raw_url(key, path)
    try:
        if replay.cache_key(CACHE, key, path).is_file():
            meta, _ = replay.load_cached(CACHE, key, path)
            return dict(meta, **fields)
        if local:
            source = dest / "src" / path
            verify(source, local["sha256"])
            data = replay.local_file(dest / "src", path)
            provenance = {"method": "local-baseline", "source": str(source), "origin": local["location"]}
        elif replay.cache_key(WORK / "replay", key, path).is_file():
            meta, data = replay.load_cached(WORK / "replay", key, path)
            provenance = {"method": "prior-replay-cache", "origin": meta}
        else:
            data, provenance = replay.get_source(args, args.bench_cache, key, path, url)
        if data is None or b"\0" in data or data.lstrip().lower().startswith(
            (b"<!doctype html", b"<html", b"version https://git-lfs.github.com/spec/")
        ):
            raise ValueError("response is not regular Python source text")
        blob = replay.digest(data)
        meta = dict(fields, **provenance, sha256=blob, bytes=len(data))
        replay.write_file(CACHE / "blobs" / blob, data, immutable=True)
        replay.write_file(replay.cache_key(CACHE, key, path), replay.encoded(meta) + b"\n", immutable=True)
        cached, _ = replay.load_cached(CACHE, key, path)
        if cached["sha256"] != blob:
            raise ValueError("conflicting source bytes")
        return cached
    except HTTPError as exc:
        return dict(fields, error=str(exc), http_status=exc.code)
    except (OSError, ValueError, subprocess.SubprocessError) as exc:
        return dict(fields, error=f"{type(exc).__name__}: {exc}")


def prepare(workers):
    args = SimpleNamespace(cache=CACHE, source_root=[], ghq_root=Path.home() / "ghq",
                           bench=BENCH, bench_cache=replay.bench_sources(BENCH),
                           offline=False, retries=1)
    raw_inputs, cohort = load_inputs()
    tasks = list(selection(raw_inputs, cohort))
    path = OUT / "acquisition.jsonl"
    counts = Counter()
    with ThreadPoolExecutor(max_workers=workers) as pool, path.open("w") as stream:
        futures = [pool.submit(acquire, args, task) for task in tasks]
        for index, future in enumerate(as_completed(futures), 1):
            row = future.result()
            stream.write(json.dumps(row, sort_keys=True) + "\n")
            counts[str(row.get("method") or row.get("http_status") or row["error"])] += 1
            if index % 200 == 0:
                print(index, dict(counts), flush=True)
    save(OUT / "acquisition-summary.json", {"tasks": len(tasks), "results": dict(counts)})
    print(dict(counts), flush=True)


def cli(binary, source):
    command = [binary, "--json", str(source)]
    process = subprocess.run(command, cwd=source, env={"PATH": "", "GOMAXPROCS": "2"},
                             check=True, timeout=120, capture_output=True)
    return command, process.stdout


def setup_records(inventory):
    records = defaultdict(list)
    for source in inventory["sources"] or []:
        if base.setup(source["path"]):
            records[source["path"]].append(source)
    return {path: sorted(items, key=replay.encoded) for path, items in records.items()}


def score_pin(key, sources, original, row, binaries):
    historical_source = BENCH / original["path"]
    verify(historical_source, original["sha256"])
    with gzip.open(historical_source, "rt") as stream:
        historical = json.load(stream)
    historical_versions = base.versions("deplens", historical)
    if len(historical_versions) != row["historical_versions"]:
        raise ValueError(f"{key}: historical inventory score mismatch")
    historical_setups = setup_records(historical)
    if set(historical_setups) != set(row["historical_setup"]):
        raise ValueError(f"{key}: historical setup file list mismatch")

    dest = OUT / "replay" / historical_source.parent.name
    root = dest / "src"
    found = set()
    for item in sources:
        rel = item["path"]
        meta, data = replay.load_cached(CACHE, key, rel)
        if meta["sha256"] != item["sha256"]:
            raise ValueError(f"{key} {rel}: source manifest hash mismatch")
        if not base.setup(rel):
            raise ValueError(f"{key} {rel}: unexpected setup path")
        replay.write_file(root / rel, data)
        found.add(rel)
    if {str(path.relative_to(root)) for path in root.rglob("*") if path.is_file()} != found:
        raise ValueError(f"{root}: source directory contains stale files")
    commands, results = {}, {}
    for label in ("historical", "base"):
        command, data = cli(binaries[label]["path"], root)
        output = dest / f"{label}.json"
        replay.write_file(output, data)
        commands[label] = {"argv": command, "cwd": str(root), "output": str(output), "sha256": replay.digest(data)}
        results[label] = json.loads(data)
    details = replay.record(key, replay.PIN_FIELDS, files=sorted(found), commands=commands,
                            historical_raw=original)
    actual = setup_records(results["historical"])
    expected = {path: historical_setups[path] for path in found if path in historical_setups}
    mismatch = {path for path in actual.keys() | expected.keys() if actual.get(path) != expected.get(path)}
    if mismatch:
        save(dest / "expected-historical-setup.json", expected)
    # A failed historical check excludes replacement of that path. Keep its saved
    # historical contributions and allow exact, independently verified siblings.
    replaced = found - mismatch
    retained = {"sources": [s for s in historical["sources"] or [] if s["path"] not in replaced]}
    after = {"sources": [s for s in results["base"]["sources"] or [] if s["path"] in replaced]}
    updated = base.versions("deplens", retained) | base.versions("deplens", after)
    details.update(mismatch=sorted(mismatch), replaced=sorted(replaced),
                   added=sorted(updated - historical_versions), lost=sorted(historical_versions - updated))
    return details


def score(workers):
    raw_inputs, cohort = load_inputs()
    scoring, application = freeze.load_scoring(BENCH)
    base.events, base.TYPES, base.coord, base.IGNORE = (
        scoring.events, scoring.TYPES, scoring.coord, scoring.IGNORE
    )
    base.application = application
    binaries = read(LOCAL / "final/binaries.json")
    for binary in binaries.values():
        verify(Path(binary["path"]), binary["sha256"])
    if (binaries["historical"]["commit"], binaries["base"]["commit"]) != (base.OLD, base.BASE):
        raise ValueError("unexpected binary provenance")
    files = defaultdict(list)
    for item in replay.jsonl(OUT / "acquisition.jsonl"):
        if "sha256" in item:
            files[replay.identify(item, replay.PIN_FIELDS)].append(item)
    with ThreadPoolExecutor(max_workers=workers) as pool:
        futures = {key: pool.submit(score_pin, key, sources, raw_inputs[key], cohort[key],
                                   binaries)
                   for key, sources in files.items()}
        details = [future.result() for _, future in sorted(futures.items())]
    replay.write_jsonl(OUT / "replay-details.jsonl", details)
    save(OUT / "binaries.json", binaries)
    print(f"Replayed {len(details)} pins", flush=True)


def metrics(details):
    return {(*replay.identify(row, replay.PIN_FIELDS), *value)
            for row in details for field in ("added", "lost") for value in row[field]}


def compare():
    details = list(replay.jsonl(OUT / "replay-details.jsonl"))
    changed = metrics(details)
    added = {(*replay.identify(row, replay.PIN_FIELDS), *value) for row in details for value in row["added"]}
    lost = changed - added
    nearby = {row[2] for row in changed}
    historical_gap = {replay.identify(row) for row in replay.jsonl(FREEZE / "historical-gap.jsonl.gz")}
    with gzip.open(FREEZE / "osv.jsonl.gz", "rb") as stream:
        # The frozen writer sorts fields and commit is the first field.
        relevant = {b'{"commit":"' + commit.encode() + b'"' for commit in nearby}
        osv = {replay.identify(json.loads(line)) for line in stream if line.split(b",", 1)[0] in relevant}
    if added & (osv - historical_gap) or lost & historical_gap:
        raise ValueError("baseline identity delta is inconsistent with frozen target")
    prior = list(replay.jsonl(LOCAL / "final" / "identity-delta.jsonl"))
    prior_added = {replay.identify(row) for row in prior if row["change"] == "added"}
    outputs = {"added": added, "lost": lost, "gained": added & historical_gap, "lost-osv": lost & osv,
               "added-beyond-local": added - prior_added, "local-additions-not-reproduced": prior_added - added}
    for name, identities in outputs.items():
        replay.write_jsonl(OUT / f"{name}.jsonl", map(replay.record, sorted(identities)))
    acquisition = list(replay.jsonl(OUT / "acquisition.jsonl"))
    counts = {name: len(identities) for name, identities in outputs.items()}
    for name, identities in outputs.items():
        counts[f"{name}_pins"] = len({v[:3] for v in identities})
    save(OUT / "summary.json", dict(
        counts, target=len(historical_gap), target_remaining=len(historical_gap - added),
        prior_additions=len(prior_added),
        replayed_pins=len(details), replayed_files=sum(len(r["files"]) for r in details),
        historical_mismatch_paths=sum(len(r["mismatch"]) for r in details),
        historical_mismatch_pins=sum(bool(r["mismatch"]) for r in details),
        added_in_osv=len(added & osv), lost_in_osv=len(lost & osv),
        successful_source_requests=sum("sha256" in r for r in acquisition),
        failed_source_requests=sum("error" in r for r in acquisition),
        by_selection={label: {
            "selected": sum(label in r["reasons"] for r in acquisition),
            "acquired": sum(label in r["reasons"] and "sha256" in r for r in acquisition),
            "failed": sum(label in r["reasons"] and "error" in r for r in acquisition),
        } for label in sorted({label for row in acquisition for label in row["reasons"]})},
    ))
    print((OUT / "summary.json").read_text(), end="")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("step", choices=("prepare", "score", "compare"))
    parser.add_argument("--workers", type=int, default=8, choices=range(1, 25), metavar="1-24")
    args = parser.parse_args()
    if args.step == "prepare":
        prepare(args.workers)
    elif args.step == "score":
        score(args.workers)
    else:
        compare()


if __name__ == "__main__":
    main()
