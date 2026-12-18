# Seerr (media requests)

**Definition:** [Seerr](http://seerr.home.lab) is a request and discovery portal for media.
**Use:** users request movies/TV and see what is already available; it talks to Radarr, Sonarr, and Jellyfin. Excluded from forward auth because it has its own accounts.

Group 3 of the media migration: the request/discovery front end that talks to Radarr, Sonarr, and Jellyfin.

## Workload

| App | Image (pinned) | Service / DNS | Config PVC |
|---|---|---|---|
| Seerr | `ghcr.io/seerr-team/seerr@sha256:f4768de…` | `seerr:5055`, `seerr.home.lab` | `seerr-config` |

Seerr has no media mounts. It only needs its config directory (`/app/config`), which contains `settings.json`, the SQLite database, cache, and logs.

## Storage

`seerr-config` uses the node-local `local-path` StorageClass (RWO, 5Gi). Like the `arr` apps, Seerr uses SQLite; keeping the database off NFS avoids `database is locked` errors. The pod is pinned to the `worker` node with `nodeSelector` so the volume and pod schedule together.

Add this PVC to the backup plan: it is not protected by NFS replication.

## Dependencies

- Radarr and Sonarr: updated in `settings.json` to `radarr.media.svc.cluster.local:7878` and `sonarr.media.svc.cluster.local:8989`.
- Jellyfin: kept on the existing external URL (`jellyfin.fanaticc.duckdns.org:443`) during group 3. It will be switched to the in-cluster service when Jellyfin moves in group 4.

Both Radarr/Sonarr connections use `useSsl: false` because the in-cluster services are plain HTTP.

## Migration and validation

The config was copied from the stopped Docker container (`/opt/appdata/seerr`) through the NFS media share into the `local-path` volume, preserving uid/gid `1000:1000`. `settings.json` was patched to replace the old `192.168.0.34` Radarr/Sonarr hosts.

Validated 2026-12-11:

- SQLite `integrity_check` on the staged database returned `ok` before the copy.
- Pod reaches `1/1` on `worker` with 0 restarts; `/api/v1/status` returns `200` locally and through Traefik.
- `seerr.home.lab` returns `200` via both `192.168.0.66` and `192.168.0.67`, with `passHostHeader: true`.
- From inside the pod, Radarr `/ping`, Sonarr `/ping`, and the external Jellyfin `/System/Info/Public` all return `200`.
- Startup logs show no SQLite errors.

The old Docker container remains stopped on CT101 with its appdata untouched as a rollback copy.

## Secrets

No application secrets are stored in Git. The Seerr API key, users, request history, and database remain in the config PVC copied from the old host. `settings.json` contains API keys for Radarr/Sonarr and Jellyfin; do not commit it or database dumps.
