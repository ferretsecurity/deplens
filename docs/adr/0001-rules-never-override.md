# Rules never override each other

Teams add their own detectors and checks with an extension, and some want their detector to replace a built-in one.
We decided that a ruleset never replaces a definition: a duplicate detector ID or check ID is an error, and detectors have no priorities.
To replace a built-in detector, a team turns it off with `--disable-rule` and adds its own under a new ID.
So deplens never overrides a definition without telling the user ([#136](https://github.com/ferretsecurity/deplens/issues/136)).

## Considered options

- Replace a definition that has the same ID.
- Give detectors explicit priorities.
- Override single keys of a built-in rule.

[#136](https://github.com/ferretsecurity/deplens/issues/136) left all three out of scope.
