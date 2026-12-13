# Public edge: Internet → Jellyfin traffic path

The only intentionally public service is Jellyfin at `jellyfin.fanaticc.duckdns.org`. Everything else is LAN/cluster-internal.

## Path (Internet client) — post-migration (2026-12-13)

```
Internet
  → router: 80/tcp + 443/tcp forwarded to cluster Traefik svclb (192.168.0.66/.67)
  → Traefik
      ├─ websecure (:443): TLS via ACME resolver "le" (DuckDNS DNS-01)
      │    cert: Let's Encrypt YR2, 90-day, auto-renewed by Traefik
      │    (issued 2026-12-13, expires 2027-03-13; storage PVC traefik-acme)
      ├─ web (:80): jellyfin-http-redirect → 307 to https://jellyfin.fanaticc.duckdns.org/…
      └─ IngressRoute jellyfin-tls/web Host(`jellyfin.fanaticc.duckdns.org`)
           middlewares: crowdsec-bouncer → security-headers → rate-limit-general
             (auth paths: rate-limit-auth)
  → Service jellyfin:8096 → Jellyfin pod (worker)
```

LAN clients use `jellyfin.home.lab` (AdGuard wildcard `*.home.lab` → 192.168.0.67) over plain HTTP on the `web` entrypoint — it is deliberately **not** redirected (no internal cert; stay on LAN HTTP or add an internal CA later).

## Migration history (NPMplus → Traefik-native TLS)

Previously: Internet → NPMplus (.27, TLS, 7-day cert) → socat `jf-fwd` on CT101 → Traefik `:80`. Migrated 2026-12-13: Traefik ACME (DuckDNS DNS-01) on a Git-managed PVC, staging-first issuance verified, production flip (staging cert evicted from ACME storage — Traefik otherwise keeps serving it), router 80+443 repointed to the cluster, HTTP→HTTPS redirect per public hostname, `trustedIPs` NPMplus/socat hops removed, `jf-fwd` deleted (public path stayed Healthy throughout, proving independence).

Key gotchas found live (do not rediscover): ACME contact must end with a public suffix; a combined cert including `*.home.lab` can never validate via DuckDNS (TLS route matches the public hostname only); a `tls:` block on a shared IngressRoute breaks its plain-HTTP routes (use a separate `websecure` IngressRoute).

## Remaining operator items

1. **Real-IP verification (important):** LAN hairpin tests show Traefik logging `ClientHost=10.42.3.1` (svclb hop rewrites source for LAN-originated traffic). Test from a truly external network (e.g. phone on mobile data → open Jellyfin, log in), then check `kubectl -n kube-system logs deploy/traefik` for that request’s `ClientHost`. If it is your real WAN IP, CrowdSec/rate-limit per-IP works as before. If it is `10.42.3.1`, the svclb hop is SNATing external clients too — mitigations in order: forward router 443 to the Traefik NodePort (32265) instead of svclb 443 and retest; accept aggregate-IP semantics (AppSec WAF still applies, per-IP bans/rate limits degrade); or hostNetwork Traefik (larger change).
2. **IPv6 pinhole:** DuckDNS has an AAAA record, but `curl -6 https://jellyfin.fanaticc.duckdns.org/health` fails (000) from both nodes while general IPv6 internet works — the router has no IPv6 inbound allow to the cluster yet. Add 80+443 pinholes to the cluster node(s); note control’s GUA is SLAAC-dynamic, so a stable address/hostname-based rule is preferable. IPv4 (Happy Eyeballs) is unaffected.
3. **NPMplus CT 107:** no longer in any traffic path. Confirm no other proxy hosts exist there, then delete the proxy host / power off / destroy CT 107 at leisure. Rollback until then = repoint router forwards to .27 (its cert auto-renewal is independent).
4. Optional hygiene: replace ACME contact `traefik@fanaticc.duckdns.org` in `helmchartconfig-traefik.yaml` with a real monitored inbox.

Certificate expiry safety net: Blackbox probes the public URL every 2m; `CertExpiryWarning` (<14d) / `CertExpiryCritical` (<3d) fire in Telegram if Traefik ACME renewal ever fails. Manual fix: check Traefik ACME logs + `duckdns-token` Secret.

## What is in Git vs manual

- In Git: Traefik IngressRoutes (both hostnames, web + websecure + redirect), middlewares, HelmChartConfig (plugins, access logs, trusted proxies, ACME resolver), ACME PVC, CrowdSec suite, alert rules + promtool tests, Jellyfin app config (in PVC).
- Manual/out-of-band: router 80/443 forwards + IPv6 pinhole, DuckDNS updater + token (`duckdns-token` Secret in kube-system), AdGuard wildcard + upstream config (192.168.0.42), Proxmox VM definitions (incl. VM 123 GPU passthrough/q35), NPMplus CT 107 pending decommission.
