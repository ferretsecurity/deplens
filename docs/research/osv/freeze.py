#!/usr/bin/env python3
"""Freeze the offline OSV application-version target and its historical baseline."""

import argparse
from collections import Counter, defaultdict
from contextlib import ExitStack, contextmanager
import csv
import gzip
import hashlib
import importlib
from io import TextIOWrapper
import json
from pathlib import Path, PurePosixPath
import re
import sys
from tempfile import TemporaryDirectory


ORIGINAL = Path("/home/jekos/.t3/worktrees/deplens/japroc-0c5060a8-6075e454ec13d777/bench")
OUTPUT = Path("/tmp/deplens-osv-5ce84b9f/freeze")
HISTORICAL = "main-dcde92a-11100"
OLD = "four-tool-11100"
SCORED = "four-tool-11000-scored"
SCORES = f"{SCORED}/social/application-inventory.csv"
DEP_COMMIT = "dcde92a6344b01086e1186499c61ebbccd25b411"
COLUMNS = ("host", "repo", "commit", "ecosystem", "name", "version")
SCORING_INPUTS = (
    SCORES,
    f"{OLD}/pins.json",
    f"{OLD}/social/application-inventory.csv",
    f"{OLD}/publish.py",
    f"{OLD}/osv.sh",
    f"{OLD}/tools.json",
    f"{SCORED}/attempted-pins.json",
    f"{SCORED}/extend.py",
    f"{SCORED}/osv.sh",
    f"{SCORED}/tools.json",
    f"{HISTORICAL}/deplens-commit.txt",
    f"{HISTORICAL}/template.html",
    "versions-2499/explorer/build.py",
    "versions-2499/measure.py",
    "matched-losses/compare.py",
    "multiforge/count.py",
)


def fail_if(condition, message):
    if condition:
        raise ValueError(message)


def read_json(path):
    return json.loads(path.read_bytes())


def sha256(path):
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def write_json(path, value):
    with path.open("w", encoding="utf-8", newline="\n") as stream:
        json.dump(value, stream, indent=2, sort_keys=True)
        stream.write("\n")


@contextmanager
def jsonl(path):
    with path.open("wb") as stream:
        with gzip.GzipFile(filename="", fileobj=stream, mode="wb", mtime=0) as compressed:
            with TextIOWrapper(compressed, encoding="utf-8", newline="\n") as lines:
                yield lambda row: lines.write(
                    json.dumps(row, separators=(",", ":"), sort_keys=True) + "\n"
                )


def load_scoring(bench):
    # Reuse the exact historical normalizer and filters. Imports must leave bench read-only.
    sys.dont_write_bytecode = True
    sys.path.insert(0, str(bench / "versions-2499/explorer"))
    scoring = importlib.import_module("build")
    template = (bench / HISTORICAL / "template.html").read_text(encoding="utf-8")
    selection = re.search(r"const application=new Set\('([^']+)", template)
    fail_if(selection is None, "Historical application filter missing")
    return scoring, frozenset(selection[1].split())


def select_pins(bench):
    with (bench / SCORES).open(newline="", encoding="utf-8") as stream:
        rows = list(csv.DictReader(stream))
    with (bench / OLD / "social/application-inventory.csv").open(newline="", encoding="utf-8") as stream:
        old_rows = list(csv.DictReader(stream))
    fail_if(len(rows) != 11000 or rows[:len(old_rows)] != old_rows, "Scored cohorts changed")
    fail_if(
        len({(row["Host"], row["Project"].casefold()) for row in rows}) != len(rows),
        "Duplicate scored repository",
    )
    cohorts = (
        (OLD, read_json(bench / OLD / "pins.json")),
        (SCORED, read_json(bench / SCORED / "attempted-pins.json")),
    )
    pin_maps = {}
    for cohort, pins in cohorts:
        lookup = {(pin["host"], pin["repo"], pin["sha"]): pin for pin in pins}
        fail_if(len(lookup) != len(pins), f"Duplicate pins in {cohort}")
        pin_maps[cohort] = lookup
    selected = []
    for index, row in enumerate(rows):
        key = row["Host"], row["Project"], row["Commit"]
        cohort = OLD if index < len(old_rows) else SCORED
        selected.append((key, pin_maps[cohort][key], cohort, row))
    return selected


