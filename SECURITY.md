# Security policy

Use this policy to report a security vulnerability in deplens and to learn how reports are handled.

## Report a vulnerability

Report vulnerabilities privately through GitHub private vulnerability reporting at <https://github.com/ferretsecurity/deplens/security/advisories/new>.
Public issues are visible to everyone, so use the private channel.

Include:

- The deplens version. To print it, run `deplens --version`.
  If your version does not have this flag, run `go version -m "$(command -v deplens)"` and read the `mod` line.
- Steps to reproduce the issue
- The impact you observed

## Response

The maintainers listed in [MAINTAINERS.md](MAINTAINERS.md) respond as soon as they can.

## Supported versions

Security fixes go into the next release. Upgrade to the latest release to get them.

| Version | Supported |
|---------|-----------|
| Latest release | Yes |
| Earlier releases | No |
