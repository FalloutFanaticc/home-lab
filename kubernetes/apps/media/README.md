# Media workloads

**Definition:** the media stack - servers, library managers, downloaders, and automation.
**Use:** acquire, organize, serve, and request movies, TV, music, and books.

## Migration status

| Group | Scope | Status |
|---|---|---|
| 1 | Gluetun, qBittorrent, slskd ([`downloader/`](downloader/)) | Deployed |
| 2 | Prowlarr, Sonarr, Radarr, Lidarr, FlareSolverr ([`arr/`](arr/)) | Deployed |
| 3 | Seerr ([`seerr/`](seerr/)) | Deployed |
| 4 | Jellyfin ([`jellyfin/`](jellyfin/)) | Deployed |
| 6 | Remaining CT101 media services: soularr, rsoul, recyclarr, threadfin, books stack ([`group6/`](group6/)) | Defined, not started |
| 7 | Navidrome ([`navidrome/`](navidrome/)) | Deployed |
| 8 | Cleanuparr ([`cleanuparr/`](cleanuparr/)) | Deployed |
| 9 | Checkrr ([`checkrr/`](checkrr/)) | Deployed |
| 10 | Muxarr ([`muxarr/`](muxarr/)) | Deployed |

Admin UIs are behind Authentik forward auth **except** Jellyfin (TV clients) and Seerr (own accounts) - see [`docs/runbooks/authentik.md`](../../../docs/runbooks/authentik.md).

The old Docker services on CT101 remain stopped, with their appdata untouched, as a rollback copy until each replacement is verified.

## Shared media storage

The `media-data` PVC is a single ReadWriteMany NFS volume shared by downloaders, media managers, and media servers.

- StorageClass: `nfs-media`
- NFS server: `192.168.0.35`
- NFSv4.1 export root: the existing `nfs-kubernetes` export
- CSI subdirectory: `media`
- Proxmox backing path: `/mnt/media/kubernetes/media`
- PVC root inside the export: `/media`

The backing directories are the existing media libraries (`downloads`, `movies`, `tv`, `music`, `books`, `tdarr-temp`); nothing is copied or moved into the PVC. `tdarr-temp` is left in place as legacy data once Tdarr is retired. Workloads mount the subdirectories they need as `subPath` mounts, for example:

| Workload | Mount | NFS path |
|---|---|---|
| Sonarr | `/tv` | `media/tv` |
| Sonarr/Radarr | `/downloads` | `media/downloads/qbittorrent` |
| Radarr | `/movies` | `media/movies` |
| Lidarr | `/music` | `media/music` |
| Lidarr | `/downloads` | `media/downloads/slskd` |
| Navidrome | `/music` (ro) | `media/music` |
| Cleanuparr | `/downloads` | `media/downloads` |
| Checkrr | `/media/tv`, `/media/movies`, `/media/music` (ro) | `media/tv`, `media/movies`, `media/music` |
| Muxarr | `/media` (rw) | whole media share |

Mounting the same filesystem at the old container paths keeps hardlink imports working and avoids rewriting application configs.

The `media-data` PVC uses `Retain`; deleting the claim must not delete the media directory. The PVC is storage metadata, not a filesystem quota; actual capacity is governed by the Proxmox filesystem.

## Config and database storage

Application config/database volumes are separate from media:

- Downloader configs (`qbittorrent-config`, `slskd-config`) use `nfs-kubernetes`.
- `arr`, Seerr, and Jellyfin configs use the node-local `local-path` StorageClass. SQLite/WAL on NFS caused `database is locked` errors. Those pods are pinned to the `worker` node so local-path volumes and pods schedule together. (The worker also needed Intel i915 firmware copied into `/lib/firmware/i915/` for VAAPI — see `jellyfin/README.md`.)

Add the local-path config PVCs to the backup plan. They are not protected by NFS replication.

## Migration safety

The media directories are already the live NFS share; they are not being copied or moved. Before retiring an old Docker service:

1. Confirm the replacement pod is Ready and its health endpoint responds.
2. Confirm the replacement can read/write the same media paths and talk to its dependencies.
3. Confirm DNS and Traefik routing under `home.lab`.
4. Keep the old container stopped-but-present until the replacement is verified.

Do not expose the entire Proxmox `/mnt/media` tree to workloads; mount the specific subdirectories each app needs.
