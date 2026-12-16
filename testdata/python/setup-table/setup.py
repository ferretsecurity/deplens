import re
from setuptools import setup

_deps = ["httpx>=0.26", "pytest>=8", "unused==3"]
deps = {b: a for a, b in (re.findall(r"^(([^!=<>~ ]+)(?:[!=<>~ ].*)?$)", x)[0] for x in _deps)}

def deps_list(*pkgs):
    return [deps[pkg] for pkg in pkgs]

runtime = [deps["httpx"]]
groups = {}
groups["test"] = deps_list("pytest")
if __name__ == "__main__":
    version = "1.0"
    setup(install_requires=list(runtime), extras_require=groups)
