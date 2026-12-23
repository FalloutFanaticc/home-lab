# Navidrome (music server)

**Definition:** [Navidrome](https://www.navidrome.org) is a self-hosted music server and streamer.
**Use:** serves the `music` library (Subsonic/OpenSubsonic API + web UI); compatible with the old Docker setup's clients.

Added to the media stack 2026-12-23.

## Workload

| App | Image (pinned) | Service / DNS | Config PVC |
|---|---|---|---|
| Navidrome | `docker.io/navidrome/navidrome@sha256:3df0fca…` (0.66.0) | `navidrome:4533`, `navidrome.home.lab`, public: `navidrome.fanaticc.duckdns.org` | `navidrome-config` (5Gi) |

## Public access (DuckDNS)

`navidrome.fanaticc.duckdns.org` is forwarded like Jellyfin: the router sends WAN 80/443 to the cluster, Traefik serves the host on `websecure` with the default TLSStore wildcard cert (`*.fanaticc.duckdns.org`, cert-manager/DuckDNS DNS-01), and `navidrome-http-redirect` 307s plain HTTP to HTTPS. The public route uses crowdsec-bouncer + security-headers + rate-limit-general but **not** authentik-forwardauth (external Subsonic clients can't do browser SSO; Navidrome's own auth applies). The LAN route `navidrome.home.lab` keeps the SSO gate. See `docs/runbooks/public-edge.md`.

## Storage

`navidrome-config` uses the node-local `local-path` StorageClass (RWO, 5Gi) and the pod is pinned to `worker`: Navidrome's SQLite database, cache, and imports live there, off NFS. The music library is mounted read-only from the shared `media-data` PVC (`subPath: music` at `/music`, `ND_MUSICFOLDER=/music`).

Add this PVC to the backup plan: it is not protected by NFS replication. The database is small; the library itself lives on the 3TB NFS export.

## Admin user

The initial admin is created once on first run from the SOPS secret `navidrome-secrets` (`admin-password`) via `ND_DEVAUTOCREATEADMINPASSWORD` (viper maps the config key 1:1 — no extra underscore). The variable is only honored during initial setup; afterwards the password is managed in the Navidrome UI (Settings → Users). If the config PVC is ever deleted, the secret is used again on the fresh first run.

## Validation (2026-12-23)

- Pod `1/1` on `worker`, 0 restarts; web UI responds `302` (login redirect) at `navidrome.home.lab` over HTTPS.
- Subsonic API answers at `/rest/ping.view`; admin user created from the secret (verified via API auth).

## Secrets

`navidrome-secrets` (SOPS) holds only the bootstrap admin password. No other secrets in Git; the database and cache stay in the config PVC.
