# deplens never runs project code

Some dependency sources are programs, for example `build.gradle`, `setup.py`, `Podfile`, and `mix.exs`, and they can compute their dependencies when they run.
We decided that deplens reads these files as text and extracts only what it finds without running them.
Running them would run code that the project controls, with access to the filesystem, the environment, caches, and the network ([#121](https://github.com/ferretsecurity/deplens/issues/121)).

## Considered options

- Run the tool of each ecosystem, for example Gradle, Bundler, CocoaPods, or Mix, to get the complete dependency list.

## Consequences

A scan of an untrusted repository runs none of its code.
When a file computes a dependency list, the report can miss those dependencies.
Some analyzers report the gap as a diagnostic, for example [`python-call-incomplete`](../json-output.md#diagnostic-codes).
