# Muxarr (track cleanup / remux)

**Definition:** [Muxarr](https://github.com/KirovAir/muxarr) removes unwanted audio/subtitle tracks and fixes track metadata without re-encoding (mkvmerge / ffmpeg stream copy).
**Use:** trims multi-language releases down to the wanted tracks and standardizes metadata, hooked into Sonarr/Radarr imports.

Added to the media stack 2026-12-23.

## Workload

| App | Image (pinned) | Service / DNS | Config PVC |
|---|---|---|---|
| Muxarr | `ghcr.io/kirovair/muxarr@sha256:1700ddd…` (0.9.23) | `muxarr:8183`, `muxarr.home.lab` | `muxarr-config` (5Gi) |

## Storage

`muxarr-config` uses the node-local `local-path` StorageClass (RWO, 5Gi); the pod is pinned to `worker`. It holds the SQLite config and processed-file history. The whole `media-data` PVC is mounted rw at `/media` (Muxarr replaces files in place); configure per-directory profiles under `/media/movies` and `/media/tv` in the UI.

Add this PVC to the backup plan: it is not protected by NFS replication. The database is small.

## Configuration

Configured through the web UI (profiles, language rules, Sonarr/Radarr webhook integration). Nothing is wired in Git yet: after first login, add the Sonarr/Radarr webhook URLs (`http://muxarr.media.svc.cluster.local:8183/...`) and the Muxarr API key (generated in the UI, Settings) to the arr services if automatic processing is wanted.

## Validation (2026-12-23)

- Pod `1/1` on `worker`, 0 restarts; `/health` returns `200` in-cluster and via `muxarr.home.lab` over HTTPS.

## Secrets

No secrets in Git yet; the Muxarr API key and arr webhook keys live in the config PVC / arr configs.
