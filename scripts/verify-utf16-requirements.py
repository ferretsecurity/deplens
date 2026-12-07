#!/usr/bin/env python3
"""Compare built CLIs on pinned UTF-16 requirements and UTF-8 equivalents.

Usage: python3 scripts/verify-utf16-requirements.py BEFORE_BINARY AFTER_BINARY
Downloads fixtures into a temporary directory. The CLIs themselves stay offline.
"""

import json
from pathlib import Path
import subprocess
import sys
import tempfile
from urllib.request import urlopen

CASES = [
    (
        "kaixindelele/ChatPaper",
        "f19b3a4510c24d49a14549a41de4ad4dd32dc6c1",
        "auto_survey/requirements.txt",
        202,
    ),
    (
        "spmallick/learnopencv",
        "541a1fbd66422de38629e8b42f074fed327e245d",
        "Local-VLM-Agents-in-Action-GUI-Automation-with-Moondream3-and-Gemini/requirements.txt",
        186,
    ),
]


def scan(binary, directory):
    result = subprocess.run(
        [str(binary), "--json", str(directory)], check=True, capture_output=True, text=True
    )
    sources = json.loads(result.stdout)["sources"]
    assert len(sources) == 1, sources
    return sources[0]


def pairs(source):
    return {
        (dep["name"], dep["version_constraint"])
        for dep in source["dependencies"]
        if dep.get("name") and dep.get("version_constraint")
    }


def main():
    before, after = [Path(arg).resolve() for arg in sys.argv[1:]]
    for repo, commit, path, expected in CASES:
        url = f"https://raw.githubusercontent.com/{repo}/{commit}/{path}"
        with urlopen(url, timeout=60) as response:
            original = response.read()
        assert original.startswith(b"\xff\xfe"), repo
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            original_dir, utf8_dir = root / "original", root / "utf8"
            original_dir.mkdir()
            utf8_dir.mkdir()
            (original_dir / "requirements.txt").write_bytes(original)
            (utf8_dir / "requirements.txt").write_text(
                original.decode("utf-16"), encoding="utf-8"
            )
            old = scan(before, original_dir)
            fixed = scan(after, original_dir)
            equivalent = scan(after, utf8_dir)
            assert fixed == equivalent, f"UTF-16/UTF-8 source mismatch: {repo}"
            assert scan(before, utf8_dir) == equivalent, f"UTF-8 changed: {repo}"
            missing = pairs(equivalent) - pairs(old)
            assert len(missing) == expected, (repo, len(missing), expected)
            assert pairs(fixed) - pairs(old) == missing
            print(f"{repo}@{commit}")
            print(f"  {path}")
            print(f"  name/version pairs: {len(pairs(old))} -> {len(pairs(fixed))}")
            print(f"  recovered {len(missing)} previously missing pairs")
            print("  full source equals UTF-8 equivalent; UTF-8 behavior unchanged")
            print(f"  extraction: {old['analysis']['extraction']} -> {fixed['analysis']['extraction']}")


if __name__ == "__main__":
    main()
