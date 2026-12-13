# Public edge: Internet → Jellyfin traffic path

The only intentionally public service is Jellyfin at `jellyfin.fanaticc.duckdns.org`. Everything else is LAN/cluster-internal.

## Path (Internet client)

```
Internet
  → router: 443/tcp forwarded to NPMplus (192.168.0.27, TLS termination)
  → NPMplus proxy host "jellyfin.fanaticc.duckdns.org"
      ├─ TLS: Let's Encrypt YE1, 7-day cert (auto-renewed by NPMplus;
      │        issued 2026-12-11, expires 2026-12-18, next renewal ≈Dec 16–17)
      └─ forwards HTTP to 192.168.0.34:8096 with X-Forwarded-For/X-Real-IP
  → CT101 container "jf-fwd" (socat TCP bridge, TEMPORARY — see below)
  → 192.168.0.66:80 (Traefik svclb on control/worker)
  → Traefik IngressRoute Host(`jellyfin.fanaticc.duckdns.org`)
      middlewares: crowdsec-bouncer → security-headers → rate-limit-general
        (auth paths: rate-limit-auth)
  → Service jellyfin:8096 → Jellyfin pod (worker)
```

LAN clients usually use `jellyfin.home.lab` (AdGuard wildcard `*.home.lab` → 192.168.0.67), which lands on the same Traefik route without NPMplus. Real client IP is preserved end-to-end (NPMplus XFF → Traefik trusted proxies → Bouncer/plugin and access-log headers).

## Outstanding manual steps (cannot be done from the cluster)

1. **Retire the socat bridge (permanent fix):** in NPMplus UI (`https://192.168.0.27:81`) edit the Jellyfin proxy host: Forward Hostname/IP `192.168.0.66`, Forward Port `80`. Verify `https://jellyfin.fanaticc.duckdns.org/health` → `Healthy`, then remove the bridge: `pct exec 101 -- docker rm -f jf-fwd` (on the `.35` hypervisor). Until then, public Jellyfin depends on a hand-made container on CT101.
2. **Certificate watch:** if the Dec 16–17 auto-renewal hasn’t produced a new cert by Dec 18 13:31 UTC, click **Renew** for this host in NPMplus. Blackbox/Prometheus alerts (`CertExpiryWarning` <3d remaining, `CertExpiryCritical` <1d) will fire in Telegram beforehand.
3. **Router/DuckDNS:** WAN 443 → NPMplus (.27); DuckDNS A/AAAA must track the home WAN (currently A=98.160.239.186, AAAA in 2600:8801:7101:7240::/64). No other inbound port forwards should exist; K3s API (6443) and NodePorts are LAN-only by firewall.

## What is in Git vs manual

- In Git: Traefik IngressRoute (both hostnames), middlewares, HelmChartConfig (plugins, access logs, trusted proxies), CrowdSec suite, alert rules, Jellyfin app config (in PVC).
- Manual/out-of-band: NPMplus proxy host + cert, router forwards, DuckDNS updater, AdGuard wildcard + upstream config (192.168.0.42), `jf-fwd` socat container (pending removal above), Proxmox VM definitions (incl. VM 123 GPU passthrough/q35).
