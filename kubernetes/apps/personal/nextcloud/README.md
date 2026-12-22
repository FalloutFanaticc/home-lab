# Nextcloud

**Definition:** [Nextcloud](https://nextcloud.com) is a self-hosted file sync/collaboration server.
**Use:** personal file sync and web UI, deployed on the RKE2 test cluster.

## Status

- Fresh deployment on RKE2 (namespace `nextcloud`), separate from the existing Alpine LXC Nextcloud at `192.168.0.3` (CT 105 on pve). No data migration performed.
- Image: `nextcloud:30-apache` (pinned to major). Storage: `local-path` PVC `nextcloud-data` (20Gi). Default SQLite DB (simple, single-node).
- Traefik IngressRoute: `https://nextcloud.home.lab` and `https://nextcloud.fanaticc.duckdns.org` (TLS handled by cluster wildcard / default).
- Admin credentials are SOPS-encrypted in `secret.yaml` (never in plaintext). To retrieve (with the age key): `sops --decrypt kubernetes/apps/personal/nextcloud/secret.yaml`.

## Notes / next steps

- Migrate data from CT 105 (`192.168.0.3`) if/when desired; keep CT 105 running until verified.
- For production use, consider Postgres + Redis + cron sidecar and external storage mounts.
- The `OVERWRITE*` settings assume `nextcloud.home.lab`; adjust if the canonical URL changes.
