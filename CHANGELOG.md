# Changelog

Notable changes to podstart. Kept by hand: it records what a user or a
maintainer would notice, not every commit.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and
versions follow [Semantic Versioning](https://semver.org/spec/v2.0.0.html). A
release is a tag `vX.Y.Z` on `main`, which is what `go install …@latest`
installs. Before 1.0.0, a minor version may change what the plugin prints.

Each entry starts with the part of the repository it concerns: **Plugin** is
what a user runs, **Pipeline** is CI, **Repo** is everything around them.

## [Unreleased]

## [0.1.4] - 2026-12-27

### Changed

- **Pipeline.** The Release workflow, started by hand, publishes the version at
  the top of this file. It no longer picks the number, nor commits to `main`.
  Each pull request dates its own version, and nothing waits under "Unreleased".

## [0.1.3] - 2026-12-27

### Security

- **Plugin.** Error messages go through `printable` too: the text of an API
  server's error could send escape sequences to the terminal.
- **Pipeline.** A release is tested and built in a job with a read-only token,
  and published by a second one that runs no Go code. Code in a dependency can
  no longer reach the token that writes to the repository.

## [0.1.2] - 2026-12-20

### Added

- **Pipeline.** Pushing a `vX.Y.Z` tag validates the matching `CHANGELOG.md`
  section, builds static archives for Linux, macOS and Windows with SHA-256
  checksums, and publishes the GitHub Release.

### Fixed

- **Plugin.** Events that omit both `firstTimestamp` and `eventTime` fall back
  to `lastTimestamp` and then `metadata.creationTimestamp`; events or
  conditions with no timestamp at all are skipped instead of placed in year
  0001.
- **Plugin.** Scaling a step's bar no longer overflows `time.Duration` when a
  clock or event timestamp is more than ~9.75 years off.

### Security

- **Plugin.** `printable` now replaces all non-printable Unicode characters
  (including bidirectional overrides, line and paragraph separators, and
  other format characters), and also sanitizes the pod name.

## [0.1.1] - 2026-12-14

### Changed

- **Plugin.** `--help` prints to stdout. A flag it does not know fails like
  any other error, as in `kubectl`: one `error:` line on stderr, and exit
  status 1 instead of 2.
- **Repo.** The unit tests run the plugin against a fake API server, and its
  main in a process of its own, so the coverage badge, and the floor that CI
  holds, rise from 63% to 100%.

## [0.1.0] - 2026-12-13

### Added

- **Plugin.** `kubectl podstart POD` prints a pod's startup cascade: its
  conditions and events in the order they happened, each with the time it took
  since the one before, up to the moment the pod was ready. It takes the same
  connection flags as `kubectl`.
- **Pipeline.** CI formats, vets, lints, tests and audits the code on every
  push and pull request, runs the plugin through `kubectl` against a kind
  cluster, and lints the workflows. Dependabot follows the Go modules, the
  actions, the linters and Go itself.
- **Pipeline.** CI fails when the unit tests cover less than the README's
  coverage badge says.
- **Repo.** A licence, a contribution guide, a security policy, issue and pull
  request templates, and the rules for coding agents.

### Security

- **Plugin.** Control characters in an event's text become spaces, so that an
  event cannot send an escape sequence to the terminal.
- **Plugin.** Every bar fits the chart, so that a step dated before the pod's
  creation or after the end, by a clock that is off or by whoever wrote the
  event, cannot crash the plugin or exhaust its memory.
