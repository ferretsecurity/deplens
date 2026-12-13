#!/usr/bin/env python3
"""Replay the setup.py delta on the original scored application cohort, offline.

Build the CLI from git archive eaacb696 using Go 1.27.5 and GOPROXY=off.
Pass the original bench directory, its dcde92a6 CLI is checksum-verified.
An optional --files JSON manifest adds cached rows with host, repo, sha, path,
file, and sha256. Paths are relative to the project and files are local.
"""
import argparse
from collections import Counter, defaultdict
from concurrent.futures import ThreadPoolExecutor
import csv
import gzip
import hashlib
import json
import os
from pathlib import Path, PurePosixPath
import re
import subprocess
import sys
import tarfile

OLD = "dcde92a6344b01086e1186499c61ebbccd25b411"
BASE = "eaacb696cf91f1c524ce566c1cd7bcf29ab6017e"
GIT_ENV = dict(os.environ, GIT_ALLOW_PROTOCOL="", GIT_NO_LAZY_FETCH="1",
               GIT_NO_REPLACE_OBJECTS="1", GIT_TERMINAL_PROMPT="0")
SKIP = {"node_modules", "vendor", ".venv", "raw", "testdata", "deplens-gocache",
        "go-build", ".cache", "__pycache__", "src-eaacb696"}
sys.dont_write_bytecode = True


def load(path):
    return json.loads(path.read_bytes())


def save(path, data):
    path.write_text(json.dumps(data, ensure_ascii=True) + "\n")


def digest(path):
    with path.open("rb") as file:
        return hashlib.file_digest(file, "sha256").hexdigest()


def key(pin):
    return pin["host"], pin["repo"], pin["sha"]


def setup(path):
    return path.rsplit("/", 1)[-1] == "setup.py" and IGNORE.isdisjoint(path.split("/")[:-1])


def put(files, path, data, origin):
    rel = PurePosixPath(path)
    if rel.is_absolute() or ".." in rel.parts or "\\" in path:
        raise ValueError(f"unsafe source path {path!r}")
    if setup(path):
        previous = files.setdefault(path, (data, origin))
        if previous[0] != data:
            raise ValueError(f"conflicting exact-pin sources for {path}")


def git(repo, *args, **kwargs):
    return subprocess.run(
        ["git", "-C", repo, *args], env=GIT_ENV, capture_output=True,
        check=True, timeout=150, **kwargs,
    ).stdout


def discover(roots):
    repos, archives = set(), set()
    for root in roots:
        for directory, dirs, names in os.walk(root):
            path = Path(directory)
            if ".git" in dirs or ".git" in names or ("objects" in dirs and "HEAD" in names):
                repos.add(path.resolve())
                dirs.clear()
                continue
            if len(path.relative_to(root).parts) >= 5:
                dirs.clear()
            else:
                dirs[:] = [d for d in dirs if d not in SKIP]
            if len(path.relative_to(root).parts) <= 2:
                archives.update(path / n for n in names if n.endswith((".tar.gz", ".tgz")))
    return sorted(repos), sorted(archives)


def git_matches(repo, requested):
    try:
        common = Path(os.fsdecode(git(repo, "rev-parse", "--path-format=absolute",
                                      "--git-common-dir").strip()))
        if any((common / "objects" / "pack").glob("*.promisor")):
            local = set(git(repo, "cat-file", "--batch-all-objects", "--unordered",
                            "--batch-check=%(objectname)").splitlines())
            requested = b"\n".join(sorted(local.intersection(requested.splitlines()))) + b"\n"
        lines = git(repo, "cat-file", "--batch-check=%(objectname) %(objecttype)",
                    input=requested).decode().splitlines()
    except (subprocess.CalledProcessError, subprocess.TimeoutExpired) as exc:
        return repo, [], type(exc).__name__
    return repo, [line.split()[0] for line in lines if line.endswith(" commit")], ""


