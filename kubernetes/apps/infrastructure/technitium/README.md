# Technitium DNS Server

**Purpose:** LAN DNS platform for the homelab (recursive resolver + authoritative
local zones + ad blocking + web console with query logs and statistics).
Replaces the previous PowerDNS stack.

## Components

- `technitium` Deployment (single replica, `hostPort 53` on `control`) — DNS on
  `192.168.0.80:53` UDP/TCP. Data lives on the `technitium-data` PVC (`/etc/dns`).
- Web console at `https://technitium.home.lab` (HTTP 5380 behind Traefik).

This is a single instance: `.80` is the DNS endpoint. The recursor redundancy of
the old PowerDNS DaemonSet is gone; Pi-hole (`192.168.0.42`) remains the
rollback/fallback until cutover. Technitium clustering can be added later if
per-node redundancy is needed.

## Configuration

First start is initialized from env vars in `deployment.yaml`:

- `DNS_SERVER_DOMAIN=technitium.home.lab`
- `DNS_SERVER_ADMIN_PASSWORD` from the SOPS `technitium-secrets` Secret
- `DNS_SERVER_RECURSION=AllowOnlyForPrivateNetworks`
- `DNS_SERVER_ENABLE_BLOCKING=true`
- `DNS_SERVER_BLOCK_LIST_URLS` = ads-only lists (AdAway hosts + pgl.yoyo adservers)

Env vars are only read when `/etc/dns/dns.config` does not exist yet, so later
changes are made in the web console (or by resetting the PVC).

Local zones and the allow list are managed by `technitium-bootstrap.py`
(idempotent):

- `home.lab` / `homelab`: apex + wildcard `A` to `192.168.0.80`, `cockpit1/2/3`
- `fanaticc.duckdns.org`: LAN override for the apex and `jellyfin` (no hairpin NAT)
- allow list entries for the TikTok/Bytedance ecosystem

```sh
kubectl -n technitium port-forward svc/technitium 5380:5380 &
TECHNITIUM_URL=http://127.0.0.1:5380 TECHNITIUM_PASSWORD=... python3 technitium-bootstrap.py
```

## Cutover / rollback

Cutover (router/DHCP DNS -> `192.168.0.80`) is still manual and not done;
Pi-hole stays active until validated. Rollback: point clients back to
`192.168.0.42`.

## Secrets

SOPS-encrypted in `secret.yaml` (age key). Never commit plaintext.
