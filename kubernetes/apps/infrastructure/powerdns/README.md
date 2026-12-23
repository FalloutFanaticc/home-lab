# PowerDNS (authoritative + recursor + admin)

**Purpose:** centralized DNS platform for the homelab cluster (authoritative zones via PowerDNS Auth, recursive resolution via PowerDNS Recursor, management via PowerDNS-Admin).

## Components

- `powerdns-mariadb` (MariaDB 11.4, PVC) — backend DB for pdns-auth.
- `pdns-auth` (PowerDNS Authoritative 4.9, gmysql) — authoritative DNS + HTTP API (`:8081`). Service `pdns-auth.powerdns.svc.cluster.local` with **pinned ClusterIP `10.43.202.171`** (the recursor forwards to it by IP).
- `pdns-recursor` (PowerDNS Recursor 4.9, **DaemonSet** on all nodes, `hostPort 53` UDP/TCP) — client-facing resolver. Forwards `home.lab`, `homelab` and `fanaticc.duckdns.org` to pdns-auth, everything else upstream (1.1.1.1/1.0.0.1/9.9.9.9). Runs on every RKE2 node (`192.168.0.80/81/82`), so it is the redundant component.
- `pdns-admin` (PowerDNS-Admin) — web UI at `https://pdns.home.lab` (LAN TLS, redirects to login).

## DNS data

Zone records live in the pdns-auth database, not in Kubernetes manifests.
`zones-bootstrap.py` is the source of truth for the records: run it against the
pdns-auth API after changing records or rebuilding the database.

- `home.lab` / `homelab`: apex + wildcard `A` to `192.168.0.80` (Traefik on the
  control node), `ns1`, and per-node `cockpit1/2/3` records (`192.168.0.80/81/82`).
- `fanaticc.duckdns.org`: LAN override for the apex and `jellyfin` so the public
  hostnames work from inside the LAN without hairpin NAT. Other names in the
  zone still resolve upstream.

## Adblocking

The recursor loads `adblock.lua` (Lua DNS script, `preresolve`) with a domain
set built at pod start by the `build-adblock` init container from ads-only
lists:

- EasyList (`easylist.txt`, Adblock Plus format)
- AdAway hosts

Non-ad categories (trackers, social, malware) are not blocked. The whole
TikTok/Bytedance ecosystem is kept unblocked (some ad lists include
functional app/CDN domains), and major domains are allowlisted as a safety
net.

Blocked names answer `0.0.0.0` (A) / `::` (AAAA) and are logged as
`adblock-blocked <qname> qtype=<n>` (shipped by Alloy to Loki; Grafana
dashboard `powerdns-adblock`). It fails open: if a list cannot be fetched,
DNS still works with whatever was loaded.

Do **not** merge adblock lists into an `etc-hosts-file` for the recursor; that
broke resolution (hosts entries shadow upstream answers).

## Redundancy / limits

- Recursor is redundant (DaemonSet on control/worker/server3). Auth and MariaDB
  are single-replica (singleton). If auth/DB is down, `home.lab` resolution
  fails but upstream forwarding still works.
- Pi-hole (`192.168.0.42`, CT 104 on grayson) remains the active DHCP/client
  DNS until you cut over.

## Cutover

1. Confirm recursor answers on all nodes: `dig @192.168.0.80 home.lab`,
   `dig @192.168.0.81 google.com`, `dig @192.168.0.82 jellyfin.home.lab`.
2. Point router/DHCP DNS to the three node IPs (`192.168.0.80,192.168.0.81,192.168.0.82`);
   keep Pi-hole as fallback initially. This is still **not done**.
3. After validation, retire Pi-hole CT 104.

## Secrets

SOPS-encrypted in `secret.yaml` (age key). Never commit plaintext.
