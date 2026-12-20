# Security

## Reporting a problem

Please report vulnerabilities privately, rather than in a public issue: use [GitHub security advisories](https://github.com/pbd916/podstart/security/advisories/new). You should get an answer within a week.

Only the latest release is supported.

## What is in scope

podstart runs on your machine, with your kubeconfig. It gets one pod, lists that pod's events and prints them. So the realistic problems are:

- a request other than those two, or your credentials sent anywhere but the API server your kubeconfig names;
- text from the cluster that reaches your terminal as an escape sequence: an event's reason, container and message are written by whoever may create events in the namespace;
- a dependency with a known vulnerability that the plugin's code reaches;
- a workflow that could run untrusted code with a token.

## What is already in place

- The plugin is read-only, and goes through client-go for authentication: it reads the kubeconfig and never writes it, logs it or stores a token.
- Non-printable characters in what it prints (control characters, bidirectional overrides, line and paragraph separators, and other format characters) become spaces, so that neither escape sequences nor display-spoofing characters reach the terminal. A unit test feeds it some.
- Every bar fits the chart: an event dated before the pod or long after it, by a clock that is off or on purpose, cannot crash the plugin or exhaust its memory. A unit test feeds it some.
- govulncheck on every push and pull request: a known vulnerability in code the plugin actually calls, in Go itself or in a dependency, fails CI.
- GitHub Actions pinned to commit SHAs, read-only permissions (only the release job, triggered on `v*` tags or manually from `main`, has `contents: write`, and it disables Go's cache), checkouts that keep no credentials, and actionlint and zizmor on the workflows.
- Weekly Dependabot updates of the Go modules, the actions, the linters' images and Go itself, with a seven-day cooldown.