def git_sources(repo, sha, archive_mode):
    result = {}
    tree = git(repo, "ls-tree", "-r", "-z", sha)
    for entry in tree.split(b"\0"):
        if not entry:
            continue
        header, name = entry.split(b"\t", 1)
        path = os.fsdecode(name)
        mode, _, oid = header.split()
        if mode not in (b"100644", b"100755") or not setup(path):
            continue
        if archive_mode:
            # Archives can change or omit tracked files. Check each path and parent.
            parents = [str(p) for p in PurePosixPath(path).parents if str(p) != "."]
            attrs = git(repo, "check-attr", f"--source={sha}", "export-ignore",
                        "export-subst", "--", path, *parents)
            if any(line.endswith(b": set") for line in attrs.splitlines()):
                raise ValueError(f"archive attributes require snapshot bytes for {path}")
        data = git(repo, "cat-file", "blob", oid.decode())
        actual = hashlib.sha1(f"blob {len(data)}\0".encode() + data).hexdigest()
        if actual != oid.decode():
            raise ValueError(f"Git blob hash mismatch for {path}")
        put(result, path, data, f"{repo} {sha}:{path} {actual}")
    return result


def archive_sources(archive, sha):
    result = {}
    with tarfile.open(archive, "r|gz") as tar:
        for member in tar:
            tar.members.clear()
            parts = PurePosixPath(member.name).parts
            if not parts or not parts[0].endswith("-" + sha):
                raise ValueError(f"archive root does not match pin {sha}")
            if member.isfile() and len(parts) > 1:
                path = "/".join(parts[1:])
                if setup(path):
                    put(result, path, tar.extractfile(member).read(), f"{archive}:{member.name}")
    return result


def source_cache(args, pins):
    known = defaultdict(dict)
    rejected = []
    investigation = args.bench / "setup-py-investigation"
    for row in load(investigation / "manifest.json"):
        host, repo = row["project"].split("/", 1)
        path = investigation / repo.replace("/", "--") / "source" / row["path"]
        pin = host, repo, row["sha"]
        if pin not in pins:
            rejected.append({"pin": pin, "path": str(path), "reason": "different pin"})
            continue
        if digest(path) != row["sha256"]:
            raise ValueError(f"hash mismatch for {path}")
        put(known[pin], row["path"], path.read_bytes(), str(path))

    pygap = Path("/tmp/pygap-rpt")
    if (pygap / "rows.json").is_file():
        for row in load(pygap / "rows.json"):
            pin = "gitlab", row["project"], row["rev"]
            if pin not in pins or not setup(row["path"]):
                continue
            token = hashlib.sha256(f"{row['rev']}/{row['path']}".encode()).hexdigest()
            for parent in (pygap, Path("/tmp/imgsources")):
                path = parent / token
                if path.is_file():
                    put(known[pin], row["path"], path.read_bytes(), str(path))
                    break

    if args.files:
        for row in load(args.files):
            path = Path(row["file"])
            if key(row) not in pins or digest(path) != row["sha256"]:
                raise ValueError(f"bad pin or hash for {path}")
            put(known[key(row)], row["path"], path.read_bytes(), str(path))

    hashes = sorted({pin[2] for pin in pins})
    repos, archives = discover(args.search)
    requested = ("\n".join(hashes) + "\n").encode()
    full = defaultdict(list)
    audit = []
    with ThreadPoolExecutor(12) as pool:
        unique = {}
        for repo in repos:
            try:
                common = git(repo, "rev-parse", "--path-format=absolute", "--git-common-dir")
            except subprocess.SubprocessError:
                common = os.fsencode(repo)
            unique.setdefault(common, repo)
        for repo, matches, error in pool.map(lambda r: git_matches(r, requested), unique.values()):
            audit.append({"git": str(repo), "matches": matches, "error": error})
            for sha in matches:
                full[sha].append(("git", repo))
    for archive in archives:
        try:
            with tarfile.open(archive, "r|gz") as tar:
                first = tar.next()
                top = PurePosixPath(first.name).parts[0] if first else ""
        except (tarfile.TarError, OSError, IndexError) as exc:
            audit.append({"archive": str(archive), "error": str(exc)})
            continue
        sha = top.rsplit("-", 1)[-1]
        audit.append({"archive": str(archive), "root": top})
        if sha in hashes:
            full[sha].insert(0, ("archive", archive))
    save(args.out / "cache-discovery.json", {"caches": audit, "rejected": rejected})
    return known, full


