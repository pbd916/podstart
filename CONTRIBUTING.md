# Contributing

podstart is a small tool, and most changes are mine. Bug reports are welcome all the same, with the output that looked wrong, and so are fixes.

By taking part, you agree to the [code of conduct](CODE_OF_CONDUCT.md). Report a vulnerability privately, as [SECURITY.md](SECURITY.md) says, not in an issue.

## Setup

Go 1.27.5 or newer; an older Go downloads it by itself. Building and testing need nothing else. Running the plugin needs a cluster and a kubeconfig.

```sh
go build -o kubectl-podstart ./cmd/kubectl-podstart   # kubectl-podstart.exe on Windows
PATH="$PWD:$PATH" kubectl podstart POD
```

## Before opening a pull request

Big changes go through a pull request, merged with **Rebase and merge**. [AGENTS.md](AGENTS.md#pull-requests-and-pushing) says what counts as big.

```sh
test -z "$(gofmt -l .)"      # formatting
go vet ./...
go tool staticcheck ./...
go test -cover ./...         # at least the README's coverage badge
go tool govulncheck ./...    # known vulnerabilities in what the code calls
go mod tidy -diff            # go.mod and go.sum are tidy
```

CI runs the same checks, and fails when the unit tests cover less than the README's coverage badge says: raise the badge when they cover more. Then it builds the plugin and runs it through `kubectl` against a kind cluster, on a pod with an init container. That job needs Docker. Its steps are in [.github/workflows/ci.yml](.github/workflows/ci.yml) if you want to run it by hand against a cluster of your own.

The unit tests compare the plugin's whole output with what is expected. A change to what it prints changes them, the example in the README and the changelog, together.

## Conventions

- **Read-only.** The plugin gets one pod and lists its events. It never writes to the cluster, and needs no permission beyond those two.
- **What the cluster wrote is untrusted.** Event text goes through `printable` before it reaches the terminal.
- **Comments explain why.** The code says what it does. A comment earns its place by recording the reason for a non-obvious choice.
- **Actions are pinned to a commit SHA**, with the version in a trailing comment. Dependabot keeps both current, and Go's version too, in `ci/actions/setup-go/Dockerfile`.
- **The changelog is kept by hand.** A pull request that a user or a maintainer would notice dates its own release (`## [x.y.z] - YYYY-MM-DD`) in [CHANGELOG.md](CHANGELOG.md). A push straight to `main` adds its entry to the last dated release. "Unreleased" stays empty.

## Commit messages

[Conventional Commits](https://www.conventionalcommits.org/en/v1.0.0/): `type(scope): subject`, with a short imperative subject in lower case and a body when the reason is not obvious from the diff. One concern per commit.

| Type       | For                                         |
| ---------- | ------------------------------------------- |
| `feat`     | Something a user can see or use             |
| `fix`      | A bug, in the plugin or in the pipeline     |
| `docs`     | Documentation only                          |
| `ci`       | Workflows and their configuration           |
| `build`    | Dependencies and build tooling              |
| `refactor` | Same behaviour, different code              |
| `test`     | Tests only                                  |
| `chore`    | Everything else                             |

Dependabot follows the same scheme: `build(deps):` and `ci(deps):`.

## Coding agents

[AGENTS.md](AGENTS.md) holds the rules for coding agents working in this repository: how to commit and push, what they must never do by themselves, and the conventions of the code. `CLAUDE.md` imports it for Claude Code. A convention that changes here changes there too.
