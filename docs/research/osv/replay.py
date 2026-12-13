#!/usr/bin/env python3
r"""Replay pinned OSV inventory gaps using two local DepLens binaries.

    WORK=/tmp/deplens-osv-5ce84b9f
    RX='(^|/)gradle\.lockfile$'
    python3 docs/research/osv/replay.py prepare --path "$RX" --source-root "$WORK/gradle"
    python3 docs/research/osv/replay.py compare --path "$RX" \
      --before "$WORK/base/deplens-eaacb696" --after /absolute/path/to/candidate \
      --out "$WORK/replay/gradle-run"
    # Next run: pass --previous "$WORK/replay/gradle-run/cumulative.jsonl"

Only prepare can fetch. Compare reads frozen inventories and cached sources
offline. Local source roots use HOST/REPO/COMMIT/RELATIVE_PATH. Each checkout
under --ghq-root is read from its pinned Git object without checking it out.
Use --context REGEX for extra frozen evidence paths, or --context-list JSONL
with host, repo, commit and path for explicit files such as include targets.
The default before inventory is historical-deplens.jsonl.gz. Supply an
authoritative --baseline JSONL[.gz] if using a different before snapshot.

summary.json reports counts, gain percentage and input hashes. details.jsonl lists pin results,
including unavailable files and before mismatches. gained.jsonl and
cumulative.jsonl use the frozen identity schema. Exit 1 rejects a comparison
with any regression. Unavailable inputs and unverifiable pins produce a
partial result. Gains are attributed only to pins with complete replay inputs.
"""

import argparse
from collections import defaultdict
from concurrent.futures import ThreadPoolExecutor
import gzip
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import tempfile
import time
from urllib.error import HTTPError, URLError
from urllib.parse import quote
from urllib.request import HTTPRedirectHandler, Request, build_opener


WORK = Path("/tmp/deplens-osv-5ce84b9f")
BENCH = Path.home() / ".t3/worktrees/deplens/japroc-0c5060a8-6075e454ec13d777/bench"
HOSTS = {"github": "github.com", "gitlab": "gitlab.com", "codeberg": "codeberg.org"}
MAX_BYTES = 32 * 1024 * 1024
PIN_FIELDS = ("host", "repo", "commit")
IDENTITY_FIELDS = PIN_FIELDS + ("ecosystem", "name", "version")

# Scoring from four-tool-11100/publish.py, matched-losses/compare.py and
# versions-2499/measure.py. Frozen coordinates are already normalized.
APPLICATION = set("""
cargo cocoapods composer conan conda erlang-otp gem golang hackage hex julia
lua-rocks luarocks maven npm nuget opam pub pypi r-package swift vcpkg
""".split())
IGNORE = {".git", "node_modules", ".venv", "venv", "vendor", ".tox", ".mypy_cache", ".pytest_cache"}
TYPES = {
    alias: canonical
    for canonical, aliases in {
        "npm": "bun pnpm yarn", "cargo": "rust-crate crates.io", "golang": "go go-module gomod",
        "nuget": "packages-props dotnet", "github": "github-action github-action-workflow",
        "gem": "bundler rubygems", "maven": "gradle java-archive pom",
        "pypi": "python uv pip poetry python-pkg pylock pipenv", "swift": "swifturl",
        "composer": "php-composer packagist", "pub": "dart-pub",
        "conda": "conda-environment", "cocoapods": "pod",
    }.items()
    for alias in aliases.split()
}