def native_sbom_path(path):
    """Recognize the pinned SCALIBR SPDX/CycloneDX reader filenames."""
    for candidate in (path, path.split(":", 1)[0]):
        base = PurePosixPath(candidate).name.lower()
        if base in {"bom.json", "bom.xml"} or base.endswith((".cdx.json", ".cdx.xml")):
            return True
        if base.endswith(".spdx") or (
            ".spdx." in base and base.endswith((".json", ".yml", ".rdf", ".xml"))
        ):
            return True
    return False


WORKSPACE_ROOT = re.compile(r"^/tmp/(?:scaforgework|four-tool-11100)/[^/]+/src/")


def relative_path(path):
    if not path.startswith("/"):
        return str(PurePosixPath(path))
    relative = WORKSPACE_ROOT.sub("", path)
    return relative if relative != path else None


def in_scope(scoring, application, path, ecosystem):
    ecosystem = ecosystem.lower()
    return (
        bool(path and ecosystem)
        and scoring.TYPES.get(ecosystem, ecosystem) in application
        and scoring.IGNORE.isdisjoint(PurePosixPath(path).parts[:-1])
    )


def verify_scores(scoring, application, tool, data, row):
    pairs = {}
    groups = scoring.buckets(tool, data, {}, pairs)
    mask = sum(1 << index for (_, ecosystem), index in pairs.items() if ecosystem in application)
    actual = [sum(counts[i] for bits, counts in groups.items() if bits & mask) for i in range(3)]
    label = {"deplens": "Deplens", "osv": "OSV-Scanner"}[tool]
    expected = [int(row[f"{label} {metric}"]) for metric in ("Sources", "References", "Versions")]
    fail_if(actual != expected, f'{row["Host"]}/{row["Project"]} {tool}: {actual} != {expected}')
    return actual


def inventory(bench, folder, pin, tool):
    meta = folder / f"{tool}.meta.json"
    status = read_json(meta)
    fail_if(status["status"] != "ok" or status["exit"] != 0, f"Unsuccessful scan {meta}")
    path = folder / f"{tool}.json.gz"
    snapshot = folder / "snapshot.json"
    hashes = {}
    if snapshot.exists():
        fail_if(read_json(snapshot) != pin, f"Snapshot pin mismatch {snapshot}")
        hashes["snapshot"] = sha256(snapshot)
    raw = path.read_bytes()
    hashes.update(path=str(path.relative_to(bench)), sha256=hashlib.sha256(raw).hexdigest(),
                  metadata=sha256(meta))
    return json.loads(gzip.decompress(raw)), hashes


def deplens_inventory(data, scoring, application):
    coordinates = defaultdict(set)
    names = set()
    for path, rule, ecosystem, _, _, name, version in scoring.events("deplens", data):
        if not ecosystem or not name or not in_scope(scoring, application, path, ecosystem):
            continue
        names.add(scoring.package(ecosystem, name, "")[:2])
        coordinate = scoring.coord(ecosystem, name, version)
        if coordinate:
            coordinates[coordinate].add((path, rule, ecosystem, name, version))
    return coordinates, names


def osv_inventory(data, scoring, application, audit, audit_paths):
    native, sbom = defaultdict(set), defaultdict(set)
    for result in data["results"] or []:
        path = result["source"].get("path")
        kind = result["source"].get("type") or "unknown"
        path_match = bool(path and native_sbom_path(path))
        # A known extractor type keeps independent evidence even on an unusual filename.
        sbom_source = kind == "sbom" or (kind == "unknown" and path_match)
        labeled = (kind, "recognized_path" if path_match else "other_path")
        audit["source_groups"][labeled] += 1
        if kind == "sbom" or path_match:
            audit_paths[labeled][PurePosixPath(path or "").name] += 1
        for item in result.get("packages") or []:
            package = item["package"]
            ecosystem = package.get("ecosystem") or ""
            if not in_scope(scoring, application, path, ecosystem):
                continue
            name, version = package.get("name"), package.get("version")
            coordinate = scoring.coord(ecosystem, name, version)
            if coordinate:
                audit["version_events"][labeled] += 1
                target = sbom if sbom_source else native
                target[coordinate].add((path, kind, ecosystem, name, version))
    return native, sbom


def identity(key, coordinate):
    return dict(zip(COLUMNS, (*key, *coordinate), strict=True))


