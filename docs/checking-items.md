# Checking Items

## PPU XID (dmesg checker)

Watches kernel logs for `[alixpu] ... Xid (<PCI>): <code>` records and grades by XID code:

| Severity | Repair policy | Example XIDs |
|---|---|---|
| critical | Card lost; cold reboot (BMC) | 16257 |
| high | Device reset: 384, 386, 3467, 8576, 16256; ECC class: 642, 1154, 1665, 1922, 3464, 3468, 3713, 3717, 4997, 5005; interconnect class: 1157, 3470, 3471, 3479, 3718, 3719, 3971, 3972, 4224-4227, 4480, 4481 |
| none | Transient; restart the workload. Event only. | all other defined XIDs |

Item names look like `PpuXid<Code>Error` (e.g. `PpuXid16257Error`). By default only an Event is emitted (no Node Condition).

## Hardware health (hgml checker)

| Item | Meaning |
|---|---|
| PpuDeviceLost | Fewer devices enumerated by the management library than present on the node (card lost) |
| PpuDeviceAccessErr | Unknown error while acquiring the device handle |
| PpuPowerCableErr | Insufficient device power |
| PpuResetRequired | The device requires a reset |
| PpuEccModeNotEnabled | ECC mode is not enabled |
| PpuEccUncorrectedErr | Uncorrectable ECC errors present (volatile counter > 0) |
| PpuPendingRetiredPages | Pending retired pages exist |
| PpuRemappingRowsFailed | Row remapping failed (meets RMA criteria) |
| PpuRemappingRowsRequireReset | Row remapping pending; a reset is required |
| PpuTempIsHigh | Temperature above threshold (default 100°C, configurable via item args) |
| PpuPcieLinkWidthDegraded | PCIe link width degraded |
| PpuHWSlowdown / PpuHWThermalSlowdown / PpuHWPowerBrakeSlowdown | HW slowdown / thermal slowdown / power-brake slowdown |
| PpuIcnLinkStateErr | ICN link not in the enabled state |
| PpuFabricUnhealthy | Fabric health summary abnormal |

Collection notes: per-memory-location ECC counters are available for DRAM only (other locations report not-supported and are skipped); ICN error counters are not supported — ICN failures are covered by the interconnect-class PPU XID codes.

## Kernel module (kernel checker)

| Item | Meaning |
|---|---|
| AlixpuKernelModuleMismatch | alixpu.ko exists under an old kernel directory but not under the running kernel's (driver unavailable after a kernel upgrade) |

## Resource capacity (k8snode checker)

| Item | Meaning |
|---|---|
| PpuResourceMismatch | Node PPU extended resource capacity is less than the actual device count, or allocatable is less than capacity (debounced: 60s recheck, 10s warmup) |

## Adding a custom checking item

1. Define a `CheckingItem` in `pkg/checking/` (name, type, notification policy, isolation policy, repair actions) and register it in `registry.go`.
2. Implement the checker under `pkg/checkers/` (see the interface in `pkg/framework/checker.go`) and register it in `pkg/checkers/init.go`.
