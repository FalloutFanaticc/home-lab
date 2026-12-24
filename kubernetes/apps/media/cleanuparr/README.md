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

Configured through the web UI / REST API (first run asks for setup); settings persist in the config PVC. Nothing is wired in Git yet.

**Use in-cluster service DNS, not `*.home.lab`.** Cluster CoreDNS does not resolve the LAN `home.lab` zone, so LAN hostnames fail inside the pod with `Name or service not known` and break all queue/library reads:

| Integration | URL used inside the cluster |
|---|---|
| qBittorrent | `http://qbittorrent.downloaders.svc:8080` |
| Sonarr | `http://sonarr.media.svc.cluster.local:8989` |
| Radarr | `http://radarr.media.svc.cluster.local:7878` |
| Lidarr | `http://lidarr.media.svc.cluster.local:8686` |

Download directory path mapping is required for filesystem features (orphaned files, hardlink checks): source `/downloads` (path reported by the qBittorrent container, which mounts PVC subPath `downloads/qbittorrent`) → target `/downloads/qbittorrent` (same files under Cleanuparr's PVC subPath `downloads` mount at `/downloads`).

To avoid leaking secrets into Git, API keys are entered in the UI or via `X-Api-Key` against the REST API and stay in the config PVC. An optional `CLEANUPARR_API_KEY` env var can be added for external callers.

## Validation (2026-12-23)

- Pod `1/1` on `worker`, 0 restarts; `/health` returns `200` in-cluster and via `cleanuparr.home.lab` over HTTPS.
- Config was reset from scratch after `*.home.lab` URLs broke the DownloadCleaner job; previous config backed up outside the repo before wiping.
- `/api/Status/arrs` reports `isConnected: true` for Sonarr, Radarr, and Lidarr; `/api/Status/download-client` reports `isConnected: true` for qBittorrent.
- Optional cleaners (QueueCleaner, OrphanedFiles, Seeker per-instance) remain disabled at defaults; enable deliberately after verifying dry-run results.

## Secrets

No secrets in Git; the admin account, API key, and arr/download-client API keys live in SQLite databases on the `cleanuparr-config` PVC.