def coordinate(dependency):
    eco = (dependency.get("package_type") or "").lower()
    eco = TYPES.get(eco, eco)
    name = dependency.get("name")
    version = dependency.get("version") or dependency.get("version_constraint")
    if eco not in APPLICATION or not name or not isinstance(version, str):
        return None
    version = version.strip()
    if eco in {"pypi", "nuget", "composer", "swift"}:
        name = name.lower()
    if eco == "pypi":
        name = re.sub(r"[-_.]+", "-", name.split("[")[0])
        if version.startswith("==") and not version.startswith("==="):
            version = version[2:]
    if eco == "swift":
        name = re.sub(r"^https?://", "", name).removesuffix(".git")
    if eco in {"golang", "composer"}:
        version = re.sub(r"^v(?=\d)", "", version)
    version = re.sub(r"^={1,3}", "", version)
    if re.fullmatch(r"\[([^,\[\]]+)\]", version):
        version = version[1:-1]
    if not re.fullmatch(r"[vV]?\d[0-9A-Za-z._:+~!-]*", version):
        return None
    if re.search(r"(?:^|\.)[xX](?:$|\.)", version) or re.fullmatch(r"[0-9a-fA-F]{40}|[0-9a-fA-F]{64}", version):
        return None
    return eco, name, version


def jsonl(path):
    opener = gzip.open if path.suffix == ".gz" else open
    with opener(path, "rt", encoding="utf-8") as stream:
        for index, line in enumerate(stream, 1):
            try:
                yield json.loads(line)
            except ValueError as exc:
                raise ValueError(f"{path}:{index}: {exc}") from exc


def encoded(record):
    return json.dumps(record, sort_keys=True, ensure_ascii=True).encode()


def digest(data):
    return hashlib.sha256(data).hexdigest()


def file_digest(path):
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def write_file(path, data, *, immutable=False):
    path.parent.mkdir(parents=True, exist_ok=True)
    with tempfile.NamedTemporaryFile(dir=path.parent, delete=False) as stream:
        temporary = Path(stream.name)
        try:
            stream.write(data)
            stream.close()
            if immutable:
                try:
                    os.link(temporary, path)
                except FileExistsError:
                    pass
            else:
                temporary.replace(path)
        finally:
            temporary.unlink(missing_ok=True)


def write_jsonl(path, rows):
    write_file(path, b"".join(encoded(row) + b"\n" for row in rows))


def identify(row, fields=IDENTITY_FIELDS):
    return tuple(row[field] for field in fields)


def record(values, fields=IDENTITY_FIELDS, **extra):
    return dict(zip(fields, values, strict=True), **extra)


def relative_path(path):
    # Some original OSV runs recorded the scanner's absolute snapshot path.
    path = re.sub(r"^/tmp/(?:scaforgework|four-tool-[^/]+|main-[^/]+)/[^/]+/src/", "", path)
    path = path.removeprefix("./")
    if any(part in {"", ".", ".."} for part in path.split("/")) or "\x00" in path:
        raise ValueError(f"unsafe or unrecognized evidence path {path!r}")
    return path


def evidence_paths(row):
    paths = set()
    for evidence in row["evidence"]:
        path = evidence if isinstance(evidence, str) else (
            evidence.get("relative_path") or evidence.get("path")
        )
        if path:
            try:
                path = relative_path(path)
            except ValueError:
                # Keep unmappable paths selectable, so a replay can report them unresolved.
                pass
            if IGNORE.isdisjoint(path.split("/")[:-1]):
                paths.add(path)
    return paths


def selection(args):
    previous = {identify(row): row for path in args.previous for row in jsonl(path)}
    scopes = defaultdict(dict)
    remaining = set()
    carried = {}
    for row in jsonl(args.freeze / "historical-gap.jsonl.gz"):
        identity = identify(row)
        if identity in previous:
            carried[identity] = previous[identity]
            continue
        remaining.add(identity)
        pin = identity[:3]
        if args.pin.search("/".join(pin[:2])):
            matched = {path for path in evidence_paths(row) if args.path.search(path)}
            if matched:
                scopes[pin].setdefault(identity[3:], set()).update(matched)
    paths = {pin: set().union(*projects.values()) for pin, projects in scopes.items()}
    if args.context:
        for filename in ("osv.jsonl.gz", "historical-deplens.jsonl.gz"):
            for row in jsonl(args.freeze / filename):
                pin = identify(row, PIN_FIELDS)
                if pin in paths:
                    paths[pin].update(path for path in evidence_paths(row) if args.context.search(path))
    for filename in args.context_list:
        for row in jsonl(filename):
            pin = identify(row, PIN_FIELDS)
            if pin in paths:
                paths[pin].add(relative_path(row["path"]))
    return scopes, paths, remaining, carried


