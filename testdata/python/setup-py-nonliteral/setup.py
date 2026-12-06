from setuptools import find_packages, setup as configure

common = ["requests>=2.31"]
dev = ["pytest>=8"]

extras = {"dev": dev}

configure(
    name="sample-package",
    install_requires=common,
    extras_require=extras,
)
