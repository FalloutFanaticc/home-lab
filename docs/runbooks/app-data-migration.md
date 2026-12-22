# App data migration — K3s → RKE2

Executed 2026-12-22. Source of truth: the staged K3s worker local-path backup
`/mnt/media/migration-staging/worker/local-path-worker.tar` on pve (2.8 GB,
12 PVC directories, `SHA256SUMS` alongside). Media files themselves were
already on the shared NFS export and needed no migration; only app config /
databases moved.

## Restored PVCs

| Old PVC (in tar) | New PVC | App |
|---|---|---|
| `pvc-334286e9…_media_jellyfin-config` | `pvc-803a853e…` | Jellyfin (1.6 GB) |
| `pvc-e077d1e9…_media_sonarr-config` | `pvc-27661a39…` | Sonarr |
| `pvc-6814544a…_media_radarr-config` | `pvc-e650965f…` | Radarr |
| `pvc-12af2d15…_media_lidarr-config` | `pvc-3d1e6e8b…` | Lidarr |
| `pvc-6bf2eb03…_media_prowlarr-config` | `pvc-81cb18ed…` | Prowlarr |
| `pvc-0d22c034…_media_tdarr-config` | `pvc-2411a5cd…` | Tdarr |
| `pvc-f1e8e4e1…_media_seerr-config` | `pvc-a461e0d6…` | Seerr |
| `pvc-73eb9b52…_downloaders_slskd-config-local` | `pvc-4a04ccff…` | slskd |
| `pvc-bbbc9cc8…_vaultwarden_vaultwarden-data` | `pvc-a91d64e2…` | Vaultwarden |

Also restored qBittorrent's NFS-backed config: copied
`/mnt/media/kubernetes/pvc-9692ffad…/` → the new PVC dir
`pvc-67789a9e…/` on the pve NFS export.

Not restored (no target yet): Authentik Postgres and CrowdSec DB/config —
those apps are not deployed on the new cluster.

## Procedure (reproducible)

1. Fresh-config backup on the worker node before overwriting:
   `tar czf /root/jellyfin-fresh-config-backup-<ts>.tar.gz -C <pvc-dir> .`
2. Extract the old PVC from the tar on pve into a staging dir. **Use
   `--strip-components=2`** so the config files land at the top level
   (the tar's paths are `./pvc-<old>/…`).
3. Suspend the Flux Kustomizations that own the apps (`test-apps-media`,
   `test-apps-vaultwarden`, …) so they cannot scale workloads back up during
   the copy.
4. Scale the target Deployments to 0 (including the downloader stack).
5. Copy the staged dirs to the worker's local-path PVC host dirs
   (`/var/lib/rancher/rke2/storage/<pvc-name>_<ns>_<name>`) with
   `tar cf - … | ssh worker 'tar xf - -C <dir>'`. Worker has no rsync;
   pve had no SSH key to worker, so a key was staged on pve temporarily
   and shredded afterwards.
6. Verify no nested `pvc-<old>` directory remains inside each target dir
   (a wrong `--strip-components` leaves the config one level too deep —
   Seerr then crash-loops with `EACCES mkdir /app/config/logs/`).
7. Scale Deployments back to 1 and unsuspend Flux.

## Validation gates (all passed)

- All pods Running: media (8), downloader stack 3/3, Vaultwarden 1/1.
- Jellyfin (`StartupWizardCompleted: true`): 4 users (`admin`,
  `diddybeaner`, `guest`, `tester`), library items resolve to `/tv/…` and
  `/movies/…` which are mounted from the `media-data` NFS PVC; plugins loaded.
- Vaultwarden: `db.sqlite3` (476 KB) present with imports/icon cache.
- UIs: Jellyfin 302, sonarr/radarr/lidarr/prowlarr 302, seerr 307, tdarr
  200, Vaultwarden 200 (HTTPS).
- No plaintext credentials entered Git; the temporary SSH key was shredded.

## Rollback

Each app's pre-migration (fresh) config is tiny and can be recreated by
deleting the PVC and letting Flux provision it again. The source tar on pve
remains untouched, so any individual PVC can be re-restored.
