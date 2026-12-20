from setuptools import setup

base = {"requests>=2"}
extra = {"urllib3==2.0.0"}
tests = ("pytest",)

if __name__ == "__main__":
    setup(install_requires=list(base | extra), extras_require={"test": tests})