def raw_url(pin, path):
    host, repo, commit = pin
    if host not in HOSTS or not re.fullmatch(r"[0-9a-f]{40}|[0-9a-f]{64}", commit):
        raise ValueError(f"unsupported forge or non-full commit: {pin!r}")
    if not re.fullmatch(r"[A-Za-z0-9_.-]+(?:/[A-Za-z0-9_.-]+)+", repo):
        raise ValueError(f"invalid repository {repo!r}")
    relative_path(repo)
    repo, path = quote(repo), quote(relative_path(path))
    if host == "github":
        return f"https://raw.githubusercontent.com/{repo}/{commit}/{path}"
    if host == "gitlab":
        return f"https://gitlab.com/{repo}/-/raw/{commit}/{path}"
    return f"https://codeberg.org/{repo}/raw/commit/{commit}/{path}"


class NoRedirect(HTTPRedirectHandler):
    def redirect_request(self, *args, **kwargs):
        return None


def download(url, retries):
    request = Request(url, headers={"User-Agent": "deplens-osv-replay/1", "Accept-Encoding": "identity"})
    for attempt in range(retries + 1):
        try:
            with build_opener(NoRedirect()).open(request, timeout=20) as response:
                return bounded_read(response)
        except (HTTPError, URLError, TimeoutError) as exc:
            if isinstance(exc, HTTPError) and exc.code not in {408, 429, 500, 502, 503, 504}:
                raise
            if attempt == retries:
                raise
            time.sleep(2 ** attempt)


def bounded_read(stream):
    data = stream.read(MAX_BYTES + 1)
    if len(data) > MAX_BYTES:
        raise ValueError(f"source exceeds {MAX_BYTES} bytes")
    return data


def local_file(root, path):
    root = root.resolve()
    filename = root / path
    if filename.resolve() != filename or not filename.is_file():
        return None
    with filename.open("rb") as stream:
        return bounded_read(stream)


def from_git(root, pin, path):
    host, repo, commit = pin
    gitdir = root / HOSTS[host] / repo / ".git"
    if not gitdir.is_dir():
        return None
    env = {"PATH": os.defpath, "GIT_CONFIG_NOSYSTEM": "1", "GIT_CONFIG_GLOBAL": os.devnull,
           "GIT_NO_LAZY_FETCH": "1", "GIT_NO_REPLACE_OBJECTS": "1", "GIT_ALLOW_PROTOCOL": ""}

    def git(*args):
        return subprocess.run(
            ["git", "--git-dir", gitdir, "--literal-pathspecs", *args],
            env=env, capture_output=True, timeout=20,
        )

    entry = git("ls-tree", "-z", f"{commit}^{{commit}}", "--", path)
    if entry.returncode or not entry.stdout:
        return None
    mode, kind, oid = entry.stdout.split(b"\t", 1)[0].decode().split()
    if kind != "blob" or mode not in {"100644", "100755"}:
        return None
    size = git("cat-file", "-s", oid)
    if size.returncode:
        return None
    if int(size.stdout) > MAX_BYTES:
        raise ValueError(f"source exceeds {MAX_BYTES} bytes")
    blob = git("cat-file", "blob", oid)
    if blob.returncode == 0:
        return blob.stdout, {"method": "git-blob", "git_dir": str(gitdir.resolve()), "blob": oid}
    return None


def bench_sources(bench):
    investigations = bench / "versions-2499/investigations"
    pins_file = investigations.parent / "pins.json"
    if not pins_file.is_file():
        return {}, {}
    pins = {(p["repo"], p["sha"]): p for p in json.loads(pins_file.read_bytes())}
    manifest = investigations / "requirements/source-manifest.json"
    requirements = {}
    if manifest.is_file():
        for item in json.loads(manifest.read_bytes()):
            pin = pins[item["project"], item["sha"]]
            folder = f'{pin["host"]}-{pin["rank"]:04d}-{pin["repo"].replace("/", "--")}'
            root = investigations / "requirements/sources" / folder
            requirements[pin["host"], pin["repo"], pin["sha"], item["path"]] = (root, item["sha256"])
    return pins, requirements


