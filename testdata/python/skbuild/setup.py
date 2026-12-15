from skbuild import setup

setup(
    install_requires=["example-lib>=2"],
    extras_require={"docs": ["demo-docs==1.0"]},
)
