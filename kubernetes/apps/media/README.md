# Media workloads

## Shared media storage

The `media-data` PVC is a single ReadWriteMany NFS volume intended to be shared by downloaders, media managers, and media servers.

- StorageClass: `nfs-media`
- NFS server: `192.168.0.35`
- NFSv4.1 export root: the existing `nfs-kubernetes` export
- CSI subdirectory: `media`
- Proxmox backing path: `/mnt/media/kubernetes/media`
- Container mount point: `/data`
- Expected layout: `/data/downloads`, `/data/movies`, `/data/tv`, `/data/music`, `/data/books`, and `/data/tdarr-temp`

The existing monitoring PVCs and their directories remain unchanged. The new PVC uses `Retain`; deleting the claim must not delete the media directory.

The PVC is storage metadata, not a filesystem quota. Actual capacity is governed by the Proxmox filesystem.

## Migration safety

Do not move the existing media directories until:
1. The PVC is Bound and mounted successfully by a test pod on both nodes.
2. Existing Docker services using `/mnt/media` have a planned maintenance window.
3. A complete source inventory and backup/rollback plan are recorded.
4. The downloader VPN configuration and application state have been migrated.

Downloads and libraries must remain on this single filesystem and be mounted at a common path in containers so hardlink imports can work. Jellyfin should receive a read-only mount. Do not expose the entire Proxmox `/mnt/media` tree to workloads.

This directory currently contains storage scaffolding only; media applications are not deployed by this change.
