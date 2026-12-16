from setuptools import setup

checks = ["pytest>=8", "shared==1"]
setup(setup_requires=("wheel>=0.42", "shared==1"), tests_require=checks)
