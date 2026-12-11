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
