load("@rules_jvm_external//:defs.bzl", "maven_install")
load("@bazel_tools//tools/build_defs/repo:http.bzl", "http_archive")

def dependencies():
    maven_install(artifacts = ["org.example:core:jar:tests:1.0"])
    http_archive(name = "demo", url = "https://github.com/example/demo/archive/v1.zip")
