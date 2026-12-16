from setuptools import setup

pins = {"http": "httpx>=0.27"}
core = {pins["http"]}
groups = {"cli": {"click==8.1.7"}, "db": {"sqlalchemy>=2"}}
dev = {*groups["cli"], "pytest>=8", *core}

setup(
    install_requires=list(core),
    extras_require={
        **{key: list(core | deps) for key, deps in groups.items()},
        "dev": list(dev),
    },
)
