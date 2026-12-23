# Public edge: Internet → Jellyfin / Authentik traffic path

> **2026-12-22 test-cluster state:** the router's WAN 80/tcp + 443/tcp forwards
> were repointed from the unbuilt production IPs `.66/.67` to the RKE2 test
> cluster's control node `192.168.0.80`, and DuckDNS A record
> `fanaticc.duckdns.org` was set to the WAN IP via the DuckDNS API. The
> `*.fanaticc.duckdns.org` certificate is now issued by **cert-manager** via
> the DuckDNS DNS-01 webhook (ClusterIssuer `duckdns-letsencrypt-prod`), stored
> in Secret `duckdns-wildcard-tls`, and consumed by Traefik through the default
> TLSStore — Traefik's built-in `le` resolver is no longer used on this
> cluster. Verified externally: `https://jellyfin.fanaticc.duckdns.org/`
> returns the Jellyfin page. LAN names (`*.home.lab`) use a separate
> self-signed wildcard cert (see `kubernetes/test-cluster/lan-tls/`).

The intentionally public services are Jellyfin at `jellyfin.fanaticc.duckdns.org`, Navidrome at `navidrome.fanaticc.duckdns.org` (added 2026-12-23; wildcard DNS + TLSStore cert, no SOPS/SSO gate — see `apps/media/navidrome/README.md`), and Authentik (SSO/admin UI) at `authentik.fanaticc.duckdns.org`. Everything else is LAN/cluster-internal.

## Path (Internet client) — post-migration (2026-12-13)

```
Internet
  → router: 80/tcp + 443/tcp forwarded to cluster Traefik svclb (192.168.0.66/.67)
  → Traefik
      ├─ websecure (:443): TLS via ACME resolver "le" (DuckDNS DNS-01)
      │    cert: Let's Encrypt wildcard *.fanaticc.duckdns.org, 90-day,
      │    auto-renewed by Traefik (wildcard since 2026-12-18; storage
      │    PVC traefik-acme)
      ├─ web (:80): jellyfin-http-redirect → 307 to https://jellyfin.fanaticc.duckdns.org/…
      └─ IngressRoute jellyfin-tls/web Host(`jellyfin.fanaticc.duckdns.org`)
           middlewares: crowdsec-bouncer → security-headers → rate-limit-general
             (auth paths: rate-limit-auth)
  → Service jellyfin:8096 → Jellyfin pod (worker)
```

LAN clients use `jellyfin.home.lab` (AdGuard wildcard `*.home.lab` → 192.168.0.67) over plain HTTP on the `web` entrypoint — it is deliberately **not** redirected (no internal cert; stay on LAN HTTP or add an internal CA later).

Authentik follows the same edge path: `authentik.fanaticc.duckdns.org` on `websecure` (crowdsec-bouncer → security-headers → rate limits), with the forward-auth browser flows on `auth.home.lab` over LAN HTTP. See `docs/runbooks/authentik.md`.

## Migration history (NPMplus → Traefik-native TLS)

Previously: Internet → NPMplus (.27, TLS, 7-day cert) → socat `jf-fwd` on CT101 → Traefik `:80`. Migrated 2026-12-13: Traefik ACME (DuckDNS DNS-01) on a Git-managed PVC, staging-first issuance verified, production flip (staging cert evicted from ACME storage — Traefik otherwise keeps serving it), router 80+443 repointed to the cluster, HTTP→HTTPS redirect per public hostname, `trustedIPs` NPMplus/socat hops removed, `jf-fwd` deleted (public path stayed Healthy throughout, proving independence).

Key gotchas found live (do not rediscover): ACME contact must end with a public suffix; per-host certs for sub-subdomains can never validate via DuckDNS (the TXT record only exists at `_acme-challenge.<registered-subdomain>.duckdns.org`) — request a wildcard `*.fanaticc.duckdns.org` instead; a combined cert including `*.home.lab` can never validate via DuckDNS (TLS route matches the public hostname only); a `tls:` block on a shared IngressRoute breaks its plain-HTTP routes (use a separate `websecure` IngressRoute).

## Remaining operator items

1. **Real client IPs — FIXED via `externalTrafficPolicy: Local` (2026-12-13).** With the default Cluster policy, svclb/NodePort masqueraded every external client to `10.42.3.1` (verified incl. a real phone sign-in), breaking per-IP CrowdSec/rate-limit identity. Setting `service.spec.externalTrafficPolicy: Local` in the HelmChartConfig preserves source IPs on the existing router forwards (no router/AdGuard changes needed): verified `ClientHost` = LAN workstation IP via NodePort and = WAN IP via public-name hairpin on both :443 (svclb) and :80. LAN `jellyfin.home.lab` via worker svclb (:80) still works. Trade-off: NodePort entry via worker (.67:32265) now has no local endpoint and drops — only relevant if something targets it directly; public/LAN paths above are unaffected.
2. **IPv6: keep (operator reversed 2026-12-13).** Public IPv6 stays: AAAA remains published and the existing updater (address `…fe12:a6d0` is neither workstation nor node — an EUI-64-style infrastructure address, i.e. almost certainly the router’s DDNS client) keeps maintaining it. The in-cluster qdm12 pod is deliberately `ip_version: ipv4` only: node GUAs here are rotating temporary SLAAC addresses, so pod-set AAAA would flap. Remaining operator step: add router IPv6 inbound allows for 80+443 to the cluster (prefer the router’s device-by-name/MAC rule for control if available, since its GUA rotates; svclb listens on both nodes). Until then v6 clients fall back to IPv4 (`curl -6` to the public name fails, general v6 internet from nodes works). If the old updater also writes the A record, optionally disable its IPv4 side so the pod is the single A writer (values are identical either way — DuckDNS last-writer-wins is harmless here).
3. **NPMplus CT 107:** no longer in any traffic path. Confirm no other proxy hosts exist there, then delete the proxy host / power off / destroy CT 107 at leisure. Rollback until then = repoint router forwards to .27 (its cert auto-renewal is independent).
4. Optional hygiene: replace ACME contact `traefik@fanaticc.duckdns.org` in `helmchartconfig-traefik.yaml` with a real monitored inbox.

Certificate expiry safety net: Blackbox probes the public URL every 2m; `CertExpiryWarning` (<14d) / `CertExpiryCritical` (<3d) fire in Telegram if Traefik ACME renewal ever fails. Manual fix: check Traefik ACME logs + `duckdns-token` Secret.

## What is in Git vs manual

- In Git: Traefik IngressRoutes (both hostnames, web + websecure + redirect), middlewares, HelmChartConfig (plugins, access logs, trusted proxies, ACME resolver), ACME PVC, CrowdSec suite, alert rules + promtool tests, Jellyfin app config (in PVC).
- Manual/out-of-band: router 80/443 forwards + IPv6 inbound allows (pending), DuckDNS AAAA updater (existing, likely router) + token (`duckdns-token` Secret in kube-system, also used by the in-cluster `ddns-updater` pod for the A record), AdGuard wildcard + upstream config (192.168.0.42), Proxmox VM definitions (incl. VM 123 GPU passthrough/q35), NPMplus CT 107 pending decommission.
