from conan import ConanFile

class App(ConanFile):
    requires = (
        "lib/1.0@org/stable#abc123",  # recipe revision
        "util/2",
    )
