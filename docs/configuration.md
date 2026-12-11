# Configuration

## Command-line flags

| Flag | Description | Default |
|---|---|---|
| `--Checker` | Enabled checkers | `all` |
| `--LogLevel` | Log verbosity (klog v-level; 8 enables hgml call tracing) | `0` |
| `--SqliteDBPath` | Local state DB path | `/etc/node-problem-detector-for-sail/db/db.sqlite3` in the deployment |
| `--ReportFile` | Diagnostic report output path | `reports/diagnostic-report.json` in the same directory |
| `--ConfigPath` | Checking item override config file | the ConfigMap mount point |
| `--dmesg.CheckInterval` | dmesg check interval (seconds) | `15` |
| `--dmesg.ResetLogBySystemReboot` | Reset the log baseline after a system reboot | `true` |
| `--hgml.CheckInterval` | hgml check interval (seconds, min 60) | `120` |
| `--hgml.LibPath` | libhgml.so search path (repeatable) | `/usr/lib64,/usr/lib` |
| `--hgml.InitialDelaySeconds` | Delay before the first detection (seconds) | `0` |
| `--kernel.CheckInterval` | kernel check interval (seconds) | `600` |
| `--kernel.ModulesBasePath` | Kernel modules root directory | `/host/usr/lib/modules` |
| `--k8snode.CheckInterval` | k8snode check interval (seconds) | `600` |
| `--k8snode.ResourceName` | PPU extended resource name (empty skips the resource check) | `""` |
| `--k8snode.DevicePluginProcesses` | Device plugin process names | `ppu-device-plugin` |

## Checking item overrides (ConfigMap)

The Helm `checkingItems` value is rendered into a ConfigMap mounted as `config.yaml`. Items can be overridden per node via label selectors:

```yaml
items:
  - name: PpuXid2703Error      # checking item name (registered name)
    enabled: true
    selector:                   # node label selector (optional)
      - key: kubernetes.io/hostname
        operator: In
        values: ["node-1"]
    actions:
      event:
        enabled: true           # emit a Kubernetes Event
      condition:
        enabled: false          # set a Node Condition
    args:                       # per-item args (e.g. temperature threshold)
      threshold: "90"
```

When `enabled` is false, the item is skipped at the collection layer (no calls are made and nothing is reported).

## Environment variables

| Variable | Description |
|---|---|
| `HGML_LIB_PATH` | Explicit libhgml.so path (takes precedence over search paths) |
| `ALIXPU_DRIVER_PROC_PATH` | Override the alixpu procfs directory (testing only) |
| `NODE_NAME` | Current node name (injected by the DaemonSet via the downward API) |
| `DEBUG_LOG_FILE` | Debug log output file |
