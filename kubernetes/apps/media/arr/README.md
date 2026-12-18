# Indexers and automation (`arr` stack)

**Definition:** the `*arr` suite - Prowlarr (indexer manager), Sonarr (TV), Radarr (movies), Lidarr (music) - plus FlareSolverr for Cloudflare-protected indexers.
**Use:** search indexers, grab releases from the download client, and file them into the media libraries.

Group 2 of the media migration: Prowlarr, Sonarr, Radarr, Lidarr, plus FlareSolverr as a Prowlarr dependency.

## Workloads

| App | Image (pinned) | Service / DNS | Config PVC | Media mounts |
|---|---|---|---|---|
| Prowlarr | `linuxserver/prowlarr:sha256:1295cff…` | `prowlarr:9696`, [`prowlarr.home.lab`](http://prowlarr.home.lab) | `prowlarr-config` | none |
| Sonarr | `linuxserver/sonarr:sha256:24acea2…` | `sonarr:8989`, [`sonarr.home.lab`](http://sonarr.home.lab) | `sonarr-config` | `/tv` ← `tv`, `/downloads` ← `downloads/qbittorrent` |
| Radarr | `linuxserver/radarr:sha256:a45b5ab…` | `radarr:7878`, [`radarr.home.lab`](http://radarr.home.lab) | `radarr-config` | `/movies` ← `movies`, `/downloads` ← `downloads/qbittorrent` |
| Lidarr | `linuxserver/lidarr:sha256:c74c324…` | `lidarr:8686`, [`lidarr.home.lab`](http://lidarr.home.lab) | `lidarr-config` | `/music` ← `music`, `/downloads` ← `downloads/slskd` |
| FlareSolverr | `flaresolverr/flaresolverr:sha256:139dfee…` | `flaresolverr:8191` (internal) | none | none |

All config PVCs use the node-local `local-path` StorageClass (RWO, 5Gi). Media mounts use the existing `media/media-data` RWX PVC, whose root is the NFS `media` share. Container paths intentionally match the old Docker layout (`/tv`, `/movies`, `/music`, `/downloads`) so application configs are preserved and hardlink imports keep working.

### Why configs are not on NFS

The `arr` applications use SQLite with WAL mode. Running those databases over NFS produced `database is locked` errors and probe timeouts during the first cutover. Config/database PVCs therefore use `local-path`; media stays on the NFS `media-data` volume. The `arr` Deployments are pinned to the `worker` node with `nodeSelector` so the local-path volumes and pods always schedule together.

Consequence: deleting the node's local-path data loses the application configs. Add these four PVCs to the backup plan before relying on them. The old Docker appdata on CT101 remains untouched and stopped as a rollback copy.

## Dependencies

- Prowlarr → FlareSolverr (`http://flaresolverr:8191`).
- Sonarr/Radarr → qBittorrent in the `downloaders` namespace (`qbittorrent.downloaders.svc.cluster.local:8080`).
- Lidarr uses the slskd download path; slskd itself runs in the `downloaders` namespace.
- Prowlarr app sync targets are expected to be `http://sonarr:8989` and `http://radarr:7878`.
- Sonarr/Radarr indexers already point at `http://prowlarr:9696`, which resolves to the `prowlarr` Service in this namespace.

## Cutover / config changes

The config directories were copied from the old Docker host (`/opt/appdata/<app>`) while the old containers were stopped. The first cutover used NFS-backed config PVCs; SQLite locking forced a move to `local-path` and a fresh copy into the node-local volumes. After the new pods are healthy:

1. Update Sonarr and Radarr's qBittorrent download-client host to `qbittorrent.downloaders.svc.cluster.local` (port 8080). The old value `192.168.0.18` is retired.
2. Update Prowlarr's Radarr/Sonarr application base URLs to `http://radarr:7878` and `http://sonarr:8989` (old values used `192.168.0.34`).
3. Test the download client from Sonarr/Radarr, run an indexer test in Prowlarr, and verify app sync.
4. Only then leave the old Docker containers stopped. They remain on CT101 for rollback; their appdata is untouched.

## Validation (2026-12-11)

- Config was copied from the stopped Docker appdata. The first attempt used `nfs-kubernetes` config PVCs and hit SQLite `database is locked` errors; the configs were re-copied to `local-path` volumes and the pods pinned to `worker`.
- All four app pods reached `1/1`; each `/ping` returned `200`; startup logs contain no SQLite lock errors.
- Sonarr and Radarr qBittorrent hosts were updated to `qbittorrent.downloaders.svc.cluster.local:8080`; the download-client test returned `200` from both.
- Prowlarr application base URLs were updated to `http://radarr:7878` and `http://sonarr:8989`; application tests passed and `ApplicationIndexerSync` completed.
- Indexer test: YTS returned `200`. 1337x/EZTV FlareSolverr challenges timed out after 60s; the same timeout reproduces against the old Docker FlareSolverr, so this is an upstream Cloudflare issue, not a Kubernetes routing problem.
- FlareSolverr was OOM-killed once under Chromium load at a 1Gi limit; the limit was raised to 2Gi.
- Traefik `*.home.lab` routes return `200` through both `192.168.0.66` and `192.168.0.67`; each IngressRoute uses `passHostHeader: true`.
- `kubectl diff` against the committed manifests is clean.

## Secrets

No application secrets are stored in Git. API keys, qBittorrent credentials, and indexer credentials remain in the config PVCs copied from the old host. Do not commit `/opt/appdata` or database dumps.

## Rollback

Old containers (`prowlarr`, `sonarr`, `radarr`, `lidarr`, `flaresolverr`) remain present on CT101 but stopped. To roll back: stop the Kubernetes Deployments, start the old containers, and revert the qBittorrent download-client host to the old endpoint. Note the old Docker qBittorrent/slskd are retired, so the old apps would need the Kubernetes qBittorrent NodePort or service endpoint for downloads.

## Follow-ups

- Pin the remaining floating tags in the downloader stack (tracked separately).
- Add NetworkPolicies for explicit app-to-app traffic.
- Add a PVC backup/restore procedure for the config PVCs (Restic coverage).
- Migrate Recyclarr separately; it is not part of this group.
