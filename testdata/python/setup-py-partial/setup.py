from setuptools import setup

requirements = load_requirements()
setup(install_requires=requirements, extras_require={"test": ["pytest>=8"]})
