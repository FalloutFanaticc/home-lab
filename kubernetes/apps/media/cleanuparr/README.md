# Cleanuparr (download cleanup)

**Definition:** [Cleanuparr](https://cleanuparr.com) removes stale/incomplete downloads and unblocks stuck items.
**Use:** cleans the qBittorrent/slskd download folders and talks to the arr services to unmonitor dead items.

Added to the media stack 2026-12-23.

## Workload

| App | Image (pinned) | Service / DNS | Config PVC |
|---|---|---|---|
| Cleanuparr | `ghcr.io/cleanuparr/cleanuparr@sha256:0280612…` (2.11.5) | `cleanuparr:11011`, `cleanuparr.home.lab` | `cleanuparr-config` (2Gi) |

## Storage

`cleanuparr-config` uses the node-local `local-path` StorageClass (RWO, 2Gi); the pod is pinned to `worker`. It holds the SQLite database, `cleanuparr.json`, and the JWT key. The download tree is mounted rw from the shared `media-data` PVC (`subPath: downloads` at `/downloads`) so Cleanuparr can delete/move files in place.

Add this PVC to the backup plan: it is not protected by NFS replication.

## Configuration

Configured through the web UI (first run asks for setup); settings persist in the config PVC. Nothing is wired in Git yet: point it at qBittorrent (`http://qbittorrent.downloaders.svc.cluster.local:8080`) and the arr services (`sonarr.media…:8989`, `radarr.media…:7878`, `lidarr.media…:8686`) with their API keys after first login. An optional `CLEANUPARR_API_KEY` can be added as an env var if external callers are needed.

## Validation (2026-12-23)

- Pod `1/1` on `worker`, 0 restarts; `/health` returns `200` in-cluster and via `cleanuparr.home.lab` over HTTPS.

## Secrets

No secrets in Git yet; arr API keys entered in the UI live in the config PVC.