def get_source(args, bench, pin, path, url):
    host, repo, commit = pin
    for root in args.source_root:
        source = root / host / repo / commit
        data = local_file(source, path)
        if data is not None:
            return data, {"method": "pinned-local", "source": str(source.resolve() / path)}
    if args.ghq_root:
        result = from_git(args.ghq_root, pin, path)
        if result is not None:
            return result
    pins, requirements = bench
    if (item := requirements.get((*pin, path))) is not None:
        root, expected_hash = item
        data = local_file(root, path)
        if data is not None and digest(data) == expected_hash:
            return data, {"method": "benchmark-manifest", "source": str(root / path)}
    if (repo, commit) in pins and pins[repo, commit]["host"] == host:
        root = args.bench / "versions-2499/investigations/conda/sources" / host / repo / commit
        data = local_file(root, path)
        if data is not None:
            return data, {"method": "benchmark-pinned-local", "source": str(root / path)}
        root = args.bench / "versions-2499/investigations/maven/sources" / repo.replace("/", "--")
        if (root / "pin.json").is_file():
            marker = json.loads((root / "pin.json").read_bytes())
            if (marker["host"], marker["repo"], marker["sha"]) == pin and path != "pin.json":
                data = local_file(root, path)
                if data is not None:
                    return data, {"method": "benchmark-pin-marker", "source": str(root / path)}
    if args.offline:
        raise FileNotFoundError("source unavailable offline")
    return download(url, args.retries), {"method": "public-raw"}


def cache_key(cache, pin, path):
    return cache / "refs" / (digest(encoded([*pin, path])) + ".json")


def load_cached(cache, pin, path):
    meta = json.loads(cache_key(cache, pin, path).read_bytes())
    blob = meta["sha256"]
    if identify(meta, PIN_FIELDS) != pin or meta["path"] != path or not re.fullmatch(r"[0-9a-f]{64}", blob):
        raise ValueError("invalid cache metadata")
    with (cache / "blobs" / blob).open("rb") as stream:
        data = bounded_read(stream)
    if len(data) != meta["bytes"] or digest(data) != blob:
        raise ValueError("cache content hash mismatch")
    return meta, data


def prepare_source(args, bench, task):
    pin, path = task
    fields = record(pin, PIN_FIELDS, path=path)
    try:
        url = raw_url(pin, path)
        fields["url"] = url
        ref = cache_key(args.cache, pin, path)
        if not ref.exists():
            data, provenance = get_source(args, bench, pin, path, url)
            blob = digest(data)
            metadata = dict(fields, sha256=blob, bytes=len(data), **provenance)
            write_file(args.cache / "blobs" / blob, data, immutable=True)
            write_file(ref, encoded(metadata) + b"\n", immutable=True)
            cached, _ = load_cached(args.cache, pin, path)
            if cached["sha256"] != blob:
                raise ValueError("conflicting source bytes from concurrent cache preparation")
            return cached
        return load_cached(args.cache, pin, path)[0]
    except (OSError, ValueError, subprocess.SubprocessError) as exc:
        return dict(fields, error=str(exc))


def run_cli(binary, root, paths, timeout):
    result = subprocess.run(
        [binary, "--json", root], cwd=root, env={"PATH": "", "GOMAXPROCS": "2"},
        capture_output=True, check=True, timeout=timeout,
    )
    document = json.loads(result.stdout)
    items = defaultdict(set)
    for source in document["sources"] or []:
        path = source["path"]
        if path not in paths or not IGNORE.isdisjoint(path.split("/")[:-1]):
            continue
        for dependency in source.get("dependencies") or []:
            if (identity := coordinate(dependency)) is not None:
                items[identity].add(path)
    return items


def inventory_rows(pin, items):
    for identity, paths in sorted(items.items()):
        yield record((*pin, *identity), evidence=[{"path": path} for path in sorted(paths)])


