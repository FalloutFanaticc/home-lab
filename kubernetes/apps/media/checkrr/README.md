# Checkrr (media file checker)

**Definition:** [Checkrr](https://checkrr.aetaric.ninja) scans media libraries for corrupt or problematic files.
**Use:** weekly ffprobe-based audit of the tv/movies/music libraries; reports files with missing audio, bad codecs, or other defects.

Added to the media stack 2026-12-23.

## Workload

| App | Image (pinned) | Service / DNS | Config PVC |
|---|---|---|---|
| Checkrr | `docker.io/aetaric/checkrr@sha256:a2cbd2d…` (3.6.1-amd64) | `checkrr:8585`, `checkrr.home.lab` | `checkrr-config` (1Gi) |

## Storage

`checkrr-config` uses the node-local `local-path` StorageClass (RWO, 1Gi); the pod is pinned to `worker`. It holds the SQLite database (`/config/checkrr.db`, set in the config so the file is created by Checkrr itself instead of needing a pre-mounted empty file).

The libraries are mounted read-only from the shared `media-data` PVC: `tv` at `/media/tv`, `movies` at `/media/movies`, `music` at `/media/music` (subPath mounts). Checkrr can never modify the library.

Add this PVC to the backup plan: it is not protected by NFS replication. The database is small.

## Configuration

`checkrr.yaml` is a ConfigMap (`checkrr-config`) mounted at `/etc/checkrr.yaml`: `ffprobe: true`, cron `@weekly`, scans the three mount points above, stdout logging. To connect the arr services, add an `arr:` section to the ConfigMap (service/address/port/apikey per sonarr/radarr/lidarr); the API keys should come from a SOPS secret rather than plaintext once needed.

## Validation (2026-12-23)

- Pod `1/1` on `worker`, 0 restarts; web UI returns `200` at `checkrr.home.lab` over HTTPS.
- Logs show the webserver starting on 8585 and the next scheduled run.

## Secrets

No secrets in Git yet.
