# node-problem-detector-for-sail

A PPU (accelerator) node health monitoring component that runs as a Kubernetes DaemonSet. It detects hardware and driver health issues on PPU devices and reports them via Node Conditions and Kubernetes Events.

## Features

- **PPU XID detection**: watches kernel logs (kmsg) for `[alixpu]` XID errors and reports them with per-code severity grading (device reset / node reboot / card-lost repair policies are built into the checking item definitions).
- **Hardware health checks** (hgml checker): temperature, ECC mode and error counters, pending retired pages, row remapping, PCIe link width, clock throttle events, ICN link state, and fabric health.
- **Kernel module check** (kernel checker): whether the alixpu kernel module matches the running kernel (driver unavailable after a kernel upgrade).
- **Resource capacity check** (k8snode checker): whether the node's PPU extended resource capacity/allocatable matches the actual device count (resource name is configurable).
- **Isolation hints**: checking items carry isolation policy and repair action metadata for upstream consumers.

## Quick Start

### Build

```bash
# Local build (linux/amd64)
make build

# Multi-arch build via docker buildx
make docker-build-linux-amd64
```

### Deploy

```bash
helm install node-problem-detector-for-sail deployments/helm/node-problem-detector-for-sail \
  -n kube-system \
  --set image.repository=<your-registry>/node-problem-detector-for-sail \
  --set image.tag=<tag> \
  --set k8snode.resourceName=<the PPU extended resource name on your cluster>
```

See [docs/installation.md](docs/installation.md) for details.

## Container images

GitHub Actions (`.github/workflows/release-docker.yml`) builds the image and
publishes it to `ghcr.io/flytiger-eco/node-problem-detector-for-sail`:

- only the `main` branch and `v*` release tags pointing at main commits can
  publish images; manual `workflow_dispatch` runs are restricted to `main`
- every publish stamps exactly one immutable tag `<base-version>-<short-sha>`
  (e.g. `v0.5.12-0567a85`), where the base version is the nearest git tag or,
  when no tag exists yet, `version.txt`; release tags are never overwritten
- pull requests run a build-only check; require the `build` status check in
  the branch protection rule for `main` so a failing image build blocks
  merging

Pushing a `vX.Y.Z` tag additionally packages the Helm chart (stamped with the
exact image from the same run) and publishes it as an OCI artifact:

```bash
helm install npd oci://ghcr.io/flytiger-eco/helm-charts/node-problem-detector-for-sail --version X.Y.Z
```

The same tarball is also attached to the GitHub Release `vX.Y.Z` for manual
downloads.

The final image stage runs `apt-get upgrade -y`. Every image must pass a
Trivy scan (no fixable CRITICAL/HIGH vulnerabilities) before it is published.

## Checking Items & Configuration

- Checking item reference and grading policy: [docs/checking-items.md](docs/checking-items.md)
- Runtime flags and ConfigMap overrides: [docs/configuration.md](docs/configuration.md)
- Admin API (manual resolve / log level): [docs/admin-api.md](docs/admin-api.md)

## Development

```bash
# Unit tests (same as CI)
go test -gcflags="all=-l" -v -count=1 ./pkg/... ./specs/...

# Adding a new checking item or a custom checker:
# see docs/checking-items.md and pkg/framework/checker.go
```

## License

node-problem-detector-for-sail is a PPU node health monitoring tool developed by flytiger and licensed under the Apache License (Version 2.0).
This product contains various third-party components under other open source licenses.
See the NOTICE file for more information.
