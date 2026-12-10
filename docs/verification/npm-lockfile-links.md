# npm lockfile link verification

The built CLI was checked against the root lockfile in
[eclipse-theia/theia at 8a9ee7fc739ad8a7e0d7c02d09ff843e1c87ba0b](https://github.com/eclipse-theia/theia/blob/8a9ee7fc739ad8a7e0d7c02d09ff843e1c87ba0b/package-lock.json).
The decompressed file's SHA-256 is
`b484d6aec103281a528212f3f33ac7b244be6c60dd5a57dde3ab96f799354517`.
The baseline is Deplens `ee09f339`.

All 110 installed links gain their target versions. Distinct name/version pairs
increase from 1,770 to 1,880. Every other dependency reference is unchanged.
The source remains `present` and `complete`, with no diagnostics.
Unnamed targets retain their install names, including Theia's sample plugins.

For `@theia/core`, the CLI emits these complete dependency objects before and
after the fix:

```json
{"package_type":"npm","raw":"@theia/core","name":"@theia/core"}
```

```json
{"package_type":"npm","raw":"@theia/core@1.77.0","name":"@theia/core","version":"1.77.0"}
```

## Reproduce

Save the pinned root lockfile as `theia/package-lock.json` in an otherwise empty
directory. Build the baseline and changed revisions as separate binaries:

```sh
./deplens-before --json theia > before.json
./deplens-after --json theia > after.json
```

Run this comparison from the directory containing `theia` and the JSON files:

```python
import hashlib
import json
from pathlib import Path

data = Path("theia/package-lock.json").read_bytes()
assert hashlib.sha256(data).hexdigest() == "b484d6aec103281a528212f3f33ac7b244be6c60dd5a57dde3ab96f799354517"
packages = json.loads(data)["packages"]
links = {
    path.removeprefix("node_modules/"): packages[pkg["resolved"]]
    for path, pkg in packages.items() if pkg.get("link")
}
before = json.loads(Path("before.json").read_text())["sources"][0]
after = json.loads(Path("after.json").read_text())["sources"][0]
assert before["path"] == after["path"] == "package-lock.json"
assert before["analysis"] == after["analysis"] == {"presence": "present", "extraction": "complete"}
assert not before.get("diagnostics") and not after.get("diagnostics")
assert len(before["dependencies"]) == len(after["dependencies"])
changed = 0
for old, new in zip(before["dependencies"], after["dependencies"]):
    target = links.get(old["name"])
    if target is None:
        assert old == new
        continue
    changed += 1
    expected = dict(old, raw=old["name"] + "@" + target["version"],
                    name=target.get("name", old["name"]), version=target["version"])
    if expected["name"] != old["name"]:
        expected["attributes"] = {"declared_name": old["name"]}
    assert new == expected
old_pairs = {(d["name"], d["version"]) for d in before["dependencies"] if d.get("version")}
new_pairs = {(d["name"], d["version"]) for d in after["dependencies"] if d.get("version")}
expected_pairs = {(pkg.get("name", name), pkg["version"]) for name, pkg in links.items()}
assert changed == len(links) == 110
assert new_pairs - old_pairs == expected_pairs and not old_pairs - new_pairs
assert len(old_pairs) == 1770 and len(new_pairs) == 1880
print("110 link targets match; all other references unchanged")
```
