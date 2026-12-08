#!/usr/bin/env python3
"""Compare a built CLI with all package entries in pinned pylock files.

Usage: python3 scripts/verify-pylock.py /path/to/deplens [--baseline]
Only this script downloads files. The CLI remains offline.
"""

import argparse
from collections import Counter
import json
from pathlib import Path
import subprocess
import tempfile
import tomllib
from urllib.request import urlopen

CASES = [
    ("python/cpython", "c76d734c1dbcce724cb570a541688406c28ad347", "Doc/pylock.toml", "https://raw.githubusercontent.com"),
    ("pydantic/pydantic", "10737eebc71a7d079cbd8f8522315c912e89a029", ".github/actions/people/pylock.toml", "https://raw.githubusercontent.com"),
    ("pydantic/pydantic", "10737eebc71a7d079cbd8f8522315c912e89a029", ".github/pyodide/pylock.314.toml", "https://raw.githubusercontent.com"),
    ("fediverse/fep", "1c633606c49e680bcb0ad1008630553601d52646", "fep/d8c8/implementation/pylock.toml", "https://codeberg.org"),
]


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binary", type=Path)
    parser.add_argument("--baseline", action="store_true")
    args = parser.parse_args()
    binary = args.binary.resolve()
    for repo, commit, path, host in CASES:
        ref = f"raw/commit/{commit}" if host == "https://codeberg.org" else commit
        url = f"{host}/{repo}/{ref}/{path}"
        with urlopen(url, timeout=60) as response:
            content = response.read()
        packages = tomllib.loads(content.decode())["packages"]
        expected = Counter((package["name"], package.get("version")) for package in packages)
        with tempfile.TemporaryDirectory(prefix="deplens-pylock-") as temp:
            root = Path(temp)
            target = root / path
            target.parent.mkdir(parents=True)
            target.write_bytes(content)
            output = subprocess.check_output([str(binary), "--json", temp], text=True)
            sources = json.loads(output)["sources"]
            if args.baseline:
                assert not sources, sources
                actual = Counter()
            else:
                assert len(sources) == 1, sources
                source = sources[0]
                assert source["detector"] == "python-pylock" and source["path"] == path, source
                assert source["form"] == "lockfile", source
                assert source["roles"] == ["resolution", "integrity"], source
                assert source["analysis"] == {"presence": "present", "extraction": "complete"}, source
                assert not source.get("diagnostics"), source
                deps = source["dependencies"]
                actual = Counter((dep["name"], dep.get("version")) for dep in deps)
                assert all(dep["package_type"] == "pypi" and dep["raw"] == dep["name"]
                           and dep["source_group"] == "packages.name" for dep in deps), deps
                assert actual == expected, {
                    "missing": list((expected - actual).elements()),
                    "unexpected": list((actual - expected).elements()),
                }
            print(f"{repo}@{commit} {path}: entries={len(packages)} "
                  f"extracted={sum(actual.values())} missing={sum((expected - actual).values())} "
                  f"unexpected={sum((actual - expected).values())}")


if __name__ == "__main__":
    main()