def evidence(items, tool):
    field = "detector" if tool == "deplens" else "source_type"
    return [
        {"path": path, "relative_path": relative_path(path), field: label,
         "ecosystem": ecosystem, "name": name, "version": version}
        for path, label, ecosystem, name, version in sorted(items)
    ]


def opportunity(ecosystem, path):
    filename = PurePosixPath(path).name
    if ecosystem == "pypi" and "requirement" in filename.lower() and filename.lower().endswith((".txt", ".in")):
        filename = "requirements text files"
    return f"{ecosystem} / {filename}"


def run(bench, out):
    scoring, application = load_scoring(bench)
    selected = select_pins(bench)
    versions = read_json(bench / SCORED / "tools.json")
    fail_if(
        versions != read_json(bench / OLD / "tools.json")
        or versions["deplens"]["version"] != DEP_COMMIT
        or (bench / HISTORICAL / "deplens-commit.txt").read_text().strip() != DEP_COMMIT
        or versions["osv-scanner"]["version"] != "2.4.0",
        "Historical tool versions changed",
    )
    inputs = {path: sha256(bench / path) for path in SCORING_INPUTS}
    write_json(out / "inputs.json", {"benchmark": inputs, "freeze.py": sha256(Path(__file__))})
    write_json(out / "pins.json", [pin for _, pin, _, _ in selected])
    totals, by_host, by_ecosystem, by_gap = Counter(), Counter(), Counter(), Counter()
    by_raw_count, pins_by_cohort, by_source_type = Counter(), Counter(), Counter()
    sources, exclusive, projects = Counter(), Counter(), Counter()
    examples = defaultdict(list)
    audit = {"source_groups": Counter(), "version_events": Counter()}
    audit_paths = defaultdict(Counter)
    with ExitStack() as stack:
        emit = {
            name: stack.enter_context(jsonl(out / f"{name}.jsonl.gz"))
            for name in ("osv", "osv-sbom", "historical-deplens", "historical-gap",
                         "projects", "raw-inputs")
        }
        for key, pin, cohort, row in selected:
            pin_id = dict(zip(COLUMNS[:3], key, strict=True))
            pins_by_cohort[cohort] += 1
            folder = scoring.folder(pin)
            dep_cohort = HISTORICAL if cohort == OLD else SCORED
            dep, dep_hash = inventory(bench, bench / dep_cohort / "raw" / folder, pin, "deplens")
            osv, osv_hash = inventory(bench, bench / cohort / "raw" / folder, pin, "osv")
            dep_raw = verify_scores(scoring, application, "deplens", dep, row)
            osv_raw = verify_scores(scoring, application, "osv", osv, row)
            historical, historical_names = deplens_inventory(dep, scoring, application)
            native, sbom = osv_inventory(osv, scoring, application, audit, audit_paths)
            with_sbom = native.keys() | sbom.keys()
            fail_if(
                (len(historical), len(with_sbom)) != (dep_raw[2], osv_raw[2]),
                f"Coordinate count mismatch for {key}",
            )
            historic_versioned = {coord[:2] for coord in historical}
            intersection = native.keys() & historical.keys()
            gap = native.keys() - historical.keys()
            sbom_only = sbom.keys() - native.keys()
            comparison = ("osv_higher" if osv_raw[2] > dep_raw[2] else
                          "equal" if osv_raw[2] == dep_raw[2] else "deplens_higher")
            counts = dict(
                osv_before_sbom=len(with_sbom), osv_retained=len(native), osv_sbom=len(sbom),
                osv_sbom_only=len(sbom_only), osv_native_and_sbom=len(sbom.keys() & native.keys()),
                historical_deplens=len(historical), historical_overlap=len(intersection),
                historical_gap_before_sbom=len(with_sbom - historical.keys()),
                historical_osv_only=len(gap), historical_deplens_only=len(historical) - len(intersection),
                historical_sbom_only_gap=len(sbom_only - historical.keys()),
            )
            totals.update(counts)
            by_host[(key[0], "pins")] += 1
            by_host[(key[0], "historical_osv_only")] += len(gap)
            by_raw_count[(comparison, "pins")] += 1
            by_raw_count[(comparison, "historical_osv_only")] += len(gap)
            if gap:
                totals["pins_with_gap"] += 1
                by_host[(key[0], "pins_with_gap")] += 1
                by_raw_count[(comparison, "pins_with_gap")] += 1
            emit["projects"]({**pin_id, **counts, "historical_deplens_raw": dep_raw,
                               "osv_raw": osv_raw, "cohort": cohort, "raw_comparison": comparison})
            emit["raw-inputs"]({**pin_id, "historical_deplens": dep_hash, "osv": osv_hash})
            for tool, dataset, index in (
                ("osv", "osv", native), ("osv", "osv-sbom", sbom),
                ("deplens", "historical-deplens", historical),
            ):
                for coord, items in sorted(index.items()):
                    entry = identity(key, coord)
                    entry["evidence"] = evidence(items, tool)
                    emit[dataset](entry)
            project_opportunities = defaultdict(list)
            for coord in sorted(gap):
                items = native[coord]
                name = coord[:2]
                if name in historic_versioned:
                    gap_type = "same_name_other_version"
                elif name in historical_names:
                    gap_type = "same_name_without_countable_version"
                else:
                    gap_type = "name_absent"
                entry = identity(key, coord)
                entry.update(gap_type=gap_type, evidence=evidence(items, "osv"))
                emit["historical-gap"](entry)
                by_ecosystem[coord[0]] += 1
                by_gap[gap_type] += 1
                by_source_type.update({kind for _, kind, _, _, _ in items})
                options = {opportunity(coord[0], path) for path, _, _, _, _ in items}
                if len(options) == 1:
                    exclusive.update(options)
                for option in options:
                    paths = sorted({relative_path(path) or path for path, _, _, _, _ in items
                                    if opportunity(coord[0], path) == option})
                    project_opportunities[option].append((coord, paths[0]))
            for option, items in project_opportunities.items():
                sources[option] += len(items)
                projects[option] += 1
                sample, path = items[0]
                examples[option].append((len(items), *key, path, sample[1], sample[2]))
    summary = {
        "application_ecosystems": sorted(application),
        "ignored_directories": sorted(scoring.IGNORE),
        "tool_versions": versions,
        "pins": len(selected),
        "pins_by_cohort": dict(pins_by_cohort),
        "counts": dict(totals),
        "by_ecosystem": dict(by_ecosystem),
        "by_gap_type": dict(by_gap),
        "by_osv_source_type": dict(by_source_type),
        "by_host": table(by_host),
        "by_raw_comparison": table(by_raw_count),
        "sbom_source_audit": {
            "source_groups": table(audit["source_groups"]),
            "version_events": table(audit["version_events"]),
            "path_examples": [
                {"source_type": kind, "filename_status": status, "basenames": ranked(paths)[:5]}
                for (kind, status), paths in sorted(audit_paths.items())
            ],
        },
        "opportunities": [
            {"ecosystem_and_filename": option, "coordinates": count, "exclusive_coordinates": exclusive[option],
             "pins": projects[option], "largest_pins": sorted(examples[option], reverse=True)[:3]}
            for option, count in ranked(sources)
        ],
    }
    write_json(out / "summary.json", summary)
    (out / "SHA256SUMS").write_text(
        "".join(f"{sha256(path)}  {path.name}\n" for path in sorted(out.iterdir())),
        encoding="utf-8",
    )
    print(json.dumps({"pins": len(selected), "counts": counts_for_stdout(totals)}, sort_keys=True))


def counts_for_stdout(totals):
    return {key: totals[key] for key in ("osv_retained", "historical_deplens", "historical_osv_only")}


def table(counts):
    result = defaultdict(dict)
    for (row, column), count in sorted(counts.items()):
        result[row][column] = count
    return result


def ranked(counts):
    return sorted(counts.items(), key=lambda item: (-item[1], item[0]))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--bench", type=Path, default=ORIGINAL)
    parser.add_argument("--output", type=Path, default=OUTPUT)
    args = parser.parse_args()
    bench, out = args.bench.resolve(), args.output.resolve()
    fail_if(out.is_relative_to(bench), "Output must be outside the read-only benchmark")
    fail_if(out.exists(), f"Output already exists: {out}")
    out.parent.mkdir(parents=True, exist_ok=True)
    with TemporaryDirectory(prefix="freeze-", dir=out.parent) as temp:
        stage = Path(temp) / "dataset"
        stage.mkdir()
        run(bench, stage)
        for path in stage.iterdir():
            path.chmod(0o444)
        fail_if(out.exists(), f"Output already exists: {out}")
        stage.rename(out)


if __name__ == "__main__":
    main()
