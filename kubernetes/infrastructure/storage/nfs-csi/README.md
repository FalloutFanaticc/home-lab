# NFS CSI

**Definition:** the [NFS CSI driver](https://github.com/kubernetes-csi/csi-driver-nfs) installed via HelmRelease.
**Use:** dynamically provisions PersistentVolumes from the Proxmox NFS server at `192.168.0.35`.

StorageClasses created:

| Class | Purpose | Notes |
|---|---|---|
| `nfs-kubernetes` | General cluster data | Export `/`, immediately bound |
| `nfs-media` | Media libraries/downloads | Export `/` + `subDir: media`, `mountPermissions: 0775` |

Both use `Retain` reclaim policy and NFSv4.1.

Caveats:

- The whole NFS root (`/`) is exported to the cluster - broader than necessary. Any principal able to create a PV can mount any exported path. A dedicated, least-privilege export is a documented follow-up (see [`docs/architecture.md`](../../../../docs/architecture.md)).
- `local-path` remains the cluster default StorageClass; stateful apps that use SQLite are deliberately kept on it.
