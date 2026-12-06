#!/usr/bin/env python3
"""Compare a built CLI with independent expectations from pinned root go.sum files.

Usage: python3 scripts/verify-go-sum.py /path/to/deplens [--baseline]
The optional baseline mode asserts the previous identification-only behavior.
Only this verification script downloads files. The CLI remains offline.
"""

import argparse
import json
from pathlib import Path
import subprocess
import tempfile
from urllib.request import urlopen

CASES = {
    "portainer/portainer": "2c373dfafb6f1304d65ca3d7567fa33c53447a5f",
    "gravitational/teleport": "1283425b60ec5f60d509ba4c791183d452923ff7",
}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binary", type=Path)
    parser.add_argument("--baseline", action="store_true")
    args = parser.parse_args()
    binary = args.binary.resolve()
    for repo, commit in CASES.items():
        url = f"https://raw.githubusercontent.com/{repo}/{commit}/go.sum"
        with urlopen(url, timeout=60) as response:
            content = response.read()
        # Independent oracle: tokenize every checksum row and remove only the
        # version's /go.mod suffix, without sharing Go parser or validation code.
        expected = set()
        for line in content.decode().splitlines():
            if not line.strip():
                continue
            name, version, checksum = line.split()
            assert checksum, line
            expected.add((name, version.removesuffix("/go.mod")))
        with tempfile.TemporaryDirectory(prefix="deplens-go-sum-") as temp:
            root = Path(temp)
            (root / "go.sum").write_bytes(content)
            output = subprocess.check_output([str(binary), "--json", temp], text=True)
            sources = json.loads(output)["sources"]
            assert len(sources) == 1, sources
            source = sources[0]
            assert source["path"] == "go.sum" and source["detector"] == "go-sum", source
            assert source["form"] == "checksum-file", source
            assert source["roles"] == ["integrity"], source
            deps = source.get("dependencies", [])
            actual = {(dep["name"], dep["version"]) for dep in deps}
            assert len(actual) == len(deps), "duplicate module/version references"
            if args.baseline:
                assert not actual and source["analysis"] == {
                    "presence": "unknown", "extraction": "unsupported"
                }, source
            else:
                assert source["analysis"] == {
                    "presence": "present", "extraction": "complete"
                }, source
                assert not source.get("diagnostics"), source
                assert all(dep["package_type"] == "golang" for dep in deps), deps
                assert actual == expected, {
                    "missing": sorted(expected - actual),
                    "unexpected": sorted(actual - expected),
                }
            print(f"{repo}@{commit}: expected={len(expected)} extracted={len(actual)} "
                  f"missing={len(expected - actual)} unexpected={len(actual - expected)}")


if __name__ == "__main__":
    main()
