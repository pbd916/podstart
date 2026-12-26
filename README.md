# podstart

[![CI](https://img.shields.io/github/actions/workflow/status/pbd916/podstart/ci.yml?branch=main&label=CI&style=flat-square)](https://github.com/pbd916/podstart/actions/workflows/ci.yml)
[![Go 1.27.5](https://img.shields.io/badge/go-1.27.5-00ADD8?style=flat-square&logo=go&logoColor=white)](go.mod)
[![coverage 100%](https://img.shields.io/badge/coverage-100%25-00ADD8?style=flat-square)](.github/workflows/ci.yml)
[![license MIT](https://img.shields.io/badge/license-MIT-blue?style=flat-square)](LICENSE)

<!-- The Go and coverage badges are static. Change Go's with go.mod's go line. CI fails when the unit tests cover less than the coverage badge says: raise it when they cover more. -->

A `kubectl` plugin that shows a pod's startup cascade, step by step: what happened between the moment it was created and the moment it was ready, and how long each step took.

```console
$ kubectl podstart web-0
web-0  ready in 3s
     0s  PodScheduled               ▏
     0s  Initialized                ▏
     0s  PodReadyToStartContainers  ██████████ 1s
     1s  Pulling                    ▏
     1s  Pulled                     ████████████████████ 2s
     3s  Created                    ▏
     3s  Started                    ▏
     3s  ContainersReady            ▏
     3s  Ready                      ▏
```

Each row is a condition the pod reached or an event it went through. The first column shows when the previous step ended, and the bar shows how long it took to get from there to this one. Warnings print their message. A pod that never got ready shows everything up to now.

## Install

```sh
go install github.com/pbd916/podstart/cmd/kubectl-podstart@latest
```

`kubectl` runs any `kubectl-*` program on the `PATH` as a plugin. It takes the same connection flags as `kubectl`: `-n`, `--context`, `--kubeconfig`, `--as` and the rest. `go version -m "$(command -v kubectl-podstart)"` tells which version is installed. Prebuilt archives for Linux, macOS and Windows, with `checksums.txt`, are attached to each [GitHub release](https://github.com/pbd916/podstart/releases).

## Permissions

podstart only reads: `get` on pods and `list` on events, in the pod's namespace. It changes nothing in the cluster.

## Limits

- Kubernetes records conditions and kubelet events to the second, so a step shorter than a second shows as `0s`.
- Each time comes from the clock of whoever recorded it: the API server, the scheduler, the node's kubelet, and this machine for a pod that is not ready. A clock that is behind the others puts its steps before `0s`, or out of order.
- Events expire after an hour by default. Past that, only the pod's conditions are left.
- A condition keeps only its latest transition. For a pod that has restarted or gone unready since it started, the cascade ends at its latest readiness.
- A kubeconfig that logs in through the legacy `oidc` auth-provider fails with `no Auth Provider found for name "oidc"`: that provider writes refreshed tokens back to the kubeconfig, and podstart never writes it. An exec credential plugin, such as kubelogin, works.

## Contributing

[CONTRIBUTING.md](CONTRIBUTING.md) has the setup and the checks to run. Please report vulnerabilities privately, as [SECURITY.md](SECURITY.md) explains. The changes are in [CHANGELOG.md](CHANGELOG.md).

## Licence

[MIT](LICENSE).
