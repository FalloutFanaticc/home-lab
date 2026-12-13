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

## NPMplus migration (in progress)

Traverse: NPMplus (TLS, 7-day cert) → socat `jf-fwd` → Traefik `:80` is being replaced by **Traefik-native TLS** (ACME DuckDNS DNS-01, resolver `le`, staging). Implemented in Git and live: ACME PVC (`traefik-acme`, kube-system, Retain patched), Traefik pinned to control, `jellyfin-tls` IngressRoute on `websecure` matching **only** the public hostname (a combined cert with `home.lab` can never validate — verified in ACME logs). Websecure routing verified end-to-end (200 over TLS with the default cert). The only staging blocker is the missing DuckDNS token Secret (ACME error: `missing: DUCKDNS_TOKEN`).

### Operator steps (cannot be done from the cluster)

1. **Create the DuckDNS token Secret** (token from duckdns.org; run locally so it never passes through chat):
   ```bash
   ssh palantirlarp@192.168.0.66 'KUBECONFIG=~/.kube/config kubectl -n kube-system create secret generic duckdns-token --from-literal=token=<DUCKDNS_TOKEN> --dry-run=client -o yaml | kubectl apply -f -'
   kubectl -n kube-system rollout restart deploy/traefik   # env is read at pod start
   ```
   Also consider replacing the ACME contact `traefik@fanaticc.duckdns.org` in `helmchartconfig-traefik.yaml` with a real monitored inbox before prod (LE rejects non-public-suffix domains like `home.lab` — verified).
2. **Staging test:** `curl -k --resolve jellyfin.fanaticc.duckdns.org:443:192.168.0.66 https://jellyfin.fanaticc.duckdns.org/health` → 200, then check the served cert issuer says *(STAGING)* and Traefik logs show the staging cert stored in `/data/acme.json`. Fix any ACME errors from logs before proceeding (staging has no rate-limit risk).
3. **Production flip (Git):** change `caServer` in `helmchartconfig-traefik.yaml` from the staging URL to `https://acme-v02.api.letsencrypt.org/directory`, commit, reconcile `infrastructure`, restart Traefik, repeat the `:443` probe and confirm a production issuer + ~90-day validity. (ACME storage keeps the staging account; a prod account registers separately.)
4. **Router cutover:** WAN 443 forward `192.168.0.27` → `192.168.0.66` (Traefik svclb). Check the IPv6 pinhole too (DuckDNS AAAA exists). Verify `https://jellyfin.fanaticc.duckdns.org/health` → `Healthy`, a real client login/stream/WebSocket works, and Traefik access logs show real public client IPs. Then clean up `trustedIPs` in the HelmChartConfig (remove `192.168.0.27/32,192.168.0.34/32`) in a follow-up commit.
5. **Decommission:** remove the socat bridge (`pct exec 101 -- docker rm -f jf-fwd` on `.35`), delete the NPMplus proxy host (whole CT 107 only after confirming no other proxy hosts), and update the cert-alert annotations/runbook. Rollback at any point before step 5 = revert the router forward to NPMplus.

Until cutover: if the Dec 16–17 NPMplus auto-renewal hasn’t produced a new cert by Dec 18 13:31 UTC, click **Renew** for this host in NPMplus. Blackbox/Prometheus alerts (`CertExpiryWarning` <3d remaining, `CertExpiryCritical` <1d) will fire in Telegram beforehand. Router/DuckDNS otherwise unchanged: DuckDNS A/AAAA must track the home WAN (currently A=98.160.239.186, AAAA in 2600:8801:7101:7240::/64). No other inbound port forwards should exist; K3s API (6443) and NodePorts are LAN-only by firewall.

## What is in Git vs manual

- In Git: Traefik IngressRoute (both hostnames), middlewares, HelmChartConfig (plugins, access logs, trusted proxies), CrowdSec suite, alert rules, Jellyfin app config (in PVC).
- Manual/out-of-band: NPMplus proxy host + cert, router forwards, DuckDNS updater, AdGuard wildcard + upstream config (192.168.0.42), `jf-fwd` socat container (pending removal above), Proxmox VM definitions (incl. VM 123 GPU passthrough/q35).