def compare_pin(args, pin, selected, paths, baseline):
    detail = record(pin, PIN_FIELDS, selected=len(selected), inputs=[], unavailable=[])
    with tempfile.TemporaryDirectory(prefix="deplens-replay-") as directory:
        before = Path(directory) / "before/src"
        after = Path(directory) / "after/src"
        before.mkdir(parents=True)
        after.mkdir(parents=True)
        for path in sorted(paths):
            try:
                if relative_path(path) != path:
                    raise ValueError(f"input path is not a normalized relative path: {path!r}")
                meta, data = load_cached(args.cache, pin, path)
                for root in (before, after):
                    target = root / path
                    target.parent.mkdir(parents=True, exist_ok=True)
                    target.write_bytes(data)
                detail["inputs"].append(meta)
            except (OSError, ValueError) as exc:
                detail["unavailable"].append({"path": path, "error": str(exc)})
        available = {meta["path"] for meta in detail["inputs"]}
        if available != paths:
            return dict(detail, status="unavailable"), [], 0
        try:
            actual = run_cli(args.before, before, available, args.timeout)
            candidate = run_cli(args.after, after, available, args.timeout)
        except (OSError, ValueError, KeyError, TypeError, AttributeError, subprocess.SubprocessError) as exc:
            return dict(detail, status="scan-error", error=str(exc)), [], 0
    expected = {identity: seen & available for identity, seen in baseline.items() if seen & available}
    if expected != actual:
        absent = {c: paths - actual.get(c, set()) for c, paths in expected.items()}
        unexpected = {c: paths - expected.get(c, set()) for c, paths in actual.items()}
        return dict(detail, status="baseline-mismatch",
                    absent=list(inventory_rows(pin, {c: p for c, p in absent.items() if p})),
                    unexpected=list(inventory_rows(pin, {c: p for c, p in unexpected.items() if p}))), [], 0
    losses = actual.keys() - candidate.keys()
    detail.update(status="verified", before=len(actual), after=len(candidate),
                  regressions=list(inventory_rows(pin, {identity: actual[identity] for identity in losses})))
    gains = candidate.keys() - actual.keys()
    gains &= selected.keys() - baseline.keys()
    return detail, list(inventory_rows(pin, {identity: candidate[identity] for identity in gains})), len(losses)


def compare(args, scopes, paths, remaining, carried):
    baseline_file = args.baseline or args.freeze / "historical-deplens.jsonl.gz"
    baseline = defaultdict(lambda: defaultdict(set))
    for row in jsonl(baseline_file):
        identity = identify(row)
        pin = identity[:3]
        if pin in paths:
            baseline[pin][identity[3:]].update(evidence_paths(row))
    details = []
    gains = {}
    losses = 0

    def replay(pin):
        return compare_pin(args, pin, scopes[pin], paths[pin], baseline.get(pin, {}))

    with ThreadPoolExecutor(args.jobs) as pool:
        for detail, found, lost in pool.map(replay, sorted(paths)):
            details.append(detail)
            gains.update((identify(row), row) for row in found)
            losses += lost
    if losses:
        gains.clear()
    cumulative = carried.keys() | gains.keys()
    write_jsonl(args.out / "gained.jsonl", (gains[identity] for identity in sorted(gains)))
    write_jsonl(args.out / "cumulative.jsonl", (
        gains[identity] if identity in gains else carried[identity] for identity in sorted(cumulative)
    ))
    write_jsonl(args.out / "details.jsonl", details)
    inputs = {args.freeze / "historical-gap.jsonl.gz", baseline_file, *args.context_list, *args.previous}
    if args.context:
        inputs.update(args.freeze / name for name in ("osv.jsonl.gz", "historical-deplens.jsonl.gz"))
    selected = sum(map(len, scopes.values()))
    unresolved = sum(detail["selected"] for detail in details if detail["status"] != "verified")
    status = "partial" if unresolved else "ok"
    if losses:
        status = "rejected"
    summary = {
        "status": status,
        "path": args.path.pattern, "pin": args.pin.pattern,
        "context": args.context.pattern if args.context else None,
        "pins": len(paths), "verified_pins": sum(detail["status"] == "verified" for detail in details),
        "selected": selected, "unresolved": selected if losses else unresolved,
        "remaining_before": len(remaining), "remaining_after": len(remaining) - len(gains),
        "gained": len(gains), "previous": len(carried), "cumulative": len(cumulative),
        "gained_pct": round(100 * len(gains) / len(remaining), 6) if remaining else 0,
        "regressions": losses,
        "inputs_sha256": {str(path): file_digest(path) for path in sorted(inputs)},
        "before": {"path": str(args.before), "sha256": file_digest(args.before)},
        "after": {"path": str(args.after), "sha256": file_digest(args.after)},
    }
    write_file(args.out / "summary.json", encoded(summary) + b"\n")
    print(encoded(summary).decode())
    return int(bool(losses))


