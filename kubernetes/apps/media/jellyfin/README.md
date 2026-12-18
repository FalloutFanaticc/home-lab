# Jellyfin (media server)

**Definition:** [Jellyfin](http://jellyfin.home.lab) is a self-hosted media server (movies, TV, books, music) with hardware transcoding.
**Use:** stream and watch the media libraries from browsers, phones, and TV/native clients. Public hostname: [`jellyfin.fanaticc.duckdns.org`](https://jellyfin.fanaticc.duckdns.org).

Jellyfin is deliberately excluded from Authentik forward auth so TV/native clients keep working; for the web UI, use the Jellyfin SSO plugin instead (see [`docs/runbooks/authentik.md`](../../../../docs/runbooks/authentik.md)).

Group 4 of the media migration: the media server for movies, TV, books, and music, with hardware transcoding.

## Workload

| App | Image (pinned) | Service / DNS | Config PVC |
|---|---|---|---|
| Jellyfin | `jellyfin/jellyfin@sha256:aefb67e…` | `jellyfin:8096`, `jellyfin.home.lab` | `jellyfin-config` (10Gi) |

Media mounts are read-only `subPath` mounts from the shared `media-data` PVC at the same paths as Docker: `/movies`, `/tv`, `/books`, `/music`. The old anonymous Docker `/cache` volume is replaced by an `emptyDir`; Jellyfin regenerates it.

## Storage

`jellyfin-config` uses the node-local `local-path` StorageClass (RWO, 10Gi) because Jellyfin's databases (`jellyfin.db`, `cms_data.db`) use SQLite. The pod is pinned to `worker`. Config was copied from the stopped Docker container (`/opt/appdata/jellyfin`, 1.6G, mostly metadata/images) through the NFS media share into the volume. SQLite `integrity_check` returned `ok` for both databases on the staged copy. The temporary `mm-exhelper` files in Jellyfin's `temp/` dir are execute-only and were skipped by the copy; they are regenerated.

Add this PVC to the backup plan: it is not protected by NFS replication.

## Hardware transcoding (GPU passthrough)

The Kubernetes worker node runs inside Proxmox VM 123 (`nix-apps-k8s`). VAAPI requires the Intel iGPU to be passed into that VM:

- Proxmox VM 123: `hostpci0: 0000:00:02.0,pcie=1` and `machine: q35` (q35 is required for PCIe passthrough). While the VM runs, the iGPU is bound to `vfio-pci` on the host and is unavailable to host-side containers (the old Docker Jellyfin/Tdarr `/dev/dri` bind and the stopped Immich CT).
- The pod mounts the node's `/dev/dri` via `hostPath`, so `/dev/dri/renderD128` is visible in the container. The container runs `privileged: true` because the container device cgroup otherwise blocks `/dev/dri` access (libva reports "No VA display found" unprivileged).
- The worker node's kernel initially had no i915 firmware (`tgl_guc_70.bin`/`adlp_dmc.bin` missing → GuC init failed, GPU wedged). Emergency fix applied 2026-12-11: copied `tgl_*.bin`/`adlp_*.bin` from the Proxmox host's `/usr/lib/firmware/i915/` into the worker's `/lib/firmware/i915/` and rebound the iGPU (`0000:01:00.0`) — GuC/HuC then loaded and VAAPI encodes succeed in both Jellyfin and Tdarr pods. **Persistence caveat:** this bypasses the node's declarative config. Proper fix: add Intel firmware to the worker node's OS config (e.g. `hardware.enableRedistributableFirmware` on NixOS) wherever that node is managed, then the copied files are no longer load-bearing.
- `EnableHwEncoding` was `false` in the old Docker config despite the `/dev/dri` device being attached. It is set to `true` in the staged `system.xml` for this deployment. Startup logs confirm `h264_vaapi`/`hevc_vaapi` encoders and the `vaapi` hwaccel type are available.

## Dependencies

- Seerr (group 3): repointed from `jellyfin.fanaticc.duckdns.org:443` to `jellyfin.media.svc.cluster.local:8096` (`useSsl: false`) in its `settings.json`, then restarted.
- External access: the DuckDNS hostname still resolves through the existing upstream proxy (NPMplus on `192.168.0.27`), which targeted the old Docker Jellyfin at `192.168.0.34:8096`. The Jellyfin IngressRoute also matches `jellyfin.fanaticc.duckdns.org`, and a temporary `jf-fwd` socat container on CT101 forwards `192.168.0.34:8096` → `192.168.0.66:80` (cluster Traefik) so the external URL works again (`https://jellyfin.fanaticc.duckdns.org/health` → `200`). Permanent fix: repoint the NPMplus proxy host for this domain to `192.168.0.66:80`, then remove the `jf-fwd` container (`docker rm -f jf-fwd` on CT101). Internal `jellyfin.home.lab` works regardless.

## Validation (2026-12-11)

- Pod `1/1` on `worker`, 0 restarts; `/health` returns `Healthy` locally and through Traefik (`jellyfin.home.lab`), `/System/Info/Public` returns `200`.
- `/dev/dri/renderD128` visible in the container; logs list VAAPI encoders/hwaccel, and a test `h264_vaapi` encode succeeds in the pod (requires `privileged: true` for device access).
- Seerr internal Jellyfin fetch returns `200` after repointing; Seerr restarted clean.

The old Docker container remains stopped on CT101 with its appdata untouched as a rollback copy.

## CrowdSec / WAF protection

`jellyfin.fanaticc.duckdns.org` (and `jellyfin.home.lab`) is protected by CrowdSec, deployed from `kubernetes/infrastructure/security/`:

- **LAPI + agents** (`crowdsec` namespace): per-node agents tail Traefik pod logs in `/var/log/containers` and feed the `crowdsecurity/traefik-logs` parser.
- **Traefik access logs**: JSON to stdout; per-entrypoint `forwardedHeaders.trustedIPs` covers the NPMplus host, the CT101 socat bridge, Docker bridges, and the pod subnet (svclb NAT gateway), so the real client IP is preserved (also logged via `X-Forwarded-For`/`X-Real-IP` headers fields). The bouncer plugin reads `X-Forwarded-For` directly.
- **Bouncer middleware** (`crowdsec-bouncer`, plugin v1.8.4): live mode against LAPI (60s), plus AppSec forwarding. Its API key comes from Flux postBuild substitution of the `crowdsec-bouncer` Secret in `flux-system` — no credential in Git.
- **AppSec / OWASP CRS**: `crowdsecurity/crs` runs out-of-band; in-band rules are virtual-patching + base-config with `default_remediation: alert`. **Detection-only**: the WAF never blocks (plugin `FailureBlock`/`UnreachableBlock` also false), so streaming/WebSocket/API traffic is unaffected. To enforce later: set `default_remediation: ban` in the AppSec config in `security/helmrelease.yaml` (and consider moving CRS in-band), then watch `cscli alerts list`.
- **Headers/rate limits**: `security-headers` middleware on all Jellyfin routes; general rate limit 300/min (burst 600) by client IP, auth paths 10/min (burst 20).

## Secrets

No application secrets are stored in Git. Users, libraries, access keys, and databases remain in the config PVC copied from the old host. Do not commit the config directory or database dumps.
