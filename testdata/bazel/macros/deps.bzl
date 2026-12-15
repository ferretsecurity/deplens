load("@bazel_tools//tools/build_defs/repo:http.bzl", "http_archive")

def repositories():
    if not native.existing_rule("demo"):
        http_archive(
            name = "demo",
            urls = ["https://github.com/example/demo/archive/v2.0.0.tar.gz"],
        )
