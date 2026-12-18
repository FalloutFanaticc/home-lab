# Downloader migration

**Definition:** a single Pod running qBittorrent and slskd inside Gluetun's VPN network namespace.
**Use:** torrent and Soulseek downloads with a VPN kill-switch (ProtonVPN/WireGuard).

## Current live state (verified 2026-12-11)

The downloader stack is running in the `downloaders` namespace as a single Pod (`downloader-stack`) with three containers sharing Gluetun's network namespace:

- `gluetun`: `qmcgaw/gluetun:v3.41.3` (WireGuard/ProtonVPN, port forwarding enabled, firewall enabled). Requires `NET_ADMIN` and `/dev/net/tun`.
- `qbittorrent`: `lscr.io/linuxserver/qbittorrent@sha256:304b19cf94bf4fda534e0b086cab9c5f1a9e139a8180c05c0ad7d2ba1526fa99` (v5.2.3, WebUI on 8080). Config PVC `qbittorrent-config` mounted at `/config`; downloads at `/downloads` (subPath `downloads/qbittorrent` on the shared media PVC).
- `slskd`: `slskd/slskd:latest` (floating tag - pin it; web 5030). Config PVC `slskd-config` mounted at `/app`; downloads/music/books via shared media PVC subPaths.

Services (NodePort, selector `app=downloader-stack`):
- `qbittorrent` `8080:30080/TCP`
- `slskd` `5030:30030/TCP`, `5031:30031/TCP`, `50300:30032/TCP`

Ingress (Traefik, entryPoint `web`): [`qbittorrent.home.lab`](http://qbittorrent.home.lab) -> service `qbittorrent:8080`, [`slskd.home.lab`](http://slskd.home.lab) / [`soularr.home.lab`](http://soularr.home.lab) -> service `slskd:5030`. Both are behind Authentik forward auth.

### qBittorrent WebUI behind Traefik (important)

qBittorrent (5.2.x) validates browser `Origin`/`Referer` against the request `Host` (CSRF/host-header protection). The Traefik `IngressRoute` **must** set `passHostHeader: true` so the original `Host: qbittorrent.home.lab` reaches qBittorrent. If `passHostHeader` is `false` (or the Host is rewritten to the backend address), browser logins fail with `401 Unauthorized` (and a stale/missing session checks as `403`) even though non-browser requests without Origin/Referer headers return `204` and a valid session cookie.

Symptom/signature:
- `POST /api/v2/auth/login` without Origin/Referer -> `204` (cookie works, `/api/v2/app/version` -> `200`).
- Same login with `Origin: http://qbittorrent.home.lab` + `Referer: http://qbittorrent.home.lab/` -> `401` when the forwarded Host is not `qbittorrent.home.lab`.

Fix: `services[].passHostHeader: true` on the qBittorrent `IngressRoute` (see `ingressroute.yaml`). Also ensure the qBittorrent WebUI "Host header validation" / allowed-host settings are compatible with `qbittorrent.home.lab` if they are tightened in the future.

## Secrets / out-of-band state

- `gluetun-vpn` Secret (key `WIREGUARD_PRIVATE_KEY`) is required and is **not** stored in Git. Create it out-of-band in the `downloaders` namespace.
- qBittorrent/slskd application config and credentials live on their config PVCs (and inside qBittorrent's `qBittorrent.conf` on the PVC), not in Git. Do not commit them.

## Shared media storage

`downloaders/media-data` is a static PV/PVC pair mounting the same NFS directory as `media/media-data` (`192.168.0.35`, export `/media`, NFSv4.1). It is a second mount of the same directory, not a copy. Do not delete either claim/PV during routine cleanup and do not create a second dynamic claim. Keep downloads and libraries on this filesystem for hardlink imports.

## Security / operational invariants

1. Keep Gluetun's firewall enabled; do not use host networking. qBittorrent/slskd share Gluetun's network namespace.
2. Grant `NET_ADMIN` and the `/dev/net/tun` device only to Gluetun.
3. Do not publish the Gluetun control API (8000) as a Service. (Current state: `HTTP_CONTROL_SERVER_AUTH_DEFAULT_ROLE` is `{"auth":"none"}` on localhost inside the Pod; tighten to a least-privilege port-forward role + API key before exposing anything, per the migration plan below.)
4. Pod Security Admission `privileged` exception is scoped to the `downloaders` namespace only.
5. Validate VPN egress and kill-switch behavior before relying on the stack for downloads.

## Migration / hardening notes (not fully applied)

- The GSP port-forward sync sidecar (restricted Gluetun control role `GET /v1/portforward`, API key via Secret, `GSP_GTN_PORT_INDEX=2`) is documented in the migration plan but not present in the current Deployment. Add it as a dedicated sidecar; keep port 8000 internal.
- Replace `HTTP_CONTROL_SERVER_AUTH_DEFAULT_ROLE={"auth":"none"}` with a least-privilege Gluetun control-server role and mount auth config from a Secret.
- Confirm LAN UI access, port forwarding, and download path/permission behavior after any change. Keep the legacy Docker stack available for rollback until the Kubernetes replacement is fully validated.
