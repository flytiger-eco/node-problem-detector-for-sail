# Installation

## Prerequisites

- A Kubernetes cluster with PPU nodes (the alixpu driver loaded; `/proc/driver/alixpu/ppus` present).
- The component image available in a registry reachable from the cluster.

## Deploy with Helm

```bash
helm install node-problem-detector-for-sail deployments/helm/node-problem-detector-for-sail \
  -n kube-system \
  --set image.repository=<registry>/node-problem-detector-for-sail \
  --set image.tag=<tag> \
  --set k8snode.resourceName=<the PPU extended resource name on your cluster>
```

### Key values

| Value | Description | Default |
|---|---|---|
| `image.repository` / `image.tag` | Image reference | see values.yaml |
| `checkers` | Enabled checkers | `dmesg,hgml,kernel,k8snode` |
| `logLevel` | Log verbosity (klog v-level; 8 enables hgml call tracing) | `0` |
| `k8snode.resourceName` | PPU extended resource name (empty disables the resource check) | `""` |
| `k8snode.devicePluginProcesses` | Device plugin process names | `ppu-device-plugin` |
| `hgml.libPaths` | libhgml.so search paths (host view) | `/host/usr/lib64,/host/usr/lib` |
| `kernel.modulesBasePath` | Kernel modules root directory | `/host/usr/lib/modules` |
| `affinity` | Node affinity (empty by default; set to restrict to your PPU nodes) | `{}` |
| `checkingItems` | Checking item overrides (rendered into the ConfigMap) | `[]` |

### Restricting to PPU nodes

No platform labels are bound by default. Configure affinity with your cluster's node labels, for example:

```yaml
affinity:
  nodeAffinity:
    requiredDuringSchedulingIgnoredDuringExecution:
      nodeSelectorTerms:
        - matchExpressions:
            - key: <your PPU node label key>
              operator: Exists
```

### Upgrade and rollback

```bash
helm upgrade node-problem-detector-for-sail deployments/helm/node-problem-detector-for-sail -n kube-system --set image.tag=<new-tag>
helm rollback node-problem-detector-for-sail -n kube-system
```

## Verify

```bash
# Pod status
kubectl get pods -n kube-system -l app=node-problem-detector-for-sail -o wide

# Node conditions
kubectl describe node <node> | grep -A5 Conditions

# Events
kubectl get events --field-selector type=Warning
```
