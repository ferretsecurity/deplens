#!/usr/bin/env python3
"""Replay the 53 winning named-local gaps from the f0e38fb npm investigation.

Usage: python3 scripts/verify-npm-named-local.py BEFORE AFTER INVESTIGATION OUTPUT
The investigation supplies causes.csv and inputs/. No network access is needed.
Full CLI JSON for each side is saved in OUTPUT.
"""

import argparse
from collections import Counter, defaultdict
import csv
import gzip
import json
from pathlib import Path
import posixpath
import subprocess
import tempfile


def scan(binary, content):
    with tempfile.TemporaryDirectory(prefix="deplens-npm-local-") as temp:
        (Path(temp) / "package-lock.json").write_bytes(content)
        output = subprocess.check_output([str(binary), "--json", temp])
    sources = json.loads(output)["sources"]
    assert len(sources) == 1, sources
    source = sources[0]
    assert source["detector"] == "js-npm-lock", source
    assert source["analysis"] == {"presence": "present", "extraction": "complete"}, source
    assert not source.get("diagnostics"), source
    return output, source.get("dependencies", [])


def references(deps):
    return Counter(json.dumps(dep, sort_keys=True) for dep in deps)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    for arg in ("before", "after", "investigation", "output"):
        parser.add_argument(arg, type=Path)
    args = parser.parse_args()
    args.output.mkdir(parents=True, exist_ok=True)
    with (args.investigation / "causes.csv").open() as stream:
        rows = [r for r in csv.DictReader(stream)
                if r["cause"] == "named local record" and r["signed"] == "1"]
    assert len(rows) == 53, len(rows)
    files = defaultdict(list)
    for row in rows:
        files[tuple(row[k] for k in ("host", "project", "sha", "path"))].append(row)
    extraneous = recovered = 0
    for index, (key, gaps) in enumerate(sorted(files.items()), 1):
        host, project, sha, path = key
        cached = args.investigation / "inputs" / host / project / sha / (path + ".gz")
        content = gzip.decompress(cached.read_bytes())
        lock = json.loads(content)
        assert lock["lockfileVersion"] in (2, 3), key
        packages = lock["packages"]
        linked = {posixpath.normpath(pkg["resolved"])
                  for path, pkg in packages.items()
                  if "node_modules/" in path and pkg.get("link") and pkg.get("resolved")}
        local = [pkg for path, pkg in packages.items()
                 if path and "node_modules/" not in path and path not in linked and pkg.get("name")]
        expected = []
        for pkg in local:
            dep = {"package_type": "npm", "name": pkg["name"], "raw": pkg["name"]}
            if pkg.get("version"):
                dep["version"] = pkg["version"]
                dep["raw"] += "@" + pkg["version"]
            expected.append(dep)
        before_json, before = scan(args.before.resolve(), content)
        after_json, after = scan(args.after.resolve(), content)
        (args.output / f"{index}-before.json").write_bytes(before_json)
        (args.output / f"{index}-after.json").write_bytes(after_json)
        assert references(after) == references(before) + references(expected), key
        before_pairs = {(d["name"], d.get("version", "")) for d in before}
        after_pairs = {(d["name"], d.get("version", "")) for d in after}
        for gap in gaps:
            pair = gap["name"], gap["version"]
            assert pair not in before_pairs and pair in after_pairs, (key, pair)
            matching = [p for p in local if (p["name"], p.get("version")) == pair]
            assert matching, (key, pair)
            extraneous += any(p.get("extraneous") for p in matching)
            recovered += 1
        print(f"{project}@{sha} {path}: recovered {len(gaps)}/{len(gaps)} gaps, "
              f"added {len(expected)} records, preserved {len(before)} references")
    assert extraneous == 52, extraneous
    print(f"Recovered {recovered}/53 file/identity gaps across {len(files)} pins; "
          f"{extraneous} flagged extraneous. Exact reference deltas match source records.")


if __name__ == "__main__":
    main()
