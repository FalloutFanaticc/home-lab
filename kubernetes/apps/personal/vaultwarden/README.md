# Vaultwarden (Bitwarden-compatible password manager)

**Definition:** [Vaultwarden](https://github.com/dani-garcia/vaultwarden) is a lightweight, Bitwarden-compatible server written in Rust.
**Use:** self-hosted password vault for Bitwarden clients (browser extension, mobile, desktop, CLI) at [`vault.fanaticc.duckdns.org`](https://vault.fanaticc.duckdns.org).

## Deployment

- Single Deployment in the `vaultwarden` namespace, image pinned to `vaultwarden/server:1.37.5@sha256:4fe17f41…`.
- Data (`db.sqlite3`, attachments, keys) on the `vaultwarden-data` PVC (`local-path`, pod pinned to `worker` - SQLite on node-local storage like the other stateful apps).
- `ClusterIP` service only; Traefik publishes it on `websecure` with the wildcard `*.fanaticc.duckdns.org` certificate, security headers, rate limits and the CrowdSec bouncer.
- **No Authentik forward auth on purpose:** Bitwarden clients talk to the API directly and cannot follow an SSO browser redirect. Vaultwarden's own master-password/2FA authentication protects the vault.
- `ADMIN_TOKEN` comes from the SOPS-encrypted `vaultwarden-secrets` Secret; the admin panel is at `/admin`.

## First-run / import

1. `SIGNUPS_ALLOWED` is `"true"` for bootstrap. Create the account at the web vault, then set it to `"false"` and let Flux reconcile.
2. Import an encrypted Bitwarden JSON export: web vault → Tools → Import data → file format "Bitwarden (json)" → choose the file → enter the export password. The server needs the file only in the browser; copying it to `/data/imports/` keeps a server-side copy.

## Backup

The PVC is node-local: add it to the Restic plan (or take `db.sqlite3` dumps) - it is not protected by NFS replication.
