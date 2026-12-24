from setuptools import setup

requirements = ["httpx>=0.27"] + platform_requirements
options = {
    "name": "sample",
    "install_requires": requirements,
    "extras_require": {"docs": ["sphinx"] + more_docs},
    "tests_require": ["pytest==8.3.2"],
}
setup(**options)
