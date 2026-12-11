# Admin API

The process runs a built-in admin server on a unix socket (default `/var/run/node-problem-detector-for-sail/admin.sock`, configurable via `--AdminSock`).

## Manually resolving dmesg records

Mark a captured dmesg error record as fixed (stops further reporting):

```bash
curl --unix-socket /var/run/node-problem-detector-for-sail/admin.sock \
  -X POST "http://localhost/dmesg/resolve?xid=<error-code>&pci=<device-PCI>&type=PpuXid"

# Parameters:
#   xid   error code (required)
#   pci   device PCI address (optional, scopes to a specific device)
#   type  record type (optional, defaults to PpuXid)
```

List current dmesg records:

```bash
curl --unix-socket /var/run/node-problem-detector-for-sail/admin.sock \
  "http://localhost/dmesg/rows"
```

## Dynamic log level

```bash
# Query the current level
curl --unix-socket /var/run/node-problem-detector-for-sail/admin.sock \
  "http://localhost/loglevel"

# Set the level (e.g. v=8 to trace hgml calls)
curl --unix-socket /var/run/node-problem-detector-for-sail/admin.sock \
  -X POST "http://localhost/loglevel?level=8"
```