def versions(tool, data):
    result = set()
    for path, _, ecosystem, _, _, name, version in events(tool, data):
        if not ecosystem or not path or not IGNORE.isdisjoint(path.split("/")[:-1]):
            continue
        if TYPES.get(ecosystem.lower(), ecosystem.lower()) in application:
            identity = coord(ecosystem, name, version)
            if identity:
                result.add(identity)
    return result


def source_records(data):
    return {s["path"]: s for s in data["sources"] or [] if setup(s["path"])}


def scanner_candidates(path):
    """Find path hints in saved scanner JSON without loading large inventories."""
    location = re.compile(rb'"path"\s*:\s*("(?:[^"\\]|\\.){0,4096}setup\.py")')
    candidates = set()
    with gzip.open(path, "rb") as file:
        carry = b""
        while chunk := file.read(1 << 20):
            block = carry + chunk
            if b"setup.py" in block:
                for match in location.finditer(block):
                    native = json.loads(match[1])
                    rel = re.sub(r"^/tmp/[^/]+/[^/]+/src/", "", native).lstrip("/")
                    if setup(rel):
                        candidates.add(rel)
            carry = block[-4200:]
    return candidates


def replay(args, cohort, known, full, before):
    summary = Counter()
    for pin, (folder_name, dep_raw, osv_raw, syft_raw, expected) in cohort.items():
        historical = raw(dep_raw)
        old_versions = versions("deplens", historical)
        if len(old_versions) != expected:
            raise ValueError(f"historical score mismatch for {pin}: {len(old_versions)} != {expected}")

        original = source_records(historical)
        if versions("deplens", {"sources": list(original.values())}):
            summary["historical_setup_version_pins"] += 1
        candidates = {"syft": sorted(scanner_candidates(syft_raw)),
                      "osv": sorted(scanner_candidates(osv_raw))}
        candidate_paths = set().union(*candidates.values())
        files = dict(known.get(pin, {}))
        origin, errors = "", []
        for method, cache in full.get(pin[2], ()):
            try:
                git_recovery = (dep_raw.parent / "fetch-git.log").exists()
                found = (git_sources(cache, pin[2], not git_recovery and pin[1] != "cdnjs/cdnjs")
                         if method == "git" else archive_sources(cache, pin[2]))
                if not files.keys() <= found.keys() or not original.keys() <= found.keys():
                    raise ValueError("pinned tree lacks a recorded setup.py")
                for path, (data, locator) in files.items():
                    put(found, path, data, locator)
                files, origin = found, f"{method} {cache}"
                break
            except (subprocess.SubprocessError, OSError, ValueError) as exc:
                errors.append(f"{cache}: {exc}")

        row = dict(host=pin[0], repo=pin[1], sha=pin[2], historical_versions=expected,
                   historical_setup=sorted(original), cached_setup=sorted(files), origin=origin,
                   missing_setup=sorted(original.keys() - files.keys()), errors=errors,
                   scanner_setup_hints=candidates,
                   missing_setup_hints=sorted(candidate_paths - files.keys()),
                   added=[], lost=[])
        if files or origin:
            dest = args.out / "replay" / folder_name
            dest.mkdir(parents=True, exist_ok=True)
            source = dest / "src"
            source.mkdir(exist_ok=True)
            evidence = {}
            for path, (data, locator) in sorted(files.items()):
                target = source / path
                target.parent.mkdir(parents=True, exist_ok=True)
                target.write_bytes(data)
                evidence[path] = {"sha256": digest(target), "location": locator}
            save(dest / "source-provenance.json", evidence)
            replayed = []
            for name, binary in (("historical", before), ("base", args.base)):
                run = subprocess.run([binary, "--json", source], capture_output=True,
                                     timeout=120, check=True)
                (dest / f"{name}.json").write_bytes(run.stdout)
                replayed.append(json.loads(run.stdout))
            old_replay, new_replay = replayed
            observed = source_records(old_replay)
            old_expected = {path: original[path] for path in files if path in original}
            if observed != old_expected:
                row["status"] = "historical-replay-mismatch"
                save(dest / "expected-historical-setup.json", old_expected)
            else:
                retained = {"sources": [s for s in historical["sources"] or []
                                        if s["path"] not in files]}
                updated = versions("deplens", retained) | versions("deplens", new_replay)
                added, lost = updated - old_versions, old_versions - updated
                row.update(added=sorted(added), lost=sorted(lost))
                if added or lost:
                    osv = versions("osv", raw(osv_raw))
                    row.update(also_in_osv_added=sorted(added & osv),
                               also_in_osv_lost=sorted(lost & osv))
                row["status"] = "resolved" if origin else "partial-exact-files"
        else:
            row["status"] = "no-local-source"
        summary[row["status"]] += 1
        summary["historical_setup_pins"] += bool(original)
        summary["historical_setup_paths"] += len(original)
        summary["missing_historical_setup_paths"] += len(row["missing_setup"])
        summary["scanner_setup_hint_pins"] += bool(candidate_paths)
        summary["scanner_setup_hint_paths"] += len(candidate_paths)
        summary["missing_setup_hint_paths"] += len(row["missing_setup_hints"])
        summary["added"] += len(row["added"])
        summary["lost"] += len(row["lost"])
        summary["also_in_osv_added"] += len(row.get("also_in_osv_added", []))
        summary["also_in_osv_lost"] += len(row.get("also_in_osv_lost", []))
        summary["changed_pins"] += bool(row["added"] or row["lost"])
        yield row
    save(args.out / "summary.json", dict(summary))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("bench", type=Path)
    parser.add_argument("base", type=Path)
    parser.add_argument("out", type=Path)
    parser.add_argument("--files", type=Path)
    parser.add_argument("--search", action="append", type=Path)
    args = parser.parse_args()
    args.base = args.base.resolve()
    args.out = args.out.resolve()
    args.out.mkdir(parents=True, exist_ok=True)
    if any((args.out / name).exists() for name in ("replay", "cohort.jsonl.gz")):
        parser.error("use an empty output directory for each replay")
    home = Path.home()
    args.search = args.search or [Path("/tmp"), home / "ghq", home / ".t3/worktrees",
                                  home / ".cache/uv/git-v0", home / "go/pkg/mod/cache/vcs",
                                  Path("/tmp/orjson-benchmark-sources")]
    old = args.bench / "four-tool-11100"
    extra = args.bench / "four-tool-11000-scored"
    dep = args.bench / "main-dcde92a-11100"
    sys.path.insert(0, str(old))
    global application, events, folder, raw, TYPES, coord, IGNORE
    from publish import application, folder, raw
    from build import events, TYPES, coord, IGNORE

    before = dep / "bin/deplens"
    marker = load(extra / "tools.json")["deplens"]
    if marker["version"] != OLD or digest(before) != marker["sha256"]:
        raise ValueError("historical binary does not match the benchmark manifest")
    save(args.out / "binaries.json",
         {"historical": {"commit": OLD, "path": str(before), "sha256": digest(before)},
          "base": {"commit": BASE, "path": str(args.base), "sha256": digest(args.base)}})
    pins = {}
    for scan, manifest in ((old, old / "pins.json"), (extra, extra / "attempted-pins.json")):
        for pin in load(manifest):
            name = folder(pin)
            pins[key(pin)] = (name, (dep if scan == old else extra) / "raw" / name / "deplens.json.gz",
                              scan / "raw" / name / "osv.json.gz", scan / "raw" / name / "syft.json.gz")
    with (extra / "social/application-inventory.csv").open(newline="") as file:
        cohort = {tuple(row[:3]): (*pins[tuple(row[:3])], int(row[5]))
                  for row in list(csv.reader(file))[1:]}
    if len(cohort) != 11000:
        raise ValueError(f"wrong cohort size: {len(cohort)}")
    known, full = source_cache(args, cohort)
    with gzip.open(args.out / "cohort.jsonl.gz", "wt") as all_rows, \
         (args.out / "unresolved.jsonl").open("w") as unresolved, \
         (args.out / "delta.jsonl").open("w") as changes:
        for row in replay(args, cohort, known, full, before):
            line = json.dumps(row, ensure_ascii=True) + "\n"
            all_rows.write(line)
            if row["status"] != "resolved":
                unresolved.write(line)
            if row["added"] or row["lost"]:
                changes.write(line)
    print((args.out / "summary.json").read_text(), end="")


if __name__ == "__main__":
    main()