def bounded_int(lower, upper):
    def parse(value):
        value = int(value)
        if not lower <= value <= upper:
            raise argparse.ArgumentTypeError(f"expected {lower} through {upper}")
        return value
    return parse


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    subcommands = parser.add_subparsers(dest="command", required=True)
    prepare = subcommands.add_parser("prepare", help="cache pinned sources")
    run = subcommands.add_parser("compare", help="compare two local binaries offline")
    for command in (prepare, run):
        command.add_argument("--freeze", type=Path, default=WORK / "freeze")
        command.add_argument("--cache", type=Path, default=WORK / "replay")
        command.add_argument("--path", type=re.compile, required=True, help="regex against relative OSV evidence paths")
        command.add_argument("--pin", type=re.compile, default=re.compile(""), help="optional host/repo regex")
        command.add_argument("--previous", type=Path, action="append", default=[], help="prior cumulative gains JSONL[.gz]")
        command.add_argument("--context", type=re.compile, help="regex against extra frozen evidence paths")
        command.add_argument("--context-list", type=Path, action="append", default=[], help="extra pin/path JSONL[.gz]")
        command.add_argument("--jobs", type=bounded_int(1, 8), default=4)
    prepare.add_argument("--source-root", type=Path, action="append", default=[])
    prepare.add_argument("--ghq-root", type=Path, default=Path.home() / "ghq")
    prepare.add_argument("--bench", type=Path, default=BENCH)
    prepare.add_argument("--offline", action="store_true")
    prepare.add_argument("--retries", type=bounded_int(0, 3), default=1)
    prepare.add_argument("--report", type=Path, help="optional source provenance and failure JSONL")
    for flag in ("before", "after", "out"):
        run.add_argument(f"--{flag}", type=Path, required=True)
    run.add_argument("--baseline", type=Path, help="authoritative baseline evidence JSONL[.gz]")
    run.add_argument("--timeout", type=bounded_int(1, 600), default=60)
    args = parser.parse_args()
    args.cache = args.cache.resolve()
    try:
        scopes, paths, remaining, carried = selection(args)
        if args.command == "compare":
            args.before = args.before.resolve(strict=True)
            args.after = args.after.resolve(strict=True)
            for binary in (args.before, args.after):
                if not binary.is_file() or not os.access(binary, os.X_OK):
                    raise ValueError(f"not an executable file: {binary}")
            return compare(args, scopes, paths, remaining, carried)
        bench = bench_sources(args.bench)
        tasks = ((pin, path) for pin in sorted(paths) for path in sorted(paths[pin]))
        with ThreadPoolExecutor(args.jobs) as pool:
            rows = list(pool.map(lambda task: prepare_source(args, bench, task), tasks))
        if args.report:
            write_jsonl(args.report, rows)
        failures = sum("error" in row for row in rows)
        print(json.dumps({"pins": len(paths), "files": len(rows), "unavailable": failures}))
        return 0
    except (OSError, ValueError, KeyError) as exc:
        parser.exit(2, f"replay: {exc}\n")


if __name__ == "__main__":
    sys.exit(main())
