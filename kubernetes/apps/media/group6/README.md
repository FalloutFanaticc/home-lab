# Group 6 — remaining CT101 media services (defined, not started)

Everything still running on CT101 that belongs to the media stack but was not in groups 1–5. This group exists so nothing is forgotten when CT101 is eventually retired. No manifests or workloads have been created for this group yet; groups 4 (Jellyfin) and 5 (Tdarr) are next in the current plan.

Audit date: 2026-12-11, via `docker ps -a` on CT101 (project `mediaa`, compose in `/data/compose/7/`).

## Scope

| Sub-group | Service (container) | Image | Config location on CT101 | Media / downloads mounts | Notes |
|---|---|---|---|---|---|
| Soulseek automation | `soularr` | `mrusse08/soularr:latest` | `/data/soul` → `/data` | `downloads/slskd` → `/downloads` (rw) | Bridges Lidarr wanted albums to Soulseek/slskd. Port `8265`. Config endpoints will need pointing at in-cluster Lidarr/slskd at cutover. |
| Soulseek automation | `rsoul` | `mephistopheles1/rsoul:latest` | `/data/rsoul` → `/data` | `downloads/slskd` → `/downloads` (rw), `downloads/stacks` → `/stacks-downloads` (rw) | Second Soulseek client alongside the in-cluster slskd (group 1). Confirm role vs. slskd before migrating. |
| Profile sync | `recyclarr` | `ghcr.io/recyclarr/recyclarr:8` | `/opt/appdata/recyclarr/config` → `/config` (appdata 80M) | none | Syncs Radarr/Sonarr profiles/custom formats. Must be repointed to `radarr`/`sonarr` media services. Runs as a job/sync, not a web UI. |
| IPTV | `threadfin` | `fyb3roptik/threadfin` | `/data/compose/7/data/conf` → `/home/threadfin/conf`, temp → `/tmp/threadfin` | none | M3U/IPTV proxy consumed by Jellyfin. Jellyfin URL references need updating when either side moves. Port `34400`. |
| Books | `mediaa-bookshelf-1` | `ghcr.io/pennydreadful/bookshelf:hardcover` | `/.config/bookshelf` → `/config` | `books` → `/books` (rw), `downloads/slskd` → `/downloads` (rw) | The service the Homepage "Readarr" entry actually points at (port `8787`). |
| Books | `rreading-glasses` | `blampe/rreading-glasses:hardcover` | env/DB configured, no host config mount | `downloads/slskd` → `/downloads` (rw) | Depends on `rreading-glasses-db`. Book metadata/import bridge for the books stack. |
| Books | `rreading-glasses-db` | `postgres:17` | Docker volume `mediaa_rreading_glasses_data` → `/var/lib/postgresql/data` | none | Migrate by logical dump (`pg_dump`), not a file copy of the volume. |

### Suggested order within group 6

1. `recyclarr` — small, config-only, validates the Radarr/Sonarr service endpoints.
2. Books stack (`mediaa-bookshelf-1`, `rreading-glasses` + Postgres) — needs the Postgres dump/restore planned.
3. Soulseek automation (`soularr`, `rsoul`) — needs a decision on rsoul's role versus the in-cluster slskd from group 1.
4. `threadfin` — coordinate with Jellyfin (group 4), since Jellyfin consumes its playlists.

## Accounted for, but not migrated as group 6

| Item | Disposition |
|---|---|
| `jellyfin` | Group 4 |
| `tdarr` | Group 5 |
| `seerr`, `prowlarr`, `sonarr`, `radarr`, `lidarr`, `flaresolverr` | Groups 2–3; old containers stopped on CT101 as rollback copies |
| `tabitha-cleaning` (`nginx:alpine`, separate project in `/opt/tabitha-cleaning`) | Not media. Out of scope for this migration. |
| `cadvisor` | Host-metrics infrastructure for monitoring the Docker host itself, not a media workload. |
| `portainer_agent` | Docker management agent for CT101 itself. Stays until CT101 is retired. |
| `/opt/appdata/jellyseerr` (5.0M) | Orphaned predecessor appdata; no container. Superseded by Seerr (group 3). Archive/retire, do not migrate. |
| `/opt/appdata/readarr` (1000K) | Orphaned appdata; no container. The running books UI is `mediaa-bookshelf-1`, not Readarr. Confirm nothing references it, then archive/retire. |

## Storage guidance for when group 6 starts

- Follow the established pattern: stop the old container, stage its config through the NFS media share, load it into a node-local `local-path` PVC on the pinned node, and preserve uid/gid.
- Database-backed services (Postgres for `rreading-glasses-db`) use logical dumps instead of file copies.
- Configs living outside `/opt/appdata` (`/data/soul`, `/data/rsoul`, `/.config/bookshelf`, `/data/compose/7/data/conf`) must be staged from those paths; do not assume a single appdata tree.
- Media/downloads mounts reuse the existing `media-data` PVC with `subPath` mounts at the same container paths, as in groups 1–2.
- Before any cutover, audit each app's config for hard-coded `192.168.0.34` endpoints (Radarr/Sonarr/Lidarr/slskd/Jellyfin URLs, passwords aside) and repoint them to in-cluster Services.

## Exit criteria for group 6

Each service: replacement pod `1/1`, health endpoint `200`, works against its in-cluster dependencies, reachable at `*.home.lab` where it has a UI, `kubectl diff` clean, manifests committed and Flux reconciled. Only then is the old container left stopped, and CT101 can be considered fully migrated once groups 4–6 are all in this state.
