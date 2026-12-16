from setuptools import setup


def requirements():
    if use_config():
        return read_config()
    return ["click>=8", "packaging"]


setup(
    install_requires=requirements(),
    extras_require={"docs": [f"sphinx[docs]>={minimum},<{maximum}"]},
    setup_requires=["wheel=={}".format(version)],
    tests_require=["pytest>=%s" % release],
)
