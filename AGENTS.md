# Instructions for coding agents

This is the source of podstart, a `kubectl` plugin written in Go that shows a pod's startup cascade. It reads one pod and its events, and changes nothing in the cluster.

Read [CONTRIBUTING.md](CONTRIBUTING.md) before a change, and [SECURITY.md](SECURITY.md) before one that touches what the plugin requests or prints.

## When implementing

- **Security is non-negotiable.** Treat every input, cluster response, terminal string, RBAC boundary, dependency, parser and workflow permission as hostile: fail closed, enforce least privilege, stay read-only, avoid implicit trust, and cover security invariants with tests before finishing. Never relax a check, a sanitization rule, a permission or a workflow boundary to make a change pass.
- **Keep a running list of taste and design decisions.** Non-negotiable on every implementation task: while implementing, keep a running list of the taste and design decisions you run into that were not in the user's prompt, and output them at the end alongside the other options you considered for each one.

## Commits

- **Conventional Commits, always:** `type(scope): subject`, lower case, imperative. Types: `feat`, `fix`, `docs`, `ci`, `build`, `refactor`, `test`, `chore`. A body when the reason is not obvious from the diff.
- **One concern per commit.** Code, its tests, and the documentation that follows are separate commits, in that order.
- **No AI attribution.** No `Co-Authored-By` trailer, no "Generated with" line, in commits or pull requests. Commits carry the owner's name only.

## Pull requests and pushing

- **Big means a pull request:** a change to what the plugin does or prints, any change to `.github/` or `ci/`, a dependency beyond a patch release, a change to these rules. Documentation, a changelog entry and a one-line fix that CI covers may go straight to `main`.
- **Branch name:** `<type>/<short-description>`. **Title:** a Conventional Commit subject. **Body:** what changes, why, how it was checked, and what could not be checked.
- **The owner merges,** with **Rebase and merge**. An agent merges only when asked to, and only once CI is green.
- **Never force-push, never rewrite pushed history,** without being asked to in so many words.
- **Releases are the owner's.** A release is a tag `vX.Y.Z` on `main`; an agent never creates, moves or deletes a tag.

## Before pushing

```sh
test -z "$(gofmt -l .)"
go vet ./...
go tool staticcheck ./...
go test -cover ./...
go tool govulncheck ./...
go mod tidy -diff
```

- CI fails when the unit tests cover less than the README's coverage badge says. Raise the badge when they cover more; lower it only with a reason in the commit.
- After changing a workflow or a local action: `actionlint`, and `zizmor --offline .github/ ci/actions/` if available. CI runs both.
- CI also runs the plugin against a kind cluster, which needs Docker. Without it, say so.
- Say what you could not run. A check that was skipped is reported as skipped, not as passed.

## Rules of the code

- **Read-only.** The plugin gets a pod and lists its events, and needs no permission beyond `get` on pods and `list` on events. A new request is a change to `SECURITY.md` too.
- **What the cluster wrote is untrusted.** Every string that comes from an event or a condition goes through `printable` before it is printed.
- **The output is the interface.** A change to what the plugin prints changes the golden output in the tests, the example in `README.md` and `CHANGELOG.md`, together.
- **No dependency for a few lines.** client-go and the standard library cover most needs.
- **Comments explain why,** not what.

## Rules of the pipeline

- **Actions are pinned to a commit SHA,** with the version in a trailing comment. Checkouts set `persist-credentials: false`. Every job has a `timeout-minutes`. Permissions are read-only, except the job that publishes a release, which needs `contents: write` and runs no code of the repository.
- **Every tool version is followed by Dependabot.** Go tools are `tool` lines in `go.mod`. A linter that ships as an image runs as a local Docker action under `ci/actions/`, with its image pinned by tag and digest. Go's own version is the tag of `ci/actions/setup-go/Dockerfile`, which is never built. No version lives in a workflow variable.
- **Nothing that Dependabot follows goes under `.github/`,** apart from the `uses:` lines of the workflows. Dependabot finds the updates there, but its service refuses to open their pull requests.
- **YAML files start with `---`.**
- **A new check must be verified before it is added,** or reported as unverified. A check that turns CI red for no reason blocks every pull request.

## Documentation that moves with the code

- **`CHANGELOG.md`:** add a line when a user or a maintainer would notice the change. Sections in Keep a Changelog order (Added, Changed, Deprecated, Removed, Fixed, Security); each entry starts with **Plugin**, **Pipeline** or **Repo**; lines wrap at 80 columns.
- **A pull request dates its own release.** Its entries go under a new heading `## [x.y.z] - YYYY-MM-DD`, dated the day it is opened. A push straight to `main` adds its entry to the last dated release, without a new version. "Unreleased" stays empty. The Release workflow, started by hand from `main`, publishes the version at the top of the changelog and creates its tag.
- When behaviour changes, look for the sentence that describes it in `README.md`, `CONTRIBUTING.md` and `SECURITY.md`.
