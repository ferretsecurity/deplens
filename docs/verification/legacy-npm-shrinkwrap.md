# Legacy npm shrinkwrap verification

The built CLI was checked against `adobe/brackets` at
`d55ac606ac44e7169dbeaf959c9ed47dac6a6b9a`.
The baseline omitted all three shrinkwrap sources. After the change, each source
reports `present` and `complete`, with no diagnostics.

- `npm-shrinkwrap.json`: 837 tree nodes, 683 distinct name/version pairs emitted.
- `src/npm-shrinkwrap.json`: 81 tree nodes, 77 distinct pairs emitted.
- `src/extensions/default/JavaScriptCodeHints/npm-shrinkwrap.json`: 23 tree nodes, 23 distinct pairs emitted.

Every emitted pair matches the corresponding file's recursive dependency tree.
Repeated name/version pairs appear once. Different versions remain separate.
The benchmark's 706 project-absent rows are not an expected dependency total.

## Reproduce

Download the pinned Brackets source archive and extract it to `brackets`.
Build the baseline and changed revisions as separate binaries, then run each:

```sh
./deplens-before --json brackets > before.json
./deplens-after --json brackets > after.json
```

Run this comparison from the directory containing `brackets` and the JSON files:

```python
import json
from pathlib import Path

paths = [
    "npm-shrinkwrap.json",
    "src/npm-shrinkwrap.json",
    "src/extensions/default/JavaScriptCodeHints/npm-shrinkwrap.json",
]
before = {s["path"]: s for s in json.loads(Path("before.json").read_text())["sources"]}
after = {s["path"]: s for s in json.loads(Path("after.json").read_text())["sources"]}

for path in paths:
    expected = set()

    def walk(dependencies):
        nodes = 0
        for name, dependency in dependencies.items():
            expected.add((name, dependency.get("version", "")))
            nodes += 1 + walk(dependency.get("dependencies", {}))
        return nodes

    tree = json.loads((Path("brackets") / path).read_text())
    nodes = walk(tree["dependencies"])
    source = after[path]
    actual = [(d["name"], d.get("version", "")) for d in source["dependencies"]]
    assert path not in before, path
    assert source["analysis"] == {"presence": "present", "extraction": "complete"}
    assert not source.get("diagnostics"), path
    assert set(actual) == expected, path
    assert len(actual) == len(expected), path
    print(f"{path}: {nodes} tree nodes, {len(actual)} distinct pairs, exact match")
```
