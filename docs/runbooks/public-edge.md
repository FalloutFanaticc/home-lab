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

1. **Real client IPs — FIXED via `externalTrafficPolicy: Local` (2026-12-13).** With the default Cluster policy, svclb/NodePort masqueraded every external client to `10.42.3.1` (verified incl. a real phone sign-in), breaking per-IP CrowdSec/rate-limit identity. Setting `service.spec.externalTrafficPolicy: Local` in the HelmChartConfig preserves source IPs on the existing router forwards (no router/AdGuard changes needed): verified `ClientHost` = LAN workstation IP via NodePort and = WAN IP via public-name hairpin on both :443 (svclb) and :80. LAN `jellyfin.home.lab` via worker svclb (:80) still works. Trade-off: NodePort entry via worker (.67:32265) now has no local endpoint and drops — only relevant if something targets it directly; public/LAN paths above are unaffected.
2. **IPv6: deliberately not exposed (operator decision 2026-12-13).** No router IPv6 pinhole to the cluster, permanently. The in-cluster updater is now the qdm12 `ddns-updater` pod (kube-system, `ip_version: ipv4` only — never sends AAAA). The still-published AAAA (`2600:8801:7101:7240:e251:d8ff:fe12:a6d0`) persisted through one-time API clears (`ipv6=` empty, DuckDNS replied OK), which points to a competing updater elsewhere (likely the router’s built-in DDNS client) re-adding it: clear the IPv6 field in the DuckDNS panel **and** disable IPv6 in that other updater. Until then IPv6 clients just fall back to IPv4. LAN-internal IPv6 (SLAAC on nodes) is unaffected and harmless.
3. **NPMplus CT 107:** no longer in any traffic path. Confirm no other proxy hosts exist there, then delete the proxy host / power off / destroy CT 107 at leisure. Rollback until then = repoint router forwards to .27 (its cert auto-renewal is independent).
4. Optional hygiene: replace ACME contact `traefik@fanaticc.duckdns.org` in `helmchartconfig-traefik.yaml` with a real monitored inbox.

Certificate expiry safety net: Blackbox probes the public URL every 2m; `CertExpiryWarning` (<14d) / `CertExpiryCritical` (<3d) fire in Telegram if Traefik ACME renewal ever fails. Manual fix: check Traefik ACME logs + `duckdns-token` Secret.

## What is in Git vs manual

- In Git: Traefik IngressRoutes (both hostnames, web + websecure + redirect), middlewares, HelmChartConfig (plugins, access logs, trusted proxies, ACME resolver), ACME PVC, CrowdSec suite, alert rules + promtool tests, Jellyfin app config (in PVC).
- Manual/out-of-band: router 80/443 forwards + IPv6 pinhole, DuckDNS updater + token (`duckdns-token` Secret in kube-system), AdGuard wildcard + upstream config (192.168.0.42), Proxmox VM definitions (incl. VM 123 GPU passthrough/q35), NPMplus CT 107 pending decommission.
