"""Prepare pinned setup.py files and score a built deplens CLI."""

import argparse
import hashlib
import io
import json
from pathlib import Path
import subprocess
import tarfile
import tempfile
from urllib.request import urlopen

from packaging.requirements import Requirement
from packaging.specifiers import InvalidSpecifier, SpecifierSet
from packaging.utils import canonicalize_name


HERE = Path(__file__).resolve().parent


def cases(split):
    return json.loads((HERE / f"{split}.json").read_text())


def digest(data):
    return hashlib.sha256(data).hexdigest()


def prepare(case, cache):
    target = cache / case["sha256"]
    if target.exists() and digest(target.read_bytes()) == case["sha256"]:
        return
    with urlopen(case["url"], timeout=45) as response:
        archive = response.read()
    if digest(archive) != case["archive_sha256"]:
        raise ValueError(f"{case['project']}: release archive checksum mismatch")
    with tarfile.open(fileobj=io.BytesIO(archive), mode="r:gz") as source:
        setup = source.extractfile(case["member"]).read()
    if digest(setup) != case["sha256"]:
        raise ValueError(f"{case['project']}: setup.py checksum mismatch")
    with tempfile.NamedTemporaryFile(dir=cache, delete=False) as staged:
        staged.write(setup)
    Path(staged.name).replace(target)


def fields(dep, requirement):
    """Distinguish a missing structured field from a claim that contradicts the source."""
    name = dep.get("name", "")
    constraint = dep.get("version_constraint", "")
    try:
        wrong_constraint = constraint and SpecifierSet(constraint) != requirement.specifier
    except InvalidSpecifier:
        wrong_constraint = True
    wrong_name = name and canonicalize_name(name) != canonicalize_name(requirement.name)
    if wrong_name or wrong_constraint or dep.get("version") or dep.get("package_type") != "pypi":
        return "incorrect"
    if not name or (requirement.specifier and not constraint):
        return "missing"
    return "correct"


def score(case, sources):
    expected = {raw: Requirement(raw) for raw in case["requirements"]}
    found = set()
    correct = set()
    valid_claims = set()
    false_refs = []
    state = None
    unexpected_sources = []
    for source in sources:
        location = (source["detector"], source["path"])
        deps = source.get("dependencies") or []
        if location != ("python-setup-py", "setup.py") or state is not None:
            unexpected_sources.append(location)
            false_refs.extend(f"{location}: {dep['raw']}" for dep in deps)
            continue
        state = source["analysis"]["extraction"]
        for dep in deps:
            raw = dep["raw"]
            if raw not in expected:
                false_refs.append(raw)
                continue
            quality = fields(dep, expected[raw])
            if raw in valid_claims or quality == "incorrect":
                false_refs.append(f"{raw} {json.dumps(dep, sort_keys=True)}")
            if quality != "incorrect":
                valid_claims.add(raw)
            found.add(raw)
            if quality == "correct":
                correct.add(raw)

    if state is None:
        state = "unrecognized"
    missed = expected.keys() - found
    return {
        "project": case["project"],
        "expected": len(expected),
        "raw": len(found),
        "structured": len(correct),
        "missing_raw": sorted(missed),
        "missing_structured": sorted(found - correct),
        "false_refs": sorted(false_refs),
        "unexpected_sources": unexpected_sources,
        "state": state,
        "expected_state": case["state"],
        "false_complete": state == "complete" and (case["state"] != "complete" or bool(missed)),
    }


def scan(binary, case, cache):
    if "setup" in case:
        content = case["setup"].encode()
    else:
        content = (cache / case["sha256"]).read_bytes()
        if digest(content) != case["sha256"]:
            raise ValueError(f"{case['project']}: cached setup.py checksum mismatch")
    with tempfile.TemporaryDirectory() as work:
        (Path(work) / "setup.py").write_bytes(content)
        output = subprocess.check_output([binary, "--json", work], timeout=30)
    result = json.loads(output)
    if result["schema_version"] != 1:
        raise ValueError("expected deplens JSON schema version 1")
    return score(case, result["sources"])


def report(results):
    positive = [row for row in results if row["expected"]]
    for metric in ("structured", "raw"):
        mean = sum(row[metric] / row["expected"] for row in positive) / len(positive)
        hits = sum(row[metric] for row in positive)
        total = sum(row["expected"] for row in positive)
        print(f"{metric} recall: {mean:.2%} project mean ({hits}/{total} references)")
    print("false references:", sum(len(row["false_refs"]) for row in results))
    print("false complete:", sum(row["false_complete"] for row in results))
    print("state mismatches:", sum(row["state"] != row["expected_state"] for row in results))
    print("unexpected sources:", sum(len(row["unexpected_sources"]) for row in results))
    for row in results:
        print(json.dumps(row, sort_keys=True))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    commands = parser.add_subparsers(dest="command", required=True)
    fetch = commands.add_parser("prepare")
    fetch.add_argument("cache", type=Path)
    run = commands.add_parser("score")
    run.add_argument("cache", type=Path)
    run.add_argument("binary", type=Path)
    run.add_argument("--split", choices=("dev", "holdout"), default="dev")
    args = parser.parse_args()
    if args.command == "prepare":
        args.cache.mkdir(parents=True, exist_ok=True)
        for case in cases("dev") + cases("holdout"):
            prepare(case, args.cache)
        return
    for split in (args.split, "controls"):
        print(split)
        report([scan(args.binary.resolve(), case, args.cache) for case in cases(split)])


if __name__ == "__main__":
    main()
